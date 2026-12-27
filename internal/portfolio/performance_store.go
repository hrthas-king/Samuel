package portfolio

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/localfile"
	"github.com/hrthas-king/Samuel/internal/market"
)

const HistoryVersion = 1

const historyDiskWriteInterval = 5 * time.Minute

func HistoryPath() string {
	return HistoryPathForLedger(LedgerPath())
}

func HistoryPathForLedger(ledgerPath string) string {
	if strings.TrimSpace(ledgerPath) == "" {
		return filepath.Join(filepath.Dir(config.Path()), "portfolio_history.json")
	}
	return filepath.Join(filepath.Dir(ledgerPath), "portfolio_history.json")
}

// HistoricalQuote stores the exact observed market quote attached to a historical day or flow boundary.
type HistoricalQuote struct {
	Symbol        string      `json:"symbol"`
	Name          string      `json:"name,omitempty"`
	Price         float64     `json:"price"`
	PreviousClose float64     `json:"previousClose,omitempty"`
	Currency      string      `json:"currency"`
	TradeTime     int64       `json:"tradeTime,omitempty"`
	ReceivedAt    int64       `json:"receivedAt,omitempty"`
	SessionState  string      `json:"sessionState,omitempty"`
	SessionLabel  string      `json:"sessionLabel,omitempty"`
	Source        string      `json:"source,omitempty"`
	Status        QuoteStatus `json:"status,omitempty"`
}

// HistoricalFX stores the observed USD/CNY rate and source metadata for a day or flow boundary.
type HistoricalFX struct {
	Rate      float64 `json:"rate"`
	At        int64   `json:"at,omitempty"`
	FetchedAt int64   `json:"fetchedAt,omitempty"`
	Source    string  `json:"source,omitempty"`
	Cached    bool    `json:"cached,omitempty"`
}

type OriginMarketInputs struct {
	Quotes map[string]HistoricalQuote `json:"quotes,omitempty"`
	FX     *HistoricalFX              `json:"fx,omitempty"`
}

// FlowBoundarySnapshot stores pre/post total assets observed right when an external cash flow occurred.
type FlowBoundarySnapshot struct {
	TxID          string                     `json:"txId"`
	OccurredAt    string                     `json:"occurredAt"`
	NetFlowCNY    string                     `json:"netFlowCny"`
	PreAssetsCNY  string                     `json:"preAssetsCny,omitempty"`
	PostAssetsCNY string                     `json:"postAssetsCny,omitempty"`
	PreQuality    ValuationQuality           `json:"preQuality,omitempty"`
	PostQuality   ValuationQuality           `json:"postQuality,omitempty"`
	EvidenceNote  string                     `json:"evidenceNote,omitempty"`
	FX            *HistoricalFX              `json:"fx,omitempty"`
	Quotes        map[string]HistoricalQuote `json:"quotes,omitempty"`
}

// HistoricalDay stores one calendar day's persisted valuation evidence in Asia/Shanghai.
type HistoricalDay struct {
	Date             string                     `json:"date"`
	OriginStartTime  string                     `json:"originStartTime,omitempty"`
	IsOriginAnchor   bool                       `json:"isOriginAnchor,omitempty"`
	OriginMarket     *OriginMarketInputs        `json:"originMarket,omitempty"`
	DayStartMarket   *OriginMarketInputs        `json:"dayStartMarket,omitempty"`
	OpeningKnown     bool                       `json:"openingKnown,omitempty"`
	OpeningAssetsCNY string                     `json:"openingAssetsCny,omitempty"`
	ValuedAt         string                     `json:"valuedAt"`
	LedgerRevision   int64                      `json:"ledgerRevision"`
	TotalAssetsCNY   string                     `json:"totalAssetsCny,omitempty"`
	PositionsMVCNY   string                     `json:"positionsMvCny,omitempty"`
	CashCNY          string                     `json:"cashCny,omitempty"`
	Quality          ValuationQuality           `json:"quality"`
	EvidenceNotes    []string                   `json:"evidenceNotes,omitempty"`
	FX               *HistoricalFX              `json:"fx,omitempty"`
	Quotes           map[string]HistoricalQuote `json:"quotes,omitempty"`
}

// IntradayRecord stores one timestamped valuation sample for today's live intraday curve.
type IntradayRecord struct {
	At             string           `json:"at"`
	TotalAssetsCNY string           `json:"totalAssetsCny"`
	PositionsMVCNY string           `json:"positionsMvCny,omitempty"`
	CashCNY        string           `json:"cashCny,omitempty"`
	Quality        ValuationQuality `json:"quality"`
}

// HistoryFile is the on-disk JSON structure of portfolio_history.json.
type HistoryFile struct {
	Version      int                             `json:"version"`
	Days         map[string]HistoricalDay        `json:"days"`
	Flows        map[string]FlowBoundarySnapshot `json:"flows,omitempty"`
	IntradayDate string                          `json:"intradayDate,omitempty"`
	Intraday     []IntradayRecord                `json:"intraday,omitempty"`
}

func emptyHistoryFile() *HistoryFile {
	return &HistoryFile{
		Version: HistoryVersion,
		Days:    make(map[string]HistoricalDay),
		Flows:   make(map[string]FlowBoundarySnapshot),
	}
}

// LoadHistoryFrom reads portfolio_history.json if it exists. Missing file returns (nil, nil).
// Corrupt files or unknown versions return an error without modifying the existing file.
func LoadHistoryFrom(path string) (*HistoryFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取持仓历史记录失败: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, fmt.Errorf("持仓历史文件为空或已损坏 (%s)，已保留原文件", path)
	}
	var h HistoryFile
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, fmt.Errorf("持仓历史文件格式损坏 (%s)，已保留原文件: %w", path, err)
	}
	if h.Version <= 0 || h.Version > HistoryVersion {
		return nil, fmt.Errorf("不支持的持仓历史文件版本 v%d (%s)，已保留原文件", h.Version, path)
	}
	if h.Days == nil {
		h.Days = make(map[string]HistoricalDay)
	}
	if h.Flows == nil {
		h.Flows = make(map[string]FlowBoundarySnapshot)
	}
	return &h, nil
}

