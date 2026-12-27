package portfolio

import (
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

type performanceOpening struct {
	at        time.Time
	assets    *big.Rat
	estimated bool
	source    string
}

const (
	openingMidnight = "midnight"
	openingPrevious = "previous_snapshot"
	openingMissing  = "missing_midnight"
)

func openingLedgerAt(ledger Ledger, at time.Time) (Ledger, bool) {
	if imported, err := ParseTimeFlexible(ledger.Opening.ImportedAt); err == nil && imported.After(at) {
		return Ledger{}, false
	}
	return buildLedgerAsOf(ledger, at), true
}

func openingMarketSymbols(state *ComputedState) (map[string]bool, bool) {
	symbols := make(map[string]bool)
	needsFX := false
	for _, k := range state.PositionOrder {
		p := state.Positions[k]
		if p.SharesKnown && p.SharesRat.Sign() == 0 {
			continue
		}
		needsFX = needsFX || p.Currency == "USD"
		switch p.ValuationMode {
		case ModeLive:
			symbols[p.Symbol] = true
		case ModeBenchmark:
			symbols[firstNonEmpty(p.BenchmarkSymbol, p.Symbol)] = true
		}
	}
	delete(symbols, "")
	for _, k := range state.CashOrder {
		if strings.HasSuffix(k, "\x00USD") && state.Cash[k].Sign() != 0 {
			needsFX = true
			break
		}
	}
	return symbols, needsFX
}

// UpdateDayStartPrices asks for historical market bars only for instruments
// present at midnight. The intraday client fetches asynchronously and coalesces requests.
func (s *Service) UpdateDayStartPrices(client *market.IntradayClient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.history == nil || s.historyErr != "" || s.loadErr != "" {
		return
	}
	date := ToBeijingDate(s.nowFn())
	day, ok := s.history.Days[date]
	if !ok {
		return
	}
	at, _ := ParseBeijingDate(date)
	// Beijing Sunday/Monday midnight falls in the US weekend.
	if at.Weekday() == time.Sunday || at.Weekday() == time.Monday {
		return
	}
	ledger, ok := openingLedgerAt(s.ledger, at)
	if !ok {
		return
	}
	state, err := Replay(ledger)
	if err != nil {
		return
	}
	symbols, needsFX := openingMarketSymbols(state)
	var usSymbols []string
	for symbol := range symbols {
		if MarketForSymbol(symbol) == MarketUS {
			usSymbols = append(usSymbols, symbol)
		}
	}
	sort.Strings(usSymbols)

	marks := day.DayStartMarket
	if marks == nil {
		marks = &OriginMarketInputs{Quotes: make(map[string]HistoricalQuote)}
	}
	changed := false
	for _, symbol := range usSymbols {
		if _, ok := marks.Quotes[symbol]; ok {
			continue
		}
		if bar, ok := client.YahooLastCompleteBar(symbol, at); ok {
			if marks.Quotes == nil {
				marks.Quotes = make(map[string]HistoricalQuote)
			}
			marks.Quotes[symbol] = HistoricalQuote{
				Symbol: symbol, Price: bar.Price, Currency: "USD", TradeTime: bar.Time,
				Source: "Yahoo Finance 2m", Status: QuoteDelayed,
			}
			changed = true
		}
	}
	if needsFX && marks.FX == nil {
		if bar, ok := client.YahooLastCompleteBar("CNY=X", at); ok {
			marks.FX = &HistoricalFX{Rate: bar.Price, At: bar.Time, Source: "Yahoo Finance (CNY=X) 2m", Cached: true}
			changed = true
		}
	}
	if changed {
		day.DayStartMarket = marks
		s.history.Days[date] = day
		s.historyDirty = true
		s.persistHistoryLocked(true)
	}
}

func calendarOpening(ledger Ledger, day, previous HistoricalDay, prior *DailyValuationInput) *performanceOpening {
	// A legacy history with no ledger evidence can still show its captured asset series.
	if !ledgerHasPortfolioActivity(ledger) {
		return nil
	}
	at, err := ParseBeijingDate(day.Date)
	if err != nil {
		return nil
	}
	snap, estimated, canCarry := evaluateCalendarOpening(ledger, at, day, previous)
	if snap.Summary.TotalAssetsCNY != nil {
		assets, _ := RatFromFloat(*snap.Summary.TotalAssetsCNY)
		return &performanceOpening{at: at, assets: assets, estimated: estimated, source: openingMidnight}
	}
	if canCarry && prior != nil && prior.TotalAssetsCNY != nil {
		return &performanceOpening{at: at, assets: prior.TotalAssetsCNY, estimated: true, source: openingPrevious}
	}
	return &performanceOpening{at: at, source: openingMissing}
}

func evaluateCalendarOpening(ledger Ledger, at time.Time, day, previous HistoricalDay) (snap ValuationSnapshot, estimated, canCarry bool) {
	preLedger, ok := openingLedgerAt(ledger, at)
	if !ok {
		return ValuationSnapshot{}, false, false
	}
	state, err := Replay(preLedger)
	if err != nil {
		return ValuationSnapshot{}, false, false
	}

	symbols, needsFX := openingMarketSymbols(state)
	quotes := make(map[string]QuoteInput, len(symbols))
	for symbol := range symbols {
		q, approx := openingQuote(symbol, at, day, previous)
		if q.Price > 0 {
			quotes[symbol] = q
			estimated = estimated || approx
		}
	}
	fx := FXInput{}
	if needsFX {
		for _, candidate := range []*HistoricalFX{previous.FX, day.FX, marketInputs(day.OriginMarket).FX, marketInputs(day.DayStartMarket).FX} {
			if candidate != nil && candidate.Rate > 0 && candidate.At > 0 && candidate.At <= at.Unix() && candidate.At >= fx.At {
				fx = fxInputFromHistorical(candidate)
			}
		}
		estimated = estimated || !fx.Available || fx.At != at.Unix() || fx.Cached
	}
	snap = EvaluateLedger(preLedger, at, quotes, fx, "", 0)
	if snap.Summary.TotalAssetsPending || snap.Summary.TotalAssetsCNY == nil {
		return ValuationSnapshot{}, false, true
	}
	for _, p := range snap.Positions {
		if vt, err := ParseTimeFlexible(p.ValuedAt); err == nil && vt.After(at) {
			return ValuationSnapshot{}, false, false
		}
	}
	return snap, estimated || snap.Summary.HasBenchmarkEstimate || snap.Summary.HasSnapshotOrManual, false
}

func marketInputs(inputs *OriginMarketInputs) OriginMarketInputs {
	if inputs == nil {
		return OriginMarketInputs{}
	}
	return *inputs
}

func openingQuote(symbol string, at time.Time, day, previous HistoricalDay) (QuoteInput, bool) {
	cur := day.Quotes[symbol]
	isMainland := cur.Currency == "CNY" && MarketForSymbol(symbol) != MarketUS
	tradedOnDay := cur.TradeTime >= at.Unix() && ToBeijingDate(time.Unix(cur.TradeTime, 0)) == day.Date
	if isMainland && tradedOnDay && cur.PreviousClose > 0 {
		// The quote contains an exchange reference price from before today's trading.
		// The exact previous trading date may be unknown, so omit the trade time.
		return QuoteInput{
			Symbol: symbol, Price: cur.PreviousClose, Currency: cur.Currency,
			Status: cur.Status, Source: cur.Source, Decimals: market.PriceDecimals(symbol),
		}, cur.Status == QuoteCached
	}

	var best HistoricalQuote
	for _, candidate := range []HistoricalQuote{
		previous.Quotes[symbol], cur, marketInputs(day.OriginMarket).Quotes[symbol], marketInputs(day.DayStartMarket).Quotes[symbol],
	} {
		if candidate.Price > 0 && candidate.TradeTime > 0 && candidate.TradeTime <= at.Unix() && candidate.TradeTime >= best.TradeTime {
			best = candidate
		}
	}
	approx := best.Status == QuoteCached || best.Status == QuoteDelayed ||
		(best.TradeTime != at.Unix() && (best.Currency != "CNY" || best.Status != QuoteClosedValid))
	return QuoteInput{
		Symbol: symbol, Price: best.Price, Currency: best.Currency, TradeTime: best.TradeTime,
		Status: best.Status, Source: best.Source, Decimals: market.PriceDecimals(symbol),
	}, approx
}
