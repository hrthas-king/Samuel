package portfolio

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

type QuoteFetchResult struct {
	Batch map[string]market.SymbolResult
	Err   error
	At    time.Time
	Epoch uint64
}

type FXFetchResult struct {
	Rate  market.FXRate
	Err   error
	At    time.Time
	Epoch uint64
}

// Coordinator manages deduplicated portfolio symbol polling, USD/CNY FX fetching,
// out-of-order protection, backoff, and frozen export snapshot pinning.
type Coordinator struct {
	mu          sync.Mutex
	svc         *Service
	tracker     *market.Tracker
	intervalSec int
	visible     bool

	fetchQuotes func(context.Context, []string) (map[string]market.SymbolResult, error)
	fetchFX     func(context.Context) (market.FXRate, error)

	quoteBusy     bool
	quoteEpoch    uint64
	quoteFailures int
	quoteNextTry  time.Time
	quoteCancel   context.CancelFunc
	lastQuoteErr  string

	fxBusy      bool
	fxEpoch     uint64
	fxFetchedAt time.Time
	fxNextTry   time.Time
	fxCancel    context.CancelFunc
	cachedFX    *market.FXRate
	lastFXErr   string

	recentSnaps   []ValuationSnapshot
	pinnedExports map[string]ExportBundle
	nowFn         func() time.Time
}

func NewCoordinator(
	svc *Service,
	intervalSec int,
	fetchQuotes func(context.Context, []string) (map[string]market.SymbolResult, error),
	fetchFX func(context.Context) (market.FXRate, error),
) *Coordinator {
	if intervalSec < 1 {
		intervalSec = 2
	}
	syms := svc.ActiveSymbols()
	return &Coordinator{
		svc:           svc,
		tracker:       market.NewTrackerForSymbols(syms),
		intervalSec:   intervalSec,
		fetchQuotes:   fetchQuotes,
		fetchFX:       fetchFX,
		pinnedExports: make(map[string]ExportBundle),
		nowFn:         time.Now,
	}
}

func (c *Coordinator) SetClockForTest(fn func() time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fn == nil {
		c.nowFn = time.Now
	} else {
		c.nowFn = fn
	}
	c.svc.SetClockForTest(fn)
}

func (c *Coordinator) SetVisible(visible bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.visible = visible
}

func (c *Coordinator) IsVisible() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.visible
}

func (c *Coordinator) SetInterval(sec int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sec >= 1 {
		c.intervalSec = sec
	}
}

func (c *Coordinator) SyncSymbols() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tracker.SetSymbols(c.svc.ActiveSymbols())
}

// ObserveMainQuotes reuses fresh healthy quotes already fetched for the active menu bar group.
func (c *Coordinator) ObserveMainQuotes(views []market.View, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tracker.SetSymbols(c.svc.ActiveSymbols())
	for _, v := range views {
		if !v.Healthy || v.Quote == nil {
			continue
		}
		receivedAt := now
		if v.ReceivedAge != nil && *v.ReceivedAge > 0 {
			receivedAt = now.Add(-time.Duration(*v.ReceivedAge * float64(time.Second)))
		}
		c.tracker.ApplyQuoteIfNewer(v.Symbol, *v.Quote, receivedAt)
	}
}

func (c *Coordinator) ResetInFlight() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.quoteEpoch++
	if c.quoteCancel != nil {
		c.quoteCancel()
		c.quoteCancel = nil
	}
	c.quoteBusy = false
	c.quoteFailures = 0
	c.quoteNextTry = time.Time{}

	c.fxEpoch++
	if c.fxCancel != nil {
		c.fxCancel()
		c.fxCancel = nil
	}
	c.fxBusy = false
	c.fxNextTry = time.Time{}
}

func (c *Coordinator) StartQuoteFetch(ctx context.Context, force bool, out chan<- QuoteFetchResult) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fetchQuotes == nil || c.quoteBusy {
		return false
	}
	syms := c.svc.ActiveSymbols()
	c.tracker.SetSymbols(syms)
	if len(syms) == 0 {
		c.lastQuoteErr = ""
		return false
	}
	now := c.nowFn()
	if !force && (!c.visible || now.Before(c.quoteNextTry)) {
		return false
	}
	c.quoteBusy = true
	ep := c.quoteEpoch
	qCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	c.quoteCancel = cancel
	fetch := c.fetchQuotes
	go func() {
		defer cancel()
		batch, err := fetch(qCtx, syms)
		select {
		case out <- QuoteFetchResult{Batch: batch, Err: err, At: c.nowFn(), Epoch: ep}:
		case <-ctx.Done():
		}
	}()
	return true
}

func (c *Coordinator) HandleQuoteFetch(res QuoteFetchResult) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if res.Epoch != c.quoteEpoch {
		return false
	}
	c.quoteBusy = false
	if c.quoteCancel != nil {
		c.quoteCancel()
		c.quoteCancel = nil
	}
	c.tracker.SetSymbols(c.svc.ActiveSymbols())
	if res.Err != nil {
		c.quoteFailures++
		var httpErr market.HTTPError
		backoff := time.Duration(min(c.quoteFailures*2, 6)) * time.Second
		if errors.As(res.Err, &httpErr) && httpErr.StatusCode == 429 {
			backoff = 15 * time.Second
		}
		c.quoteNextTry = res.At.Add(backoff)
		c.lastQuoteErr = fmt.Sprintf("持仓行情请求失败 (%s)", res.Err.Error())
		c.tracker.FailAll(c.lastQuoteErr)
		return true
	}
	c.quoteFailures = 0
	c.quoteNextTry = time.Time{}
	c.lastQuoteErr = ""
	c.tracker.ApplyBatch(res.Batch, res.At)
	return true
}