// SaveHistoryTo atomically writes portfolio_history.json via temp file + Sync + rename.
func SaveHistoryTo(path string, h *HistoryFile) error {
	if h == nil {
		return nil
	}
	if h.Version <= 0 {
		h.Version = HistoryVersion
	}
	if h.Days == nil {
		h.Days = make(map[string]HistoricalDay)
	}
	if h.Flows == nil {
		h.Flows = make(map[string]FlowBoundarySnapshot)
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return localfile.Write(path, "portfolio_history-*.tmp", data, 0700, 0600)
}

// Legacy day records could be repriced during replay. When the original
// intraday observation still exists at the origin timestamp, recover its value.
func (h *HistoryFile) restoreOriginFromIntraday() bool {
	day := h.Days[h.IntradayDate]
	if !day.IsOriginAnchor || !day.OpeningKnown || day.OriginMarket != nil {
		return false
	}
	origin, err := ParseTimeFlexible(day.OriginStartTime)
	if err != nil {
		return false
	}
	for _, record := range h.Intraday {
		at, err := ParseTimeFlexible(record.At)
		if err != nil || !at.Equal(origin) || record.Quality == QualityPending || record.Quality == QualityFuture {
			continue
		}
		if _, err := ParseDecimal(record.TotalAssetsCNY); err != nil {
			continue
		}
		if day.OpeningAssetsCNY != record.TotalAssetsCNY {
			day.OpeningAssetsCNY = record.TotalAssetsCNY
			h.Days[h.IntradayDate] = day
			return true
		}
		break
	}
	return false
}

func cloneHistoricalQuotes(in map[string]QuoteInput) map[string]HistoricalQuote {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]HistoricalQuote, len(in))
	for sym, q := range in {
		if q.Price <= 0 {
			continue
		}
		out[sym] = HistoricalQuote{
			Symbol:        q.Symbol,
			Name:          q.Name,
			Price:         q.Price,
			PreviousClose: q.PreviousClose,
			Currency:      q.Currency,
			TradeTime:     q.TradeTime,
			ReceivedAt:    q.ReceivedAt,
			SessionState:  string(q.SessionState),
			SessionLabel:  q.SessionLabel,
			Source:        q.Source,
			Status:        q.Status,
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func quotesFromHistorical(in map[string]HistoricalQuote) map[string]QuoteInput {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]QuoteInput, len(in))
	for sym, q := range in {
		out[sym] = QuoteInput{
			Symbol:        q.Symbol,
			Name:          q.Name,
			Price:         q.Price,
			PreviousClose: q.PreviousClose,
			Currency:      q.Currency,
			TradeTime:     q.TradeTime,
			ReceivedAt:    q.ReceivedAt,
			SessionState:  market.SessionState(q.SessionState),
			SessionLabel:  q.SessionLabel,
			Source:        q.Source,
			Decimals:      market.PriceDecimals(q.Symbol),
			Status:        q.Status,
		}
	}
	return out
}

func historicalFXFromInput(fx FXInput) *HistoricalFX {
	if !fx.Available || fx.Rate <= 0 {
		return nil
	}
	return &HistoricalFX{
		Rate:      fx.Rate,
		At:        fx.At,
		FetchedAt: fx.FetchedAt,
		Source:    fx.Source,
		Cached:    fx.Cached,
	}
}

func fxInputFromHistorical(fx *HistoricalFX) FXInput {
	if fx == nil || fx.Rate <= 0 {
		return FXInput{}
	}
	return FXInput{
		Available: true,
		Rate:      fx.Rate,
		At:        fx.At,
		FetchedAt: fx.FetchedAt,
		Source:    fx.Source,
		Cached:    fx.Cached,
	}
}

func cloneQuoteInputMap(src map[string]QuoteInput) map[string]QuoteInput {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]QuoteInput, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func buildLedgerAsOf(ledger Ledger, cutoff time.Time) Ledger {
	asOf := cloneLedger(ledger)
	if len(ledger.Transactions) == 0 {
		return asOf
	}
	filtered := make([]Transaction, 0, len(ledger.Transactions))
	for _, tx := range ledger.Transactions {
		t, err := ParseTimeFlexible(tx.OccurredAt)
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			filtered = append(filtered, tx)
		}
	}
	asOf.Transactions = filtered
	return asOf
}

func ledgerHasPortfolioActivity(ledger Ledger) bool {
	return len(ledger.Opening.Cash) > 0 || len(ledger.Opening.Positions) > 0 || len(ledger.Transactions) > 0
}

func isZeroPortfolioLocked(ledger Ledger) bool {
	state, err := Replay(ledger)
	if err != nil {
		return false
	}
	for _, k := range state.CashOrder {
		if state.Cash[k].Sign() != 0 {
			return false
		}
	}
	for _, k := range state.PositionOrder {
		cp := state.Positions[k]
		if !cp.SharesKnown || cp.SharesRat.Sign() != 0 || (cp.ManualMVRat != nil && cp.ManualMVRat.Sign() != 0) || (cp.SnapshotMVRat != nil && cp.SnapshotMVRat.Sign() != 0) {
			return false
		}
	}
	return true
}

func isCashOnlyCNYLedger(ledger Ledger) bool {
	state, err := Replay(ledger)
	if err != nil {
		return false
	}
	for _, k := range state.CashOrder {
		if strings.HasSuffix(k, "\x00USD") && state.Cash[k].Sign() != 0 {
			return false
		}
	}
	for _, k := range state.PositionOrder {
		cp := state.Positions[k]
		if !cp.SharesKnown || cp.SharesRat.Sign() != 0 {
			return false
		}
	}
	return true
}

