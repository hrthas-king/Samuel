package portfolio

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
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
	lastBgQuote time.Time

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
		nowFn:         bjtime.Now,
	}
}

func (c *Coordinator) SetClockForTest(fn func() time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fn == nil {
		c.nowFn = bjtime.Now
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

const (
	backgroundQuotePollInterval = 60 * time.Second
	backgroundFXPollInterval    = 5 * time.Minute
)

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
	if !force {
		if now.Before(c.quoteNextTry) {
			return false
		}
		if !c.visible && !c.lastBgQuote.IsZero() && now.Sub(c.lastBgQuote) < backgroundQuotePollInterval {
			return false
		}
	}
	if !c.visible {
		c.lastBgQuote = now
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
	if !force {
		if now.Before(c.fxNextTry) {
			return false
		}
		if c.visible {
			if now.Sub(c.fxFetchedAt) < time.Minute {
				return false
			}
		} else {
			if !c.fxFetchedAt.IsZero() && now.Sub(c.fxFetchedAt) < backgroundFXPollInterval {
				return false
			}
		}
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

func (c *Coordinator) buildInputsLocked(now time.Time) (map[string]QuoteInput, FXInput) {
	syms := c.svc.ActiveSymbols()
	c.tracker.SetSymbols(syms)
	viewInterval := c.intervalSec
	if !c.visible && viewInterval < 35 {
		viewInterval = 35
	}
	pViews := c.tracker.PortfolioViews(now, viewInterval)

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
		input := QuoteInputFromMarket(*pv.Quote, pv.ReceivedAt)
		input.Name = pv.DisplayName()
		input.StatusReason = pv.Reason
		input.SessionLabel = pv.Quote.Session
		if !pv.Healthy {
			input.Status = QuoteCached
		}
		quotes[pv.Symbol] = input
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
	return quotes, fxIn
}

func QuoteInputFromMarket(q market.Quote, receivedAt time.Time) QuoteInput {
	status := QuoteFresh
	switch {
	case q.DelaySeconds > 0 || q.Reference:
		status = QuoteDelayed
	case q.State == market.StateClosed:
		status = QuoteClosedValid
	}
	var previousClose float64
	if q.ChangeBasis == "腾讯前收" {
		previousClose = q.ChangeBase
	}
	return QuoteInput{
		Symbol: q.Symbol, Name: q.DisplayName(), Price: q.Price, PreviousClose: previousClose,
		ChangeBase: q.ChangeBase, ChangePercent: q.ChangePercent, Currency: q.Currency, TradeTime: q.TradeTime,
		ReceivedAt: receivedAt.Unix(), SessionState: q.State, SessionLabel: q.SessionText(),
		Source: q.QuoteSource, Decimals: market.PriceDecimals(q.Symbol), Status: status,
		DelaySeconds: q.DelaySeconds, IsReference: q.Reference,
	}
}

func (c *Coordinator) PushMarketCache() {
	c.mu.Lock()
	now := c.nowFn()
	quotes, fxIn := c.buildInputsLocked(now)
	c.mu.Unlock()
	c.svc.SetMarketCache(quotes, fxIn)
}

func (c *Coordinator) EnsureTodayRecorded() bool {
	c.mu.Lock()
	now := c.nowFn()
	c.mu.Unlock()
	if !c.svc.NeedsTodayHistoryRecord(now) {
		return false
	}
	c.Snapshot()
	return true
}

func (c *Coordinator) Performance() (PortfolioPerformance, error) {
	return c.svc.Performance()
}

func (c *Coordinator) FlushHistory() {
	c.svc.FlushHistory()
}

func (c *Coordinator) Snapshot() ValuationSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.nowFn()
	quotes, fxIn := c.buildInputsLocked(now)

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