func (c *Coordinator) StartFXFetch(ctx context.Context, force bool, out chan<- FXFetchResult) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fetchFX == nil || c.fxBusy {
		return false
	}
	if !force && !c.svc.NeedsFX() {
		return false
	}
	if force && !c.svc.NeedsFX() && c.cachedFX != nil {
		// Still allow force refresh if desired, or skip when not needed unless explicit force.
	}
	now := c.nowFn()
	if !force && (!c.visible || now.Sub(c.fxFetchedAt) < time.Minute || now.Before(c.fxNextTry)) {
		return false
	}
	if force && !c.svc.NeedsFX() {
		return false
	}
	c.fxBusy = true
	ep := c.fxEpoch
	fCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	c.fxCancel = cancel
	fetch := c.fetchFX
	go func() {
		defer cancel()
		rate, err := fetch(fCtx)
		select {
		case out <- FXFetchResult{Rate: rate, Err: err, At: c.nowFn(), Epoch: ep}:
		case <-ctx.Done():
		}
	}()
	return true
}

func (c *Coordinator) HandleFXFetch(res FXFetchResult) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if res.Epoch != c.fxEpoch {
		return false
	}
	c.fxBusy = false
	if c.fxCancel != nil {
		c.fxCancel()
		c.fxCancel = nil
	}
	if res.Err != nil {
		c.fxNextTry = res.At.Add(15 * time.Second)
		c.lastFXErr = res.Err.Error()
		return true
	}
	rateCopy := res.Rate
	c.cachedFX = &rateCopy
	c.fxFetchedAt = res.At
	c.fxNextTry = time.Time{}
	c.lastFXErr = ""
	return true
}

func (c *Coordinator) Snapshot() ValuationSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.nowFn()
	syms := c.svc.ActiveSymbols()
	c.tracker.SetSymbols(syms)
	pViews := c.tracker.PortfolioViews(now, c.intervalSec)

	quotes := make(map[string]QuoteInput, len(pViews))
	for _, pv := range pViews {
		if pv.Quote == nil {
			quotes[pv.Symbol] = QuoteInput{
				Symbol:       pv.Symbol,
				Name:         pv.Alias,
				Status:       QuoteMissing,
				StatusReason: pv.Reason,
				Decimals:     market.PriceDecimals(pv.Symbol),
			}
			continue
		}
		q := pv.Quote
		st := QuoteFresh
		if !pv.Healthy {
			st = QuoteCached
		} else if q.DelaySeconds > 0 || q.Reference {
			st = QuoteDelayed
		} else if q.State == market.StateClosed {
			st = QuoteClosedValid
		}
		quotes[pv.Symbol] = QuoteInput{
			Symbol:        pv.Symbol,
			Name:          pv.DisplayName(),
			Price:         q.Price,
			ChangePercent: q.ChangePercent,
			Currency:      q.Currency,
			TradeTime:     q.TradeTime,
			ReceivedAt:    pv.ReceivedAt.Unix(),
			SessionState:  q.State,
			SessionLabel:  q.Session,
			Source:        q.QuoteSource,
			Decimals:      market.PriceDecimals(pv.Symbol),
			Status:        st,
			StatusReason:  pv.Reason,
			DelaySeconds:  q.DelaySeconds,
			IsReference:   q.Reference,
		}
	}

	var fxIn FXInput
	if c.cachedFX != nil && c.cachedFX.Rate > 0 {
		stale := c.lastFXErr != "" || (!c.fxFetchedAt.IsZero() && now.Sub(c.fxFetchedAt) > 5*time.Minute)
		fxIn = FXInput{
			Available: true,
			Rate:      c.cachedFX.Rate,
			At:        c.cachedFX.At,
			FetchedAt: c.fxFetchedAt.Unix(),
			Source:    c.cachedFX.Source,
			Cached:    stale,
			Err:       c.lastFXErr,
		}
	} else if c.lastFXErr != "" {
		fxIn = FXInput{
			Available: false,
			Source:    "Yahoo Finance (CNY=X)",
			Err:       c.lastFXErr,
		}
	}

	snap := c.svc.Snapshot(quotes, fxIn, c.lastQuoteErr)
	c.recentSnaps = append(c.recentSnaps, snap)
	if len(c.recentSnaps) > 64 {
		c.recentSnaps = c.recentSnaps[len(c.recentSnaps)-64:]
	}
	return snap
}

func (c *Coordinator) LatestFXRate() (market.FXRate, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cachedFX == nil || c.cachedFX.Rate <= 0 {
		return market.FXRate{}, false
	}
	return *c.cachedFX, true
}

func (c *Coordinator) PinExport(snapshotID string) (ValuationSnapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := len(c.recentSnaps) - 1; i >= 0; i-- {
		if c.recentSnaps[i].SnapshotID == snapshotID {
			s := c.recentSnaps[i]
			c.pinnedExports[snapshotID] = ExportBundle{Snapshot: s}
			return s, nil
		}
	}
	return ValuationSnapshot{}, fmt.Errorf("未找到对应的快照 (%s)，请重试导出", snapshotID)
}

func (c *Coordinator) GetPinnedExport(snapshotID string) (ExportBundle, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.pinnedExports[snapshotID]
	return b, ok
}

func (c *Coordinator) DiscardPinnedExport(snapshotID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.pinnedExports, snapshotID)
}