func txExternalFlowCNY(tx Transaction) (*big.Rat, bool) {
	if tx.Type != TxDeposit && tx.Type != TxWithdraw {
		return nil, false
	}
	amt, err := ParseDecimal(tx.Amount)
	if err != nil || amt.Sign() <= 0 {
		return nil, false
	}
	cur := strings.ToUpper(strings.TrimSpace(tx.Currency))
	if cur == "" {
		cur = "CNY"
	}
	cny := amt
	if cur == "USD" {
		fx, err := ParseDecimal(tx.FXRate)
		if err != nil || fx.Sign() <= 0 {
			return nil, false
		}
		cny = new(big.Rat).Mul(amt, fx)
	} else if cur != "CNY" {
		return nil, false
	}
	if tx.Type == TxWithdraw {
		cny = new(big.Rat).Neg(cny)
	}
	return cny, true
}

func classifySnapshotQuality(ledger Ledger, dateStr string, now time.Time, snap ValuationSnapshot) (ValuationQuality, []string) {
	var notes []string
	if snap.FX != nil && snap.FX.Rate > 0 {
		src := snap.FX.Source
		if snap.FX.At != "" {
			src += " (" + snap.FX.At + ")"
		}
		notes = append(notes, "USD/CNY "+snap.FX.RateText+" · "+src)
	}
	for _, p := range snap.Positions {
		if p.ValuationMode == ModeLive && p.QuoteSource != "" {
			qNote := p.Name + " " + p.LatestPriceText + " · " + p.QuoteSource
			if p.QuoteTime != "" {
				qNote += " (" + p.QuoteTime + ")"
			}
			notes = append(notes, qNote)
		} else if p.ValuationLabel != "" {
			notes = append(notes, p.Name+" · "+p.ValuationLabel)
		}
	}

	if snap.Summary.TotalAssetsPending {
		reasons := append([]string(nil), snap.MissingReasons...)
		if len(reasons) == 0 {
			reasons = []string{"部分持仓或汇率待估值"}
		}
		return QualityPending, reasons
	}
	if snap.Summary.HasCachedEstimate || snap.Summary.HasBenchmarkEstimate || snap.Summary.HasSnapshotOrManual {
		tags := append([]string(nil), snap.ValuationTags...)
		notes = append(tags, notes...)
		return QualityEstimate, notes
	}

	// Check whether all active coded positions are closed AND did not trade on dateStr AND zero transactions today.
	dayStart, dayEnd, err := DayWindow(dateStr)
	hasCoded := false
	allClosedBeforeToday := err == nil
	for _, p := range snap.Positions {
		if p.Symbol == "" {
			continue
		}
		hasCoded = true
		if p.QuoteSessionState != string(market.StateClosed) {
			allClosedBeforeToday = false
			break
		}
		if p.QuoteTime != "" {
			if qt, pErr := ParseTimeFlexible(p.QuoteTime); pErr == nil && !qt.Before(dayStart) {
				allClosedBeforeToday = false
				break
			}
		}
	}
	hasTxToday := false
	if err == nil {
		for _, tx := range ledger.Transactions {
			if t, pErr := ParseTimeFlexible(tx.OccurredAt); pErr == nil && !t.Before(dayStart) && t.Before(dayEnd) {
				hasTxToday = true
				break
			}
		}
	}
	if hasCoded && allClosedBeforeToday && !hasTxToday {
		return QualityClosed, append([]string{"相关市场休市，沿用最近有效估值"}, notes...)
	}
	_ = now
	return QualityVerified, notes
}

func formatCNY2Ptr(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.2f", *v)
}

func buildHistoricalDayRecord(
	dateStr string,
	now time.Time,
	ledger Ledger,
	quotes map[string]QuoteInput,
	fx FXInput,
	snap ValuationSnapshot,
) HistoricalDay {
	q, notes := classifySnapshotQuality(ledger, dateStr, now, snap)
	day := HistoricalDay{
		Date:           dateStr,
		ValuedAt:       FormatSortableTime(now),
		LedgerRevision: ledger.Revision,
		Quality:        q,
		EvidenceNotes:  notes,
		FX:             historicalFXFromInput(fx),
		Quotes:         cloneHistoricalQuotes(quotes),
	}
	if !snap.Summary.TotalAssetsPending && snap.Summary.TotalAssetsCNY != nil {
		day.TotalAssetsCNY = formatCNY2Ptr(snap.Summary.TotalAssetsCNY)
		day.PositionsMVCNY = formatCNY2Ptr(snap.Summary.PositionsMVCNY)
		day.CashCNY = formatCNY2Ptr(snap.Summary.CashTotalCNY)
	}
	return day
}

func historicalDayMaterialEqual(a, b HistoricalDay) bool {
	if a.Date != b.Date ||
		a.LedgerRevision != b.LedgerRevision ||
		a.TotalAssetsCNY != b.TotalAssetsCNY ||
		a.PositionsMVCNY != b.PositionsMVCNY ||
		a.CashCNY != b.CashCNY ||
		a.Quality != b.Quality ||
		a.IsOriginAnchor != b.IsOriginAnchor ||
		a.OpeningKnown != b.OpeningKnown ||
		a.OpeningAssetsCNY != b.OpeningAssetsCNY ||
		a.OriginStartTime != b.OriginStartTime {
		return false
	}
	if len(a.EvidenceNotes) != len(b.EvidenceNotes) {
		return false
	}
	for i := range a.EvidenceNotes {
		if a.EvidenceNotes[i] != b.EvidenceNotes[i] {
			return false
		}
	}
	return true
}

func (s *Service) persistHistoryLocked(force bool) {
	if s.history == nil || s.historyErr != "" || s.historySaveFn == nil {
		return
	}
	now := s.nowFn()
	if !force && !s.lastDiskHistoryWrite.IsZero() && now.Sub(s.lastDiskHistoryWrite) < historyDiskWriteInterval {
		return
	}
	if err := s.historySaveFn(s.historyPath, s.history); err == nil {
		s.lastDiskHistoryWrite = now
		s.historyDirty = false
	}
}

func hasAnyValidOriginLocked(h *HistoryFile) bool {
	if h == nil {
		return false
	}
	for _, d := range h.Days {
		if d.OpeningKnown || (d.TotalAssetsCNY != "" && d.Quality != QualityPending) {
			return true
		}
	}
	return false
}

