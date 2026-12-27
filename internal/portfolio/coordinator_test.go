package portfolio

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

func TestCoordinatorQuotesFXCachingSessionAndFreeze(t *testing.T) {
	now := time.Date(2026, 11, 4, 14, 30, 0, 0, time.UTC) // 09:30 EST -> regular open boundary
	svc := NewService(filepath.Join(t.TempDir(), "portfolio.json"))
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "美股户", SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "7000",
		AddPosition: true, Market: MarketUS, Code: "VOO", Name: "VOO", Shares: "10", CostOrig: "1000", CostFXRate: "7.00",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "A股户", AddPosition: true, Market: MarketSZSE, Code: "159632", Name: "纳指ETF", Shares: "1000", CostOrig: "2000",
	}); err != nil {
		t.Fatal(err)
	}

	coord := NewCoordinator(svc, 2, nil, nil)
	coord.SetClockForTest(func() time.Time { return now })
	coord.SetVisible(true)

	// Apply pre-market VOO quote and closed 159632 quote received 5s ago
	preTime := now.Add(-5 * time.Second)
	coord.HandleQuoteFetch(QuoteFetchResult{
		At: preTime,
		Batch: map[string]market.SymbolResult{
			"VOO": {Quote: &market.Quote{
				Symbol: "VOO", Currency: "USD", QuoteType: "ETF", Price: 110, ChangeAbs: 1, ChangePercent: 1,
				ChangeBase: 109, RegularPrice: 109, RegularTradeTime: now.Add(-16 * time.Hour).Unix(),
				TradeTime: preTime.Unix(), State: market.StatePreMarket, Session: "盘前 (Pre-Market)",
				QuoteSource: "Yahoo Finance", UpdateMode: "yahoo_pre",
			}},
			"159632.SZ": {Quote: &market.Quote{
				Symbol: "159632.SZ", Currency: "CNY", QuoteType: "ETF", Price: 2.200, ChangeAbs: 0.1, ChangePercent: 4.76,
				ChangeBase: 2.1, RegularPrice: 2.1, TradeTime: preTime.Unix(),
				State: market.StateClosed, Session: "休市 (Closed)", QuoteSource: "Tencent Finance", UpdateMode: "sz_etf_quote",
			}},
		},
	})
	coord.HandleFXFetch(FXFetchResult{
		At: preTime,
		Rate: market.FXRate{
			Pair: "USD/CNY", Rate: 7.20, At: preTime.Unix(), FetchedAt: preTime.Unix(), Source: "Yahoo Finance (CNY=X)",
		},
	})

	snap := coord.Snapshot()
	if snap.Summary.TotalAssetsCNY == nil || !almostEqual(*snap.Summary.TotalAssetsCNY, 10*110*7.20+2200, 0.01) {
		t.Fatalf("unexpected total assets: %+v", snap.Summary)
	}
	if snap.Positions[1].QuoteStatus != QuoteClosedValid {
		t.Fatalf("expected closed_latest for 159632, got %q", snap.Positions[1].QuoteStatus)
	}
	if got := snap.Positions[0].DailyUnrealizedCNY; got == nil || *got != 72 {
		t.Fatalf("pre-market USD daily P&L = %v, want 72 CNY", got)
	}
	if got := snap.Positions[1].DailyUnrealizedCNY; got == nil || *got != 100 {
		t.Fatalf("closed ETF daily P&L = %v, want 100 CNY", got)
	}
	if got := snap.Summary.DailyUnrealizedCNY; got == nil || *got != 172 {
		t.Fatalf("daily P&L total = %v, want 172 CNY", got)
	}

	// Out-of-order epoch must be discarded
	coord.ResetInFlight()
	if coord.HandleQuoteFetch(QuoteFetchResult{Epoch: 0, Err: errors.New("stale failure"), At: now}) {
		t.Fatal("stale epoch was accepted")
	}

	// Simulate network failure -> quotes & FX remain usable as cached estimates AND retain prior session label!
	coord.HandleQuoteFetch(QuoteFetchResult{Epoch: 1, Err: errors.New("network offline"), At: now})
	coord.HandleFXFetch(FXFetchResult{Epoch: 1, Err: errors.New("fx offline"), At: now})
	offlineSnap := coord.Snapshot()
	if !offlineSnap.Summary.HasCachedEstimate || offlineSnap.Summary.TotalAssetsCNY == nil {
		t.Fatalf("expected cached estimate on offline: %+v", offlineSnap.Summary)
	}
	if offlineSnap.Positions[0].QuoteStatus != QuoteCached || !strings.Contains(offlineSnap.Positions[0].QuoteSession, "盘前") {
		t.Fatalf("prior session label lost on cached quote: %+v", offlineSnap.Positions[0])
	}
	if got := offlineSnap.Summary.DailyUnrealizedCNY; got == nil || *got != 172 {
		t.Fatalf("daily P&L on cached quotes = %v, want 172 CNY", got)
	}

	// Pin export of offlineSnap, then push recovery update -> pinned stays frozen!
	if _, err := coord.PinExport(offlineSnap.SnapshotID); err != nil {
		t.Fatal(err)
	}
	coord.HandleQuoteFetch(QuoteFetchResult{
		Epoch: 1,
		At:    now.Add(5 * time.Second),
		Batch: map[string]market.SymbolResult{
			"VOO": {Quote: &market.Quote{
				Symbol: "VOO", Currency: "USD", QuoteType: "ETF", Price: 120, ChangeAbs: 11, ChangePercent: 10.09,
				ChangeBase: 109, RegularPrice: 109, RegularTradeTime: now.Add(-16 * time.Hour).Unix(),
				TradeTime: now.Add(4 * time.Second).Unix(), State: market.StateRegular, Session: "盘中 (Regular)",
				QuoteSource: "Yahoo Finance", UpdateMode: "yahoo_regular",
			}},
			"159632.SZ": {Quote: &market.Quote{
				Symbol: "159632.SZ", Currency: "CNY", QuoteType: "ETF", Price: 2.300, ChangeAbs: 0.2, ChangePercent: 9.52,
				ChangeBase: 2.1, RegularPrice: 2.1, TradeTime: now.Add(4 * time.Second).Unix(),
				State: market.StateClosed, Session: "休市 (Closed)", QuoteSource: "Tencent Finance", UpdateMode: "sz_etf_quote",
			}},
		},
	})
	coord.HandleFXFetch(FXFetchResult{
		Epoch: 1,
		At:    now.Add(5 * time.Second),
		Rate:  market.FXRate{Pair: "USD/CNY", Rate: 7.25, At: now.Add(4 * time.Second).Unix(), Source: "Yahoo Finance (CNY=X)"},
	})
	now = now.Add(5 * time.Second)
	recoveredSnap := coord.Snapshot()
	if recoveredSnap.Summary.HasCachedEstimate || recoveredSnap.Positions[0].QuoteStatus != QuoteFresh {
		t.Fatalf("expected recovery after network return: %+v", recoveredSnap.Positions[0])
	}
	pinned, ok := coord.GetPinnedExport(offlineSnap.SnapshotID)
	if !ok || !almostEqual(*pinned.Snapshot.Summary.TotalAssetsCNY, *offlineSnap.Summary.TotalAssetsCNY, 0.001) {
		t.Fatalf("pinned snapshot mutated after recovery")
	}

	// Verify StartQuoteFetch / StartFXFetch async channels and ObserveMainQuotes
	fetchCoord := NewCoordinator(svc, 2,
		func(_ context.Context, syms []string) (map[string]market.SymbolResult, error) {
			return map[string]market.SymbolResult{
				"VOO":       {Quote: &market.Quote{Symbol: "VOO", Currency: "USD", QuoteType: "ETF", Price: 125, ChangeAbs: 1, ChangePercent: 1, ChangeBase: 124, RegularPrice: 124, TradeTime: now.Unix(), State: market.StateRegular, UpdateMode: "yahoo_regular"}},
				"159632.SZ": {Quote: &market.Quote{Symbol: "159632.SZ", Currency: "CNY", QuoteType: "ETF", Price: 2.350, ChangeAbs: 0.05, ChangePercent: 2.17, ChangeBase: 2.30, RegularPrice: 2.30, TradeTime: now.Unix(), State: market.StateClosed, UpdateMode: "sz_etf_quote"}},
			}, nil
		},
		func(_ context.Context) (market.FXRate, error) {
			return market.FXRate{Pair: "USD/CNY", Rate: 7.30, At: now.Unix(), Source: "Yahoo Finance (CNY=X)"}, nil
		},
	)
	fetchCoord.SetVisible(true)
	qCh := make(chan QuoteFetchResult, 1)
	fxCh := make(chan FXFetchResult, 1)
	if !fetchCoord.StartQuoteFetch(context.Background(), true, qCh) {
		t.Fatal("expected quote fetch start")
	}
	if !fetchCoord.StartFXFetch(context.Background(), true, fxCh) {
		t.Fatal("expected fx fetch start")
	}
	fetchCoord.HandleQuoteFetch(<-qCh)
	fetchCoord.HandleFXFetch(<-fxCh)
	sAsync := fetchCoord.Snapshot()
	if !almostEqual(*sAsync.Summary.TotalAssetsCNY, 10*125*7.30+2350, 0.01) {
		t.Fatalf("async fetch total = %+v", sAsync.Summary)
	}
}
