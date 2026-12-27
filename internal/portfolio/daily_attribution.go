package portfolio

import (
	"math"
	"sort"
	"time"
)

type DailyPositionContribution struct {
	Account   string  `json:"account"`
	Name      string  `json:"name"`
	Symbol    string  `json:"symbol,omitempty"`
	PnLCNY    float64 `json:"pnl_cny"`
	BuyCount  int     `json:"buy_count,omitempty"`
	SellCount int     `json:"sell_count,omitempty"`
	Estimated bool    `json:"estimated,omitempty"`
}

type DailyAttribution struct {
	Positions       []DailyPositionContribution `json:"positions"`
	CashAndOtherCNY float64                     `json:"cash_and_other_cny"`
}

// AnalysisSnapshot values a report against the same ledger and day basis as
// the chart. The report process keeps its market observation in memory so it
// cannot overwrite the running app's history.
func (s *Service) AnalysisSnapshot(quotes map[string]QuoteInput, fx FXInput, quoteErr string) (ValuationSnapshot, *DailyAttribution) {
	s.mu.Lock()
	defer s.mu.Unlock()
	historySave := s.historySaveFn
	s.historySaveFn = nil
	defer func() { s.historySaveFn = historySave }()

	now := s.nowFn()
	snap := s.snapshotLocked(now, quotes, fx, quoteErr)
	if snap.Performance == nil || len(snap.Performance.Daily) == 0 || snap.Summary.TotalAssetsPending {
		return snap, nil
	}
	last := snap.Performance.Daily[len(snap.Performance.Daily)-1]
	valuedAt, err := ParseTimeFlexible(last.ValuedAt)
	if err != nil || !valuedAt.Equal(now.Truncate(time.Second)) || last.PeriodPnLCNY == nil || last.PeriodOpeningSource != openingMidnight {
		return snap, nil
	}
	start, _, err := DayWindow(last.EndDate)
	if err != nil {
		return snap, nil
	}
	day := s.history.Days[last.EndDate]
	previous := s.history.Days[ToBeijingDate(start.AddDate(0, 0, -1))]
	opening, _, _ := evaluateCalendarOpening(s.ledger, start, day, previous)
	if opening.Summary.TotalAssetsCNY == nil {
		return snap, nil
	}
	return snap, dailyAttribution(opening, snap, start, now, *last.PeriodPnLCNY)
}

func dailyAttribution(opening, closing ValuationSnapshot, start, end time.Time, total float64) *DailyAttribution {
	byKey := make(map[string]DailyPositionContribution)
	for _, endpoint := range []struct {
		positions []PositionSnapshot
		sign      float64
	}{{opening.Positions, -1}, {closing.Positions, 1}} {
		for _, p := range endpoint.positions {
			if p.MarketValueCNY == nil {
				return nil
			}
			key := PositionKey(p.Account, p.SymbolKey)
			item := byKey[key]
			item.Account, item.Name = p.Account, p.Name
			item.Symbol = firstNonEmpty(p.Symbol, p.BenchmarkSymbol)
			item.PnLCNY += endpoint.sign * *p.MarketValueCNY
			item.Estimated = item.Estimated || p.ValuationMode != ModeLive ||
				p.QuoteStatus == QuoteCached || p.QuoteStatus == QuoteDelayed
			byKey[key] = item
		}
	}
	for _, tx := range closing.Transactions {
		if tx.Type != TxBuy && tx.Type != TxSell {
			continue
		}
		at, err := ParseTimeFlexible(tx.OccurredAt)
		if err != nil || at.Before(start) || at.After(end.Truncate(time.Second)) {
			continue
		}
		if tx.CashDeltaCNY == nil {
			return nil
		}
		key := PositionKey(tx.Account, tx.Symbol)
		item := byKey[key]
		if item.Account == "" {
			item.Account, item.Name, item.Symbol = tx.Account, firstNonEmpty(tx.Name, tx.Symbol), tx.Symbol
		}
		item.PnLCNY += *tx.CashDeltaCNY
		if tx.Type == TxBuy {
			item.BuyCount++
		} else {
			item.SellCount++
		}
		byKey[key] = item
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := math.Abs(byKey[keys[i]].PnLCNY), math.Abs(byKey[keys[j]].PnLCNY)
		if a != b {
			return a > b
		}
		return keys[i] < keys[j]
	})
	out := &DailyAttribution{Positions: make([]DailyPositionContribution, 0, len(keys))}
	sum := 0.0
	for _, key := range keys {
		item := byKey[key]
		item.PnLCNY = math.Round(item.PnLCNY*100) / 100
		sum += item.PnLCNY
		out.Positions = append(out.Positions, item)
	}
	out.CashAndOtherCNY = math.Round((total-sum)*100) / 100
	return out
}