func (s *Service) observeValuationLocked(now time.Time, quotes map[string]QuoteInput, fx FXInput, snap ValuationSnapshot) {
	if len(quotes) > 0 || fx.Available {
		s.lastQuotes = cloneQuoteInputMap(quotes)
		s.lastFX = fx
		s.hasLastMarket = true
	}
	if s.loadErr != "" || s.historyErr != "" || snap.LoadError != "" {
		return
	}
	if !ledgerHasPortfolioActivity(s.ledger) && s.history == nil {
		return
	}
	if s.history == nil {
		s.history = emptyHistoryFile()
	}

	todayStr := ToBeijingDate(now)
	day := buildHistoricalDayRecord(todayStr, now, s.ledger, quotes, fx, snap)

	existing, hasExisting := s.history.Days[todayStr]
	hasValidOrigin := hasAnyValidOriginLocked(s.history)
	if !hasValidOrigin {
		// Initialize origin on first complete valuation snapshot (even if today earlier had a loading/pending tick).
		if !snap.Summary.TotalAssetsPending && day.TotalAssetsCNY != "" {
			day.IsOriginAnchor = true
			day.OpeningKnown = true
			day.OpeningAssetsCNY = day.TotalAssetsCNY
			day.OriginMarket = &OriginMarketInputs{Quotes: day.Quotes, FX: day.FX}
			day.OriginStartTime = FormatSortableTime(now)
		}
	} else if hasExisting {
		day.IsOriginAnchor = existing.IsOriginAnchor
		day.OriginStartTime = existing.OriginStartTime
		day.OriginMarket = existing.OriginMarket
		day.DayStartMarket = existing.DayStartMarket
		day.OpeningKnown = existing.OpeningKnown
		day.OpeningAssetsCNY = existing.OpeningAssetsCNY
		if day.Quality == QualityPending && existing.Quality != QualityPending && existing.TotalAssetsCNY != "" && existing.LedgerRevision == s.ledger.Revision {
			// Offline cold-boot safeguard: do not wipe out today's earlier verified valuation.
			return
		}
		if len(day.Quotes) == 0 && len(existing.Quotes) > 0 && existing.LedgerRevision == s.ledger.Revision {
			day.Quotes = existing.Quotes
		}
		if day.FX == nil && existing.FX != nil && existing.LedgerRevision == s.ledger.Revision {
			day.FX = existing.FX
		}
	}

	materialChanged := !hasExisting || !historicalDayMaterialEqual(existing, day)
	minuteChanged := hasExisting && existing.ValuedAt != "" && day.ValuedAt[:min(len(day.ValuedAt), 16)] != existing.ValuedAt[:min(len(existing.ValuedAt), 16)]
	intradayDirty := false
	if !snap.Summary.TotalAssetsPending && day.TotalAssetsCNY != "" {
		intradayDirty = s.recordIntradaySampleLocked(todayStr, now, existing, hasExisting, day)
	}
	s.history.Days[todayStr] = day

	if materialChanged || intradayDirty {
		s.historyDirty = true
		s.persistHistoryLocked(true)
	} else if minuteChanged {
		s.historyDirty = true
		s.persistHistoryLocked(false)
	}
}

func (s *Service) recordIntradaySampleLocked(todayStr string, now time.Time, existing HistoricalDay, hasExisting bool, day HistoricalDay) bool {
	if s.history.IntradayDate != todayStr {
		s.history.IntradayDate = todayStr
		s.history.Intraday = nil
	}
	if len(s.history.Intraday) == 0 && hasExisting && existing.OpeningKnown && existing.OpeningAssetsCNY != "" && existing.OriginStartTime != "" {
		if ot, err := ParseTimeFlexible(existing.OriginStartTime); err == nil && ToBeijingDate(ot) == todayStr && ot.Before(now) {
			s.history.Intraday = append(s.history.Intraday, IntradayRecord{
				At:             existing.OriginStartTime,
				TotalAssetsCNY: existing.OpeningAssetsCNY,
				Quality:        existing.Quality,
			})
		}
	}
	rec := IntradayRecord{
		At:             day.ValuedAt,
		TotalAssetsCNY: day.TotalAssetsCNY,
		PositionsMVCNY: day.PositionsMVCNY,
		CashCNY:        day.CashCNY,
		Quality:        day.Quality,
	}
	n := len(s.history.Intraday)
	if n == 0 {
		s.history.Intraday = append(s.history.Intraday, rec)
		return true
	}
	last := &s.history.Intraday[n-1]
	if rec.At == last.At {
		if rec == *last {
			return false
		}
		*last = rec
		return true
	}
	// buildPerformanceLocked overlays the current daily mark on every frame.
	// Keep the previous sample fixed between saves, including on the first tick.
	lastT, _ := ParseTimeFlexible(last.At)
	if now.Truncate(time.Minute).Equal(lastT.Truncate(time.Minute)) &&
		(now.Sub(lastT) < 15*time.Second || rec.TotalAssetsCNY == last.TotalAssetsCNY) {
		return false
	}
	const maxSamples = 1500
	if n >= maxSamples {
		// Keep the first observation of each minute so a busy morning cannot
		// exhaust the entire day's budget and leave only a moving endpoint.
		kept := s.history.Intraday[:0]
		var minute time.Time
		for _, sample := range s.history.Intraday {
			at, err := ParseTimeFlexible(sample.At)
			if err == nil && !at.Truncate(time.Minute).Equal(minute) {
				kept = append(kept, sample)
				minute = at.Truncate(time.Minute)
			}
		}
		s.history.Intraday = kept
	}
	s.history.Intraday = append(s.history.Intraday, rec)
	return true
}

func (s *Service) syncHistoryAfterMutationLocked(preLedger Ledger, earliestAffectedDate string, tx *Transaction, deletedTxID string) {
	if s.loadErr != "" || s.historyErr != "" {
		return
	}
	if !ledgerHasPortfolioActivity(s.ledger) && s.history == nil {
		return
	}
	if s.history == nil {
		s.history = emptyHistoryFile()
	}

	now := s.nowFn()
	todayStr := ToBeijingDate(now)

	if deletedTxID != "" {
		delete(s.history.Flows, deletedTxID)
	}

	// Capture or invalidate flow boundary snapshot on deposit/withdraw.
	if tx != nil {
		if netCNY, isExternal := txExternalFlowCNY(*tx); isExternal {
			occAt, err := ParseTimeFlexible(tx.OccurredAt)
			if err == nil {
				occCST := occAt.In(beijingLoc)
				fb := FlowBoundarySnapshot{
					TxID:       tx.ID,
					OccurredAt: FormatSortableTime(occCST),
					NetFlowCNY: FormatFixed(netCNY, 2),
				}
				preAsOf := buildLedgerAsOf(preLedger, occCST.Add(time.Nanosecond))
				if isZeroPortfolioLocked(preAsOf) {
					fb.PreAssetsCNY = "0.00"
					fb.PostAssetsCNY = FormatFixed(netCNY, 2)
					fb.PreQuality = QualityVerified
					fb.PostQuality = QualityVerified
					fb.EvidenceNote = "空账户首笔外部资金流建立基准"
				} else if isCashOnlyCNYLedger(preAsOf) {
					preState, pErr := Replay(preAsOf)
					if pErr == nil && len(preState.Positions) == 0 {
						sumCash := zeroRat()
						for _, ck := range preState.CashOrder {
							sumCash.Add(sumCash, preState.Cash[ck])
						}
						fb.PreAssetsCNY = FormatFixed(sumCash, 2)
						fb.PostAssetsCNY = FormatFixed(new(big.Rat).Add(sumCash, netCNY), 2)
						fb.PreQuality = QualityVerified
						fb.PostQuality = QualityVerified
						fb.EvidenceNote = "纯人民币现金账户，无需行情估值"
					}
				} else if diff := now.Sub(occCST); diff >= -5*time.Minute && diff <= 30*time.Minute && s.hasLastMarket {
					preSnap := EvaluateLedger(preLedger, occCST, s.lastQuotes, s.lastFX, "", 0)
					if !preSnap.Summary.TotalAssetsPending && preSnap.Summary.TotalAssetsCNY != nil {
						preRat, _ := RatFromFloat(*preSnap.Summary.TotalAssetsCNY)
						fb.PreAssetsCNY = FormatFixed(preRat, 2)
						fb.PostAssetsCNY = FormatFixed(new(big.Rat).Add(preRat, netCNY), 2)
						qPre, _ := classifySnapshotQuality(preLedger, ToBeijingDate(occCST), occCST, preSnap)
						fb.PreQuality = qPre
						fb.PostQuality = qPre
						fb.FX = historicalFXFromInput(s.lastFX)
						fb.Quotes = cloneHistoricalQuotes(s.lastQuotes)
						fb.EvidenceNote = "出入金实时捕获当时行情与汇率"
					}
				}
				s.history.Flows[tx.ID] = fb

				// Initialize origin day at 0.00 if this first external flow started an empty ledger.
				occDate := occCST.Format("2006-01-02")
				if !hasAnyValidOriginLocked(s.history) && fb.PreAssetsCNY == "0.00" && occDate <= todayStr {
					dayStart, _, _ := DayWindow(occDate)
					s.history.Days[occDate] = HistoricalDay{
						Date:             occDate,
						OriginStartTime:  FormatSortableTime(dayStart),
						IsOriginAnchor:   false,
						OpeningKnown:     true,
						OpeningAssetsCNY: "0.00",
						ValuedAt:         FormatSortableTime(occCST),
						LedgerRevision:   s.ledger.Revision,
						TotalAssetsCNY:   fb.PostAssetsCNY,
						PositionsMVCNY:   "0.00",
						CashCNY:          fb.PostAssetsCNY,
						Quality:          QualityVerified,
						EvidenceNotes:    []string{"空账户首笔出入金建档"},
					}
				}
			}
		} else {
			// If a tx type was edited away from external cash flow, ensure stale flow entry is removed.
			delete(s.history.Flows, tx.ID)
		}
	}

	// Invalidate today's intraday points when an opening edit or same-day edit/deletion occurs.
	if s.history.IntradayDate == todayStr && (deletedTxID != "" || earliestAffectedDate == "") {
		s.history.Intraday = nil
	}

	// Recompute affected stored historical days using each day's own saved quotes & FX.
	s.recomputeHistoryFromLocked(earliestAffectedDate)

	// Ensure today's day record reflects the committed revision cleanly when market inputs exist or cash-only.
	if s.hasLastMarket || isCashOnlyCNYLedger(s.ledger) {
		snap := EvaluateLedger(s.ledger, now, s.lastQuotes, s.lastFX, "", s.seqBase)
		s.observeValuationLocked(now, s.lastQuotes, s.lastFX, snap)
	}
	s.historyDirty = true
	s.persistHistoryLocked(true)
}

func (s *Service) recomputeHistoryFromLocked(earliestDate string) {
	if s.history == nil || len(s.history.Days) == 0 {
		return
	}
	now := s.nowFn()
	todayStr := ToBeijingDate(now)

	dates := make([]string, 0, len(s.history.Days))
	for d := range s.history.Days {
		if earliestDate == "" || d >= earliestDate {
			dates = append(dates, d)
		}
	}
	sort.Strings(dates)

	for _, d := range dates {
		if d > todayStr {
			continue
		}
		existing := s.history.Days[d]
		dayStart, dayEnd, err := DayWindow(d)
		if err != nil {
			continue
		}
		cutoff := dayEnd
		evalTime := dayEnd
		if d == todayStr {
			cutoff = now.Add(time.Nanosecond)
			evalTime = now
		} else if existing.ValuedAt != "" {
			if vt, vErr := ParseTimeFlexible(existing.ValuedAt); vErr == nil {
				evalTime = vt
			}
		}

		ledgerDay := buildLedgerAsOf(s.ledger, cutoff)
		quotes := quotesFromHistorical(existing.Quotes)
		fx := fxInputFromHistorical(existing.FX)
		// Only fill missing market cache for TODAY, never backfill past days with today's quotes!
		if d == todayStr && len(quotes) == 0 && s.hasLastMarket {
			quotes = s.lastQuotes
		}
		if d == todayStr && !fx.Available && s.hasLastMarket {
			fx = s.lastFX
		}

		if _, rErr := Replay(ledgerDay); rErr != nil {
			existing.LedgerRevision = s.ledger.Revision
			existing.TotalAssetsCNY = ""
			existing.Quality = QualityPending
			existing.EvidenceNotes = []string{"重算失败: " + rErr.Error()}
			s.history.Days[d] = existing
			continue
		}

		snap := EvaluateLedger(ledgerDay, evalTime, quotes, fx, "", 0)
		recomputed := buildHistoricalDayRecord(d, evalTime, ledgerDay, quotes, fx, snap)
		recomputed.ValuedAt = existing.ValuedAt
		if d == todayStr || recomputed.ValuedAt == "" {
			recomputed.ValuedAt = FormatSortableTime(evalTime)
		}
		recomputed.LedgerRevision = s.ledger.Revision
		recomputed.IsOriginAnchor = existing.IsOriginAnchor
		recomputed.OriginStartTime = existing.OriginStartTime
		recomputed.OriginMarket = existing.OriginMarket
		recomputed.DayStartMarket = existing.DayStartMarket
		recomputed.OpeningKnown = existing.OpeningKnown
		recomputed.OpeningAssetsCNY = existing.OpeningAssetsCNY

		// Rebuild the origin from the market evidence captured with that
		// valuation. A later close cannot be used to price the opening balance.
		if m := existing.OriginMarket; m != nil {
			if ot, oErr := ParseTimeFlexible(existing.OriginStartTime); oErr == nil && !ot.Before(dayStart) && !ot.After(dayEnd) {
				preLedger := buildLedgerAsOf(s.ledger, ot)
				preSnap := EvaluateLedger(preLedger, ot, quotesFromHistorical(m.Quotes), fxInputFromHistorical(m.FX), "", 0)
				recomputed.OpeningAssetsCNY = formatCNY2Ptr(preSnap.Summary.TotalAssetsCNY)
				recomputed.OpeningKnown = preSnap.Summary.TotalAssetsCNY != nil
			}
		}

		s.history.Days[d] = recomputed
	}
}

func marketClosedWholeBeijingDay(ledger Ledger, dateStr string, prevValuedAt time.Time) (bool, string) {
	if isCashOnlyCNYLedger(ledger) {
		return true, "仅人民币现金余额"
	}
	state, err := Replay(ledger)
	if err != nil {
		return false, ""
	}
	d, err := ParseBeijingDate(dateStr)
	if err != nil {
		return false, ""
	}
	wd := d.In(beijingLoc).Weekday()
	hasUS := false
	hasExchange := false
	for _, k := range state.PositionOrder {
		cp := state.Positions[k]
		if cp.SharesKnown && cp.SharesRat.Sign() == 0 {
			continue
		}
		if cp.Market == MarketUS || strings.HasSuffix(k, "\x00USD") {
			hasUS = true
		}
		if cp.Symbol != "" {
			hasExchange = true
		}
	}
	for _, k := range state.CashOrder {
		if strings.HasSuffix(k, "\x00USD") && state.Cash[k].Sign() != 0 {
			hasUS = true
		}
	}
	if !hasExchange && !hasUS {
		return true, "非实时行情或现金资产"
	}
	// Beijing Sunday has zero CN/HK/US equity trading across all 24h [00:00, 24:00).
	if wd == time.Sunday {
		return true, "休市（周日非交易日）"
	}
	// Beijing Saturday: CN/HK closed; US equities are also closed after Sat ~09:00 CST only if Friday close was already captured after Fri US close.
	if wd == time.Saturday {
		if !hasUS {
			return true, "休市（周六非交易日）"
		}
		if !prevValuedAt.IsZero() {
			pCST := prevValuedAt.In(beijingLoc)
			// Only if previous snapshot was already taken on Saturday morning after US post-market or not before Fri NY close
			if pCST.Format("2006-01-02") == dateStr {
				return true, "休市（美股已收市）"
			}
		}
	}
	return false, ""
}

func (s *Service) buildPerformanceLocked(now time.Time) PortfolioPerformance {
	if s.loadErr != "" || s.historyErr != "" || s.history == nil || len(s.history.Days) == 0 {
		return ComputePerformance(PerformanceInput{Now: now})
	}

	nowCST := now.In(beijingLoc)
	todayStr := nowCST.Format("2006-01-02")

	var minDate, maxRecorded string
	for d := range s.history.Days {
		if d > todayStr {
			continue
		}
		if minDate == "" || d < minDate {
			minDate = d
		}
		if maxRecorded == "" || d > maxRecorded {
			maxRecorded = d
		}
	}
	if minDate == "" {
		return ComputePerformance(PerformanceInput{Now: now})
	}

	// Build transaction date lookup for fast no-flow weekend carry-forward checks.
	txByDate := make(map[string]bool)
	for _, tx := range s.ledger.Transactions {
		if t, err := ParseTimeFlexible(tx.OccurredAt); err == nil {
			txByDate[ToBeijingDate(t)] = true
		}
	}

	startD, _ := ParseBeijingDate(minDate)
	endD, _ := ParseBeijingDate(maxRecorded)
	if todayStr > maxRecorded {
		// Extend up to today only as pending / closed carry-forward if portfolio is still active!
		endD, _ = ParseBeijingDate(todayStr)
	}

	openingNeeded := map[string]bool{todayStr: true}
	for _, start := range performanceWindowStarts(nowCST) {
		openingNeeded[ToBeijingDate(start)] = true
	}

	var days []DailyValuationInput
	var prevInput *DailyValuationInput

	for cur := startD; !cur.After(endD); cur = cur.AddDate(0, 0, 1) {
		ds := cur.Format("2006-01-02")
		previous := s.history.Days[cur.AddDate(0, 0, -1).Format("2006-01-02")]
		if hd, ok := s.history.Days[ds]; ok {
			di := DailyValuationInput{
				Date:           ds,
				Quality:        hd.Quality,
				EvidenceNotes:  append([]string(nil), hd.EvidenceNotes...),
				IsOriginAnchor: hd.IsOriginAnchor,
			}
			if hd.ValuedAt != "" {
				if vt, err := ParseTimeFlexible(hd.ValuedAt); err == nil {
					di.ValuedAt = vt
				}
			}
			if hd.OriginStartTime != "" {
				if ot, err := ParseTimeFlexible(hd.OriginStartTime); err == nil {
					di.OriginStartTime = ot
				}
			}
			if hd.OpeningKnown && hd.OpeningAssetsCNY != "" {
				if r, err := ParseDecimal(hd.OpeningAssetsCNY); err == nil {
					di.OpeningAssetsCNY = r
					di.OpeningKnown = true
				}
			}
			if hd.TotalAssetsCNY != "" && hd.Quality != QualityPending {
				if r, err := ParseDecimal(hd.TotalAssetsCNY); err == nil {
					di.TotalAssetsCNY = r
				}
			}
			if hd.PositionsMVCNY != "" {
				if r, err := ParseDecimal(hd.PositionsMVCNY); err == nil {
					di.PositionsMVCNY = r
				}
			}
			if hd.CashCNY != "" {
				if r, err := ParseDecimal(hd.CashCNY); err == nil {
					di.CashCNY = r
				}
			}
			if di.TotalAssetsCNY != nil || openingNeeded[ds] {
				di.calendarOpening = calendarOpening(s.ledger, hd, previous, prevInput)
			}
			days = append(days, di)
			cp := di
			prevInput = &cp
			continue
		}

		// Unrecorded calendar day: check whether it can be safely carried forward as Market Closed (休市).
		if prevInput != nil && prevInput.TotalAssetsCNY != nil && prevInput.Quality != QualityPending && !txByDate[ds] {
			_, dayEnd, _ := DayWindow(ds)
			ledgerDay := buildLedgerAsOf(s.ledger, dayEnd)
			if closed, reason := marketClosedWholeBeijingDay(ledgerDay, ds, prevInput.ValuedAt); closed {
				carried := DailyValuationInput{
					Date:           ds,
					ValuedAt:       prevInput.ValuedAt,
					TotalAssetsCNY: cloneRat(prevInput.TotalAssetsCNY),
					PositionsMVCNY: cloneRat(prevInput.PositionsMVCNY),
					CashCNY:        cloneRat(prevInput.CashCNY),
					Quality:        QualityClosed,
					IsCarryForward: true,
					EvidenceNotes:  []string{reason},
					calendarOpening: &performanceOpening{at: cur, assets: prevInput.TotalAssetsCNY,
						estimated: prevInput.Quality == QualityEstimate || (prevInput.calendarOpening != nil && prevInput.IsCarryForward && prevInput.calendarOpening.estimated),
						source:    openingPrevious},
				}
				if ds == todayStr {
					carried.ValuedAt = nowCST
				}
				days = append(days, carried)
				cp := carried
				prevInput = &cp
				continue
			}
		}

		// Otherwise mark explicitly as pending gap (待补).
		pending := DailyValuationInput{
			Date:          ds,
			Quality:       QualityPending,
			EvidenceNotes: []string{"该日无可用持仓估值，需待补或缺少行情/汇率"},
		}
		if openingNeeded[ds] {
			pending.calendarOpening = calendarOpening(s.ledger, HistoricalDay{Date: ds}, previous, prevInput)
		}
		days = append(days, pending)
		prevInput = &pending
	}

	// Build verified external cash flows from ledger transactions + saved boundary evidence.
	var cashFlows []CashFlowInput
	for _, tx := range s.ledger.Transactions {
		netCNY, ok := txExternalFlowCNY(tx)
		if !ok && tx.Type != TxDeposit && tx.Type != TxWithdraw {
			continue
		}
		occAt, err := ParseTimeFlexible(tx.OccurredAt)
		if err != nil {
			continue
		}
		cf := CashFlowInput{
			ID:           tx.ID,
			At:           occAt.In(beijingLoc),
			NetAmountCNY: netCNY,
		}
		if fb, hasFB := s.history.Flows[tx.ID]; hasFB && netCNY != nil && fb.PreAssetsCNY != "" {
			if preR, err := ParseDecimal(fb.PreAssetsCNY); err == nil {
				// Double-check timestamp & amount match current edited tx before trusting boundary cache.
				wantNet := FormatFixed(netCNY, 2)
				if fb.NetFlowCNY == wantNet && fb.OccurredAt == FormatSortableTime(cf.At) {
					cf.PreAssetsCNY = preR
					cf.PreKnown = true
					cf.PreEstimated = fb.PreQuality == QualityEstimate
					cf.EvidenceNote = fb.EvidenceNote
				}
			}
		}
		cashFlows = append(cashFlows, cf)
	}

	var openingNetInvested *big.Rat
	if s.ledger.Opening.NetInvestedKnown {
		openingNetInvested, _ = ParseDecimal(firstNonEmpty(strings.TrimSpace(s.ledger.Opening.NetInvestedCNY), "0"))
	}
	perf := ComputePerformance(PerformanceInput{
		Now:                   nowCST,
		Days:                  days,
		CashFlows:             cashFlows,
		OpeningNetInvestedCNY: openingNetInvested,
	})

	// Attach Today's intraday real-time curve when intraday valuations exist (or 2 endpoints exist on day 1).
	var originStart time.Time
	var originAssets *big.Rat
	var originEst bool
	var opening performanceOpening

	for i := range days {
		if days[i].Date == perf.OriginDate {
			originEst = days[i].Quality == QualityEstimate
			if days[i].OpeningKnown && days[i].OpeningAssetsCNY != nil {
				dStart, _, _ := DayWindow(days[i].Date)
				originStart = dStart
				if !days[i].OriginStartTime.IsZero() && !days[i].OriginStartTime.Before(dStart) {
					originStart = days[i].OriginStartTime.In(beijingLoc)
				}
				originAssets = cloneRat(days[i].OpeningAssetsCNY)
			} else if days[i].TotalAssetsCNY != nil {
				originAssets = cloneRat(days[i].TotalAssetsCNY)
				if !days[i].ValuedAt.IsZero() {
					originStart = days[i].ValuedAt.In(beijingLoc)
				} else {
					_, dEnd, _ := DayWindow(days[i].Date)
					originStart = dEnd
				}
			}
		}
		if days[i].Date == todayStr {
			dStart, _, _ := DayWindow(todayStr)
			opening.at = dStart
			if days[i].OpeningKnown && days[i].OpeningAssetsCNY != nil {
				opening.assets = days[i].OpeningAssetsCNY
				opening.estimated = days[i].Quality == QualityEstimate
				if !days[i].OriginStartTime.IsZero() && !days[i].OriginStartTime.Before(dStart) {
					opening.at = days[i].OriginStartTime.In(beijingLoc)
				}
			} else if i > 0 && days[i-1].TotalAssetsCNY != nil && days[i-1].Quality != QualityPending {
				opening.assets = days[i-1].TotalAssetsCNY
				opening.estimated = days[i-1].Quality == QualityEstimate
			}
			if days[i].calendarOpening != nil {
				opening = *days[i].calendarOpening
			}
		}
	}

	if !opening.at.IsZero() {
		var intra []IntradayValuationInput
		if s.history.IntradayDate == todayStr && len(s.history.Intraday) > 0 {
			for _, rec := range s.history.Intraday {
				t, err := ParseTimeFlexible(rec.At)
				tot, rErr := ParseDecimal(rec.TotalAssetsCNY)
				if err != nil || rErr != nil {
					continue
				}
				iv := IntradayValuationInput{
					At:             t.In(beijingLoc),
					TotalAssetsCNY: tot,
					Quality:        rec.Quality,
				}
				if rec.PositionsMVCNY != "" {
					if r, err := ParseDecimal(rec.PositionsMVCNY); err == nil {
						iv.PositionsMVCNY = r
					}
				}
				if rec.CashCNY != "" {
					if r, err := ParseDecimal(rec.CashCNY); err == nil {
						iv.CashCNY = r
					}
				}
				intra = append(intra, iv)
			}
		}
		if len(days) > 0 {
			td := days[len(days)-1]
			if td.Date == todayStr && td.TotalAssetsCNY != nil && td.Quality != QualityPending && !td.IsCarryForward {
				if len(intra) == 0 && td.OpeningKnown && !td.OriginStartTime.IsZero() && td.ValuedAt.After(td.OriginStartTime) {
					intra = append(intra, IntradayValuationInput{
						At:             td.OriginStartTime.In(beijingLoc),
						TotalAssetsCNY: td.OpeningAssetsCNY,
						Quality:        td.Quality,
					})
				}
				// The daily mark can be recomputed after the saved sample at the same second.
				last := len(intra) - 1
				if !td.ValuedAt.IsZero() && (last < 0 || !td.ValuedAt.Before(intra[last].At)) {
					mark := IntradayValuationInput{
						At:             td.ValuedAt.In(beijingLoc),
						TotalAssetsCNY: cloneRat(td.TotalAssetsCNY),
						PositionsMVCNY: cloneRat(td.PositionsMVCNY),
						CashCNY:        cloneRat(td.CashCNY),
						Quality:        td.Quality,
					}
					if last >= 0 && mark.At.Equal(intra[last].At) {
						intra[last] = mark
					} else {
						intra = append(intra, mark)
					}
				}
			}
		}
		perf.Today = computeTodayIntraday(todayStr, originStart, originAssets, originEst, opening, intra, cashFlows, openingNetInvested)
	}
	return perf
}

// Public Service methods for history management and queries

func (s *Service) HistoryPath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyPath
}

func (s *Service) HistoryError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyErr
}

func (s *Service) SetHistorySaveHookForTest(fn func(string, *HistoryFile) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.historySaveFn = SaveHistoryTo
	} else {
		s.historySaveFn = fn
	}
}

func (s *Service) SetMarketCache(quotes map[string]QuoteInput, fx FXInput) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastQuotes = cloneQuoteInputMap(quotes)
	s.lastFX = fx
	s.hasLastMarket = len(quotes) > 0 || fx.Available
}

func (s *Service) FlushHistory() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.historyDirty {
		s.persistHistoryLocked(true)
	}
}

func (s *Service) NeedsTodayHistoryRecord(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" || s.historyErr != "" || !ledgerHasPortfolioActivity(s.ledger) {
		return false
	}
	todayStr := ToBeijingDate(now)
	if s.history == nil {
		return true
	}
	_, ok := s.history.Days[todayStr]
	return !ok
}

func (s *Service) Performance() (PortfolioPerformance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return PortfolioPerformance{}, fmt.Errorf("%s", s.loadErr)
	}
	if s.historyErr != "" {
		return PortfolioPerformance{}, fmt.Errorf("%s", s.historyErr)
	}
	return s.buildPerformanceLocked(s.nowFn()), nil
}

// ResetCorruptHistoryFile backs up an unreadable portfolio_history.json and resets an empty history file.
func (s *Service) ResetCorruptHistoryFile() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	backup := ""
	if _, err := os.Stat(s.historyPath); err == nil {
		backup = fmt.Sprintf("%s.corrupt-%s", s.historyPath, s.nowFn().Format("20060102-150405"))
		raw, rErr := os.ReadFile(s.historyPath)
		if rErr != nil {
			return "", rErr
		}
		if wErr := os.WriteFile(backup, raw, 0600); wErr != nil {
			return "", wErr
		}
	}
	s.history = emptyHistoryFile()
	s.historyErr = ""
	if err := s.historySaveFn(s.historyPath, s.history); err != nil {
		return "", err
	}
	s.lastDiskHistoryWrite = s.nowFn()
	s.historyDirty = false
	return backup, nil
}
