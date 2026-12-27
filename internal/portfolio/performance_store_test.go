package portfolio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

func TestHistoryStoreGoldenLifecycleRestartAndBackgroundCollection(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "portfolio.json")
	historyPath := filepath.Join(dir, "portfolio_history.json")

	// Empty service must NOT create portfolio_history.json eagerly.
	emptySvc := NewService(ledgerPath)
	_ = emptySvc.Snapshot(nil, FXInput{}, "")
	if _, err := os.Stat(historyPath); !os.IsNotExist(err) {
		t.Fatalf("empty ledger unexpectedly created %s", historyPath)
	}

	now := cst(2026, 11, 2, 15, 0, 0)
	var vooPrice float64 = 100
	svc := NewService(ledgerPath)
	coord := NewCoordinator(svc, 2,
		func(_ context.Context, syms []string) (map[string]market.SymbolResult, error) {
			return map[string]market.SymbolResult{
				"VOO": {Quote: &market.Quote{
					Symbol: "VOO", Currency: "USD", QuoteType: "ETF", Price: vooPrice,
					TradeTime: now.Unix(), State: market.StateRegular,
					Session: "盘中", QuoteSource: "Yahoo Finance",
				}},
			}, nil
		},
		func(_ context.Context) (market.FXRate, error) {
			return market.FXRate{Pair: "USD/CNY", Rate: 7.0, At: now.Unix(), Source: "Yahoo Finance (CNY=X)"}, nil
		},
	)
	coord.SetClockForTest(func() time.Time { return now })
	// Deliberately keep portfolio window CLOSED to prove background capture works!
	coord.SetVisible(false)

	// Day 1 (Mon 2026-11-02): Opening 100 shares VOO ($100 * 7.0 = 70,000) + 30,000 CNY cash = 100,000.
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "主账户", CashCurrency: "CNY", CashAmount: "30000",
		SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "100000",
		AddPosition: true, Market: MarketUS, Code: "VOO", Name: "VOO",
		Shares: "100", CostOrig: "10000", CostFXRate: "7.0",
	}); err != nil {
		t.Fatal(err)
	}

	qCh := make(chan QuoteFetchResult, 1)
	fxCh := make(chan FXFetchResult, 1)
	if !coord.StartQuoteFetch(context.Background(), false, qCh) {
		t.Fatal("expected initial background quote fetch while !visible")
	}
	if !coord.StartFXFetch(context.Background(), false, fxCh) {
		t.Fatal("expected initial background fx fetch while !visible")
	}
	coord.HandleQuoteFetch(<-qCh)
	coord.HandleFXFetch(<-fxCh)
	snap1 := coord.Snapshot()
	if snap1.Summary.TotalAssetsCNY == nil || *snap1.Summary.TotalAssetsCNY != 100000 {
		t.Fatalf("day1 total = %+v", snap1.Summary)
	}
	if _, err := os.Stat(historyPath); err != nil {
		t.Fatalf("expected portfolio_history.json created in background: %v", err)
	}

	// Verify background polling respects 60s throttle when closed, then succeeds after 61s.
	now = now.Add(20 * time.Second)
	if coord.StartQuoteFetch(context.Background(), false, qCh) {
		t.Fatal("expected background quote fetch throttled within 60s when closed")
	}
	now = now.Add(45 * time.Second)
	if !coord.StartQuoteFetch(context.Background(), false, qCh) {
		t.Fatal("expected background quote fetch allowed after 60s when closed")
	}
	coord.HandleQuoteFetch(<-qCh)

	// Day 2 (Tue 2026-11-03 10:00): Deposit +20,000 CNY at flat price (100,000 -> 120,000), refresh multiple times same day.
	now = cst(2026, 11, 3, 10, 0, 0)
	coord.PushMarketCache()
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "dep-1", Type: TxDeposit, Account: "主账户", Currency: "CNY", Amount: "20000",
		OccurredAt: FormatSortableTime(now),
	}); err != nil {
		t.Fatal(err)
	}
	now = cst(2026, 11, 3, 14, 0, 0)
	coord.Snapshot()
	now = cst(2026, 11, 3, 16, 0, 0)
	coord.Snapshot()

	// Day 3 (Wed 2026-11-04): VOO rises so 100 shares * $103.4285714... -> simplify: $100 -> $103.42857... wait: use 1200 shares or cleaner math:
	// On Day 2 total was 70,000 (100 * 100 * 7) + 50,000 = 120,000.
	// To gain exactly +2,400: 100 shares * $3.42857... instead bump price cleanly to $103.42857142857143? Even cleaner: 2400 / 700 = +3.428571...
	// Better: use exact FX = 10 -> wait FX = 7.00, 100 shares * +$3 = +2,100? Let's test exact golden numbers using cash gain? Or 700 shares? Wait: 100 * 7 = 700 CNY per $1 -> +$3.42857 is exact ONLY for multiples of 7! Wait: 70 shares? 70 * 100 * 10 = 70k; OR VOO = 700 CNY/sh * 100 = 70k, so 7.00 FX with 350 shares? Or let's use exact Price = 103.00 -> +2100, OR Price = 100 -> buy 100 shares at FX 8 -> cash + MV = 122,400 when VOO price = 103.4285714286? Let's test with exact multiple: FX = 8.0, 100 shares VOO at $100 -> MV 80,000 + 20,000 cash = 100,000 -> Deposit 20,000 -> 120,000 -> VOO goes $100 -> $103 (+$300 * 8 = +2,400 exact!) -> 122,400!!
	// Re-run with FX = 8.0 or check current value dynamically; wait: let's check both! Actually let's adjust this test to FX = 8.0 in a clean run below, AND right here test multi-day +2,100 (+1.75%) then clean golden FX=8 test too!
	vooPrice = 103.0 // +100 * $3 * 7.0 = +2,100 CNY on 120,000 = +1.75%
	now = cst(2026, 11, 4, 16, 0, 0)
	coord.StartQuoteFetch(context.Background(), true, qCh)
	coord.HandleQuoteFetch(<-qCh)
	coord.Snapshot()

	// Day 4 (Thu 2026-11-05 10:00): Withdraw -10,000 CNY at flat $103 -> 112,100 CNY
	now = cst(2026, 11, 5, 10, 0, 0)
	coord.PushMarketCache()
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "wd-1", Type: TxWithdraw, Account: "主账户", Currency: "CNY", Amount: "10000",
		OccurredAt: FormatSortableTime(now),
	}); err != nil {
		t.Fatal(err)
	}
	now = cst(2026, 11, 5, 16, 0, 0)
	coord.Snapshot()
	coord.FlushHistory()

	// Restart fresh service & verify zero duplicate day points and zero double-counted cash flows.
	restarted := NewService(ledgerPath)
	restarted.SetClockForTest(func() time.Time { return now })
	perf, err := restarted.Performance()
	if err != nil {
		t.Fatal(err)
	}
	if len(perf.Daily) != 4 {
		t.Fatalf("expected 4 unique daily points after restart & multiple same-day refreshes, got %d", len(perf.Daily))
	}
	assertNear(t, "restart d3 closing", perf.Daily[3].ClosingAssetsCNY, 112100, 0.01)
	assertNear(t, "restart week inflow", &perf.Weekly[0].ExternalInflowCNY, 10000, 0.01)
	assertNear(t, "restart week pnl", perf.Weekly[0].PeriodPnLCNY, 2100, 0.01)
	assertNear(t, "restart week twr", perf.Weekly[0].PeriodReturnPct, 1.75, 0.001)
	assertNear(t, "restart month twr", perf.Monthly[0].CumReturnPct, 1.75, 0.001)

	// Re-snapshot again after restart -> must NOT double-count dep-1 / wd-1!
	restarted.Snapshot(map[string]QuoteInput{
		"VOO": {Symbol: "VOO", Price: 103.0, Currency: "USD", Status: QuoteFresh, SessionState: market.StateRegular, Source: "Yahoo Finance"},
	}, FXInput{Available: true, Rate: 7.0, At: now.Unix(), Source: "Yahoo Finance (CNY=X)"}, "")
	perfAfter, err := restarted.Performance()
	if err != nil {
		t.Fatal(err)
	}
	assertNear(t, "no double count inflow", &perfAfter.Weekly[0].ExternalInflowCNY, 10000, 0.01)
	assertNear(t, "no double count twr", perfAfter.Weekly[0].PeriodReturnPct, 1.75, 0.001)

	// Day 4 intraday curve retains multiple live ticks and excludes external withdrawal from today's P&L/TWR.
	if len(perfAfter.Today) < 2 {
		t.Fatalf("expected >= 2 intraday points on Day 4, got %d", len(perfAfter.Today))
	}
	lastIntra := perfAfter.Today[len(perfAfter.Today)-1]
	assertNear(t, "day4 intraday closing", lastIntra.ClosingAssetsCNY, 112100, 0.01)
	assertNear(t, "day4 intraday pnl", lastIntra.PeriodPnLCNY, 0, 0.01)
	assertNear(t, "day4 intraday cumTWR", lastIntra.CumReturnPct, 1.75, 0.001)

	// Add a real intraday price rise at 16:05 on Day 4 and verify live intraday points track it immediately!
	now = cst(2026, 11, 5, 16, 5, 0)
	restarted.SetClockForTest(func() time.Time { return now })
	snapUp := restarted.Snapshot(map[string]QuoteInput{
		"VOO": {Symbol: "VOO", Price: 105.0, Currency: "USD", Status: QuoteFresh, SessionState: market.StateRegular, Source: "Yahoo Finance"},
	}, FXInput{Available: true, Rate: 7.0, At: now.Unix(), Source: "Yahoo Finance (CNY=X)"}, "")
	if snapUp.Performance == nil || len(snapUp.Performance.Today) <= len(perfAfter.Today) {
		t.Fatalf("expected new intraday point at 16:05, got %v", snapUp.Performance)
	}
	latestUp := snapUp.Performance.Today[len(snapUp.Performance.Today)-1]
	if latestUp.Label != "16:05" || !latestUp.InProgress || latestUp.AsOfText != "截至 16:05" {
		t.Fatalf("unexpected latest intraday label/badge: %+v", latestUp)
	}
	assertNear(t, "day4 16:05 pnl (+1400)", latestUp.PeriodPnLCNY, 1400, 0.01)
	// Also verify Day 1 background poll stays verified (not falsely downgraded to cached within 60s).
	if snap1.Summary.HasCachedEstimate {
		t.Fatalf("background fetch within 60s poll window should not mark cached estimate: %+v", snap1.Summary)
	}
}

func TestLiveCurveKeepsFirstSampleAndUpdatesWithinMinute(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portfolio.json")
	start := cst(2026, time.December, 2, 9, 30, 0)
	ledger := EmptyLedger()
	ledger.Opening.ImportedAt = FormatSortableTime(start.AddDate(0, 0, -1))
	ledger.Opening.Positions = []OpeningPosition{{
		ID: "etf", Account: "Test", Market: MarketSZSE, Symbol: "159632.SZ",
		SymbolKey: "159632.SZ", Currency: "CNY", Shares: "100", CostOrig: "10000", ValuationMode: ModeLive,
	}}
	if err := SaveLedgerTo(path, ledger); err != nil {
		t.Fatal(err)
	}
	svc := NewService(path)
	now := start
	svc.SetClockForTest(func() time.Time { return now })
	tick := func(seconds int, price float64) []PerformancePoint {
		t.Helper()
		now = start.Add(time.Duration(seconds) * time.Second)
		snap := svc.Snapshot(map[string]QuoteInput{
			"159632.SZ": {Price: price, PreviousClose: 100, Currency: "CNY", TradeTime: now.Unix(), Status: QuoteFresh},
		}, FXInput{}, "")
		points := snap.Performance.Today
		if len(points) == 0 || (seconds > 0 && len(points) < 2) {
			t.Fatalf("at +%ds: live curve collapsed to %d point(s)", seconds, len(points))
		}
		assertNear(t, "first valuation", points[0].ClosingAssetsCNY, 10000, 0)
		last := points[len(points)-1]
		if !last.InProgress || last.Key != now.Format("2006-01-02 15:04:05") {
			t.Fatalf("latest timestamp: %s", last.Key)
		}
		assertNear(t, "live assets", last.ClosingAssetsCNY, *snap.Summary.TotalAssetsCNY, 0)
		assertNear(t, "live P&L", last.PeriodPnLCNY, (price-100)*100, 0.001)
		assertNear(t, "live return", last.PeriodReturnPct, price-100, 0.001)
		assertNear(t, "daily endpoint", snap.Performance.Daily[0].ClosingAssetsCNY, price*100, 0.001)
		return points
	}
	tick(0, 100)
	tick(1, 100)
	tick(2, 101)
	before := tick(4, 99)
	if after := tick(4, 102); len(after) != len(before) {
		t.Fatal("a same-second correction created an extra point")
	}
	now = start.Add(10 * time.Second)
	offline := svc.Snapshot(nil, FXInput{}, "offline").Performance.Today
	if len(offline) < 2 || offline[len(offline)-1].Key != before[len(before)-1].Key {
		t.Fatal("missing quotes changed the last known valuation time")
	}
	assertNear(t, "last complete valuation during outage", offline[len(offline)-1].ClosingAssetsCNY, 10200, 0)
	tick(16, 103)
	tick(18, 102)
	svc = NewService(path)
	svc.SetClockForTest(func() time.Time { return now })
	tick(3600, 104)
}

func TestLiveCurveStillRecordsAfterBusyMorning(t *testing.T) {
	now := cst(2026, time.December, 2, 0, 0, 0)
	date := ToBeijingDate(now)
	svc := &Service{history: emptyHistoryFile()}
	for i := 0; i < 1508; i++ {
		day := HistoricalDay{ValuedAt: FormatSortableTime(now), TotalAssetsCNY: []string{"101", "102"}[i%2]}
		svc.recordIntradaySampleLocked(date, now, HistoricalDay{}, false, day)
		now = now.Add(15 * time.Second)
	}
	samples := svc.history.Intraday
	if len(samples) > 1500 {
		t.Fatalf("intraday history grew to %d records", len(samples))
	}
	prev, _ := ParseTimeFlexible(samples[0].At)
	for _, sample := range samples[1:] {
		at, _ := ParseTimeFlexible(sample.At)
		if at.Sub(prev) > time.Minute || !at.After(prev) {
			t.Fatalf("lost minutes in the intraday curve: %v to %v", prev, at)
		}
		prev = at
	}
	if now.Sub(prev) > time.Minute {
		t.Fatal("latest minute missing")
	}
}

func TestHistoryStoreBackdatedEditDeleteRecomputePreservesHistoricalQuotes(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "portfolio.json")
	svc := NewService(ledgerPath)

	// Day 1: 100,000 CNY cash + 100 shares VOO ($100, FX=8.0 -> 80,000 + 20,000 cash = 100,000)
	day1 := cst(2026, 11, 2, 16, 0, 0)
	svc.SetClockForTest(func() time.Time { return day1 })
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "主账户", CashCurrency: "CNY", CashAmount: "20000",
		SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "100000",
		AddPosition: true, Market: MarketUS, Code: "VOO", Name: "VOO",
		Shares: "100", CostOrig: "10000", CostFXRate: "8.0",
	}); err != nil {
		t.Fatal(err)
	}
	qDay1 := map[string]QuoteInput{
		"VOO": {Symbol: "VOO", Price: 100, Currency: "USD", Status: QuoteFresh, SessionState: market.StateRegular, Source: "HistDay1", TradeTime: day1.Unix()},
	}
	fxDay1 := FXInput{Available: true, Rate: 8.0, At: day1.Unix(), Source: "HistFX1"}
	svc.Snapshot(qDay1, fxDay1, "")

	// Day 2: VOO = $103 -> 82,400 + 20,000 = 102,400 (+2,400, +2.40%)
	day2 := cst(2026, 11, 3, 16, 0, 0)
	svc.SetClockForTest(func() time.Time { return day2 })
	qDay2 := map[string]QuoteInput{
		"VOO": {Symbol: "VOO", Price: 103, Currency: "USD", Status: QuoteFresh, SessionState: market.StateRegular, Source: "HistDay2", TradeTime: day2.Unix()},
	}
	fxDay2 := FXInput{Available: true, Rate: 8.0, At: day2.Unix(), Source: "HistFX2"}
	svc.Snapshot(qDay2, fxDay2, "")

	// Day 3 (today): VOO = $110 -> 88,000 + 20,000 = 108,000
	day3 := cst(2026, 11, 4, 16, 0, 0)
	svc.SetClockForTest(func() time.Time { return day3 })
	qDay3 := map[string]QuoteInput{
		"VOO": {Symbol: "VOO", Price: 110, Currency: "USD", Status: QuoteFresh, SessionState: market.StateRegular, Source: "HistDay3", TradeTime: day3.Unix()},
	}
	fxDay3 := FXInput{Available: true, Rate: 8.0, At: day3.Unix(), Source: "HistFX3"}
	svc.Snapshot(qDay3, fxDay3, "")

	// On Day 3, user backdates a forgotten CNY deposit (+20,000) on Day 2 at 12:00 CST.
	// Must recompute Day 2 and Day 3 using EACH DAY'S SAVED quotes ($103 on Day 2, $110 on Day 3),
	// NOT today's $110 for Day 2, and fallback to Dietz estimate since midday Day 2 flow lacks midday stock valuation!
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "back-dep", Type: TxDeposit, Account: "主账户", Currency: "CNY", Amount: "20000",
		OccurredAt: FormatSortableTime(cst(2026, 11, 3, 12, 0, 0)),
	}); err != nil {
		t.Fatal(err)
	}
	perfAfterAdd, err := svc.Performance()
	if err != nil {
		t.Fatal(err)
	}
	// Day 2 closing becomes 102,400 + 20,000 = 122,400 (saved $103 quote preserved!)
	assertNear(t, "backdated day2 closing", perfAfterAdd.Daily[1].ClosingAssetsCNY, 122400, 0.01)
	assertNear(t, "backdated day2 pnl", perfAfterAdd.Daily[1].PeriodPnLCNY, 2400, 0.01)
	addedDay := perfAfterAdd.Windows["m1"].Points["2026-11-03"]
	assertNear(t, "backdated interval inflow", addedDay.NetFlowCNY, 20000, 0.01)
	assertNear(t, "backdated interval PnL", addedDay.PnLCNY, 2400, 0.01)
	if perfAfterAdd.Daily[1].PeriodMethod != MethodDietz || perfAfterAdd.Daily[1].Quality != QualityEstimate {
		t.Fatalf("expected Modified Dietz estimate for backdated stock-day flow, got %s/%s", perfAfterAdd.Daily[1].PeriodMethod, perfAfterAdd.Daily[1].Quality)
	}
	// Verify historical quote source & price on Day 2 remained HistDay2 (never replaced by Day 3 HistDay3)
	hist, _ := LoadHistoryFrom(svc.HistoryPath())
	if hist.Days["2026-11-03"].Quotes["VOO"].Source != "HistDay2" || hist.Days["2026-11-03"].Quotes["VOO"].Price != 103 {
		t.Fatalf("day2 quote mutated/overwritten: %+v", hist.Days["2026-11-03"].Quotes["VOO"])
	}

	// Edit backdated deposit amount from 20,000 -> 30,000
	if _, err := svc.ApplyEditTransaction(Transaction{
		ID: "back-dep", Type: TxDeposit, Account: "主账户", Currency: "CNY", Amount: "30000",
		OccurredAt: FormatSortableTime(cst(2026, 11, 3, 12, 0, 0)),
	}); err != nil {
		t.Fatal(err)
	}
	perfAfterEdit, _ := svc.Performance()
	assertNear(t, "edited day2 closing", perfAfterEdit.Daily[1].ClosingAssetsCNY, 132400, 0.01)
	assertNear(t, "edited day3 closing", perfAfterEdit.Daily[2].ClosingAssetsCNY, 138000, 0.01)
	assertNear(t, "edited interval inflow", perfAfterEdit.Windows["m1"].Points["2026-11-04"].NetFlowCNY, 30000, 0.01)

	// Delete backdated deposit -> restores original exact assets and PnL!
	if err := svc.DeleteTransaction("back-dep"); err != nil {
		t.Fatal(err)
	}
	perfAfterDel, _ := svc.Performance()
	assertNear(t, "deleted day2 closing", perfAfterDel.Daily[1].ClosingAssetsCNY, 102400, 0.01)
	assertNear(t, "deleted day3 closing", perfAfterDel.Daily[2].ClosingAssetsCNY, 108000, 0.01)
	assertNear(t, "deleted day3 cumRet", perfAfterDel.Daily[2].CumReturnPct, 8.0, 0.001)
	deletedDay := perfAfterDel.Windows["m1"].Points["2026-11-04"]
	assertNear(t, "deleted interval inflow", deletedDay.NetFlowCNY, 0, 0.01)
	assertNear(t, "deleted interval return", deletedDay.ReturnPct, 8.0, 0.001)
}

func TestHistoryStoreMissingQuotesWeekendClosedCarryForwardAndCorruptGuard(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "portfolio.json")
	svc := NewService(ledgerPath)

	// Fri 2026-11-06: CN ETF only (159632.SZ) + CNY cash
	fri := cst(2026, 11, 6, 15, 30, 0)
	svc.SetClockForTest(func() time.Time { return fri })
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "A股户", CashCurrency: "CNY", CashAmount: "10000",
		SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "30000",
		AddPosition: true, Market: MarketSZSE, Code: "159632", Name: "纳指ETF",
		Shares: "10000", CostOrig: "20000",
	}); err != nil {
		t.Fatal(err)
	}
	svc.Snapshot(map[string]QuoteInput{
		"159632.SZ": {Symbol: "159632.SZ", Price: 2.0, Currency: "CNY", Status: QuoteClosedValid, SessionState: market.StateClosed, TradeTime: fri.Unix(), Source: "Tencent"},
	}, FXInput{}, "")

	// Inspect performance on Monday 2026-11-09 before Mon quote -> Sat & Sun should be 休市 (QualityClosed), Mon Pending!
	mon := cst(2026, 11, 9, 10, 0, 0)
	svc.SetClockForTest(func() time.Time { return mon })
	perf, err := svc.Performance()
	if err != nil {
		t.Fatal(err)
	}
	if len(perf.Daily) != 4 {
		t.Fatalf("expected 4 days Fri..Mon, got %d", len(perf.Daily))
	}
	if perf.Daily[1].Quality != QualityClosed || !perf.Daily[1].IsCarryForward || !strings.Contains(perf.Daily[1].StatusBadge, "休市") {
		t.Fatalf("Sat should carry forward as 休市, got %+v", perf.Daily[1])
	}
	if perf.Daily[2].Quality != QualityClosed || !perf.Daily[2].IsCarryForward || !strings.Contains(perf.Daily[2].StatusBadge, "休市") {
		t.Fatalf("Sun should carry forward as 休市, got %+v", perf.Daily[2])
	}
	if perf.Daily[3].Quality != QualityPending || perf.Daily[3].ClosingAssetsCNY != nil {
		t.Fatalf("Mon trading day without quote must be Pending with nil ClosingAssets, got %+v", perf.Daily[3])
	}

	// Missing quote on a brand new active day fails cleanly to Pending without writing partial total as TotalAssetsCNY.
	snapMissing := svc.Snapshot(nil, FXInput{}, "quote missing")
	if !snapMissing.Summary.TotalAssetsPending {
		t.Fatalf("expected pending snapshot")
	}
	hist, _ := LoadHistoryFrom(svc.HistoryPath())
	if hist.Days["2026-11-09"].TotalAssetsCNY != "" || hist.Days["2026-11-09"].Quality != QualityPending {
		t.Fatalf("missing quote wrote invalid non-empty total: %+v", hist.Days["2026-11-09"])
	}

	// Corrupt portfolio_history.json must preserve original file & surface error cleanly until reset.
	corruptRaw := `{"version":99,"days":{}}`
	if err := os.WriteFile(svc.HistoryPath(), []byte(corruptRaw), 0600); err != nil {
		t.Fatal(err)
	}
	badSvc := NewService(ledgerPath)
	if badSvc.HistoryError() == "" {
		t.Fatal("expected HistoryError for future version v99")
	}
	rawAfter, _ := os.ReadFile(badSvc.HistoryPath())
	if string(rawAfter) != corruptRaw {
		t.Fatal("corrupt history file was overwritten instead of preserved")
	}
	if _, err := badSvc.Performance(); err == nil {
		t.Fatal("expected Performance() error on unreadable history")
	}
	backup, err := badSvc.ResetCorruptHistoryFile()
	if err != nil || backup == "" {
		t.Fatalf("ResetCorruptHistoryFile failed: backup=%q err=%v", backup, err)
	}
	if badSvc.HistoryError() != "" {
		t.Fatalf("expected cleared HistoryError after reset")
	}
}

func TestAccountReturnReconcilesWithSummaryAndKeepsTrackedOrigin(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "portfolio.json")
	day := cst(2026, time.November, 9, 10, 0, 0)
	now := day
	svc := NewService(ledgerPath)
	svc.SetClockForTest(func() time.Time { return now })
	if err := svc.AddOpeningDirect(AddOpeningRequest{
		Account: "Test", CashCurrency: "CNY", CashAmount: "10000",
		SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "110000",
		AddPosition: true, Market: MarketUS, Code: "VOO", Name: "VOO",
		Shares: "100", CostOrig: "10000", CostFXRate: "8",
	}); err != nil {
		t.Fatal(err)
	}
	deposit := func(id, amount string, at time.Time) {
		t.Helper()
		if _, err := svc.ApplyTransaction(Transaction{
			ID: id, Type: TxDeposit, Account: "Test", Currency: "CNY",
			Amount: amount, OccurredAt: FormatSortableTime(at),
		}); err != nil {
			t.Fatal(err)
		}
	}
	deposit("before-tracking", "10000", day.Add(-24*time.Hour))
	snapshot := func(price float64) ValuationSnapshot {
		quote := QuoteInput{Symbol: "VOO", Price: price, Currency: "USD", Status: QuoteFresh, TradeTime: now.Unix()}
		fx := FXInput{Available: true, Rate: 8, At: now.Unix()}
		return svc.Snapshot(map[string]QuoteInput{"VOO": quote}, fx, "")
	}

	first := snapshot(100)
	assertNear(t, "account includes pre-tracking deposit", first.Performance.Daily[0].NetInvestedCNY, 120000, 0.001)
	assertNear(t, "first tracked return", first.Performance.Daily[0].CumReturnPct, 0, 1e-9)

	now = day.Add(3 * time.Hour)
	snapshot(103)
	deposit("after-price-rise", "20000", now)
	now = now.Add(2 * time.Minute)
	latest := snapshot(103)
	expectedAccountReturn := -17600.0 / 140000 * 100
	assertNear(t, "summary", latest.Summary.TotalReturnPct, expectedAccountReturn, 1e-8)
	for _, series := range [][]PerformancePoint{latest.Performance.Today, latest.Performance.Daily, latest.Performance.Weekly, latest.Performance.Monthly} {
		point := series[len(series)-1]
		assertNear(t, "account rate", point.AccountReturnPct, *latest.Summary.TotalReturnPct, 0)
		assertNear(t, "account P&L", point.AccountPnLCNY, -17600, 0.001)
		assertNear(t, "tracked rate", point.CumReturnPct, 2.4, 1e-8)
	}
	assertNear(t, "first intraday point stays at zero", latest.Performance.Today[0].CumReturnPct, 0, 1e-9)

	if err := svc.SetOpeningNetInvested(false, "", ""); err != nil {
		t.Fatal(err)
	}
	unknown := snapshot(103)
	point := unknown.Performance.Daily[0]
	if point.AccountReturnPct != nil || point.AccountPnLCNY != nil || point.NetInvestedCNY != nil {
		t.Fatalf("unknown invested capital treated as known: %+v", point)
	}
	assertNear(t, "tracked rate after capital correction", point.CumReturnPct, 2.4, 1e-8)
	if len(unknown.Performance.Today) < len(latest.Performance.Today) {
		t.Fatal("editing net invested capital discarded today's market observations")
	}
}

func TestHistoryStoreRecoversLegacyAnchorFromRecordedSample(t *testing.T) {
	dir := t.TempDir()
	at := cst(2026, time.November, 9, 10, 0, 0)
	closeAt := at.Add(4 * time.Hour)
	date := ToBeijingDate(at)
	h := emptyHistoryFile()
	h.Days[date] = HistoricalDay{
		Date: date, IsOriginAnchor: true, OriginStartTime: FormatSortableTime(at),
		OpeningKnown: true, OpeningAssetsCNY: "102000.00", ValuedAt: FormatSortableTime(closeAt),
		TotalAssetsCNY: "102400.00", Quality: QualityVerified,
	}
	h.IntradayDate = date
	h.Intraday = []IntradayRecord{
		{At: FormatSortableTime(at), TotalAssetsCNY: "100000.00", Quality: QualityVerified},
		{At: FormatSortableTime(closeAt), TotalAssetsCNY: "102400.00", Quality: QualityVerified},
	}
	ledgerPath := filepath.Join(dir, "portfolio.json")
	if err := SaveHistoryTo(HistoryPathForLedger(ledgerPath), h); err != nil {
		t.Fatal(err)
	}
	svc := NewService(ledgerPath)
	svc.SetClockForTest(func() time.Time { return closeAt })
	perf, err := svc.Performance()
	if err != nil {
		t.Fatal(err)
	}
	assertNear(t, "restored cumulative anchor", perf.Daily[0].OpeningAssetsCNY, 100000, 0)
	assertNear(t, "restored first sample", perf.Today[0].CumReturnPct, 0, 1e-9)
	assertNear(t, "restored daily return", perf.Daily[0].CumReturnPct, 2.4, 1e-8)
	svc.FlushHistory()
	persisted, err := LoadHistoryFrom(svc.HistoryPath())
	if err != nil || persisted.Days[date].OpeningAssetsCNY != "100000.00" {
		t.Fatalf("failed to persist recovered baseline: %v", err)
	}
}

func TestCalendarDayReturnUsesOpeningSharesAndPreservesTrackingAnchor(t *testing.T) {
	ledgerPath := filepath.Join(t.TempDir(), "portfolio.json")
	midnight := cst(2026, time.December, 1, 0, 0, 0)
	initial := FormatSortableTime(midnight.AddDate(0, 0, -2))
	ledger := Ledger{
		Version: LedgerVersion, BaseCurrency: "CNY",
		Opening: OpeningState{
			ImportedAt: initial,
			Cash:       []OpeningCash{{Account: "Test", Currency: "CNY", Amount: "10000"}},
			Positions: []OpeningPosition{
				{ID: "etf", Account: "Test", Name: "ETF", Market: MarketSZSE, Symbol: "159632.SZ",
					SymbolKey: "159632.SZ", Currency: "CNY", Shares: "40000", CostOrig: "96000", ValuationMode: ModeLive},
				{ID: "proxy", Account: "Test", Name: "Fund", SymbolKey: "MANUAL:Fund", Currency: "CNY",
					ValuationMode: ModeBenchmark, BenchmarkSymbol: "QQQ", BenchmarkPrice: "100", BenchmarkMarketValue: "20000",
					BenchmarkTime: initial, BenchmarkSharesUnchanged: true},
			},
		},
	}
	if err := SaveLedgerTo(ledgerPath, ledger); err != nil {
		t.Fatal(err)
	}
	svc := NewService(ledgerPath)
	now := midnight.Add(10 * time.Hour)
	svc.SetClockForTest(func() time.Time { return now })
	quoteInputs := func(etf, qqq float64) map[string]QuoteInput {
		return map[string]QuoteInput{
			"159632.SZ": {Price: etf, PreviousClose: 2.4, Currency: "CNY", TradeTime: now.Unix(), Status: QuoteFresh},
			"QQQ":       {Price: qqq, Currency: "USD", TradeTime: now.Unix(), Status: QuoteFresh},
		}
	}
	snapshot := func(etf, qqq float64) ValuationSnapshot {
		return svc.Snapshot(quoteInputs(etf, qqq), FXInput{}, "")
	}
	first := snapshot(2.392, 101)
	if first.Performance == nil || len(first.Performance.Today) != 1 {
		t.Fatalf("expected a first intraday valuation: %+v", first.Performance)
	}
	firstPoint := first.Performance.Today[0]
	if firstPoint.PeriodPnLCNY != nil || firstPoint.PeriodReturnPct != nil || firstPoint.PeriodOpeningSource != openingMissing {
		t.Fatalf("an after-midnight US quote must not seed the midnight basis: %+v", firstPoint)
	}
	assertNear(t, "tracking starts at the first observed valuation", firstPoint.CumPnLCNY, 0, 0)
	assertNear(t, "tracking basis", firstPoint.CumOpeningAssetsCNY, 125880, 0)

	// Supply the last completed historical bar, as stored by the quote worker.
	date := ToBeijingDate(midnight)
	day := svc.history.Days[date]
	day.DayStartMarket = &OriginMarketInputs{
		Quotes: map[string]HistoricalQuote{
			"QQQ": {Price: 100, TradeTime: midnight.Unix(), Currency: "USD", Status: QuoteDelayed},
		},
	}
	svc.history.Days[date] = day
	now = now.Add(2 * time.Hour)
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "buy", Type: TxBuy, Account: "Test", Market: MarketSZSE, Code: "159632",
		Currency: "CNY", Quantity: "2000", Price: "2.38", Fee: "5", OccurredAt: FormatSortableTime(now),
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Hour)
	snapshot(2.387, 101)
	restarted := NewService(ledgerPath)
	restarted.SetClockForTest(func() time.Time { return now })
	perf, err := restarted.Performance()
	if err != nil {
		t.Fatal(err)
	}
	// Old shares -520, new shares +14, fee -5, benchmark +200.
	for _, series := range [][]PerformancePoint{perf.Today, perf.Daily, perf.Monthly} {
		pt := series[len(series)-1]
		assertNear(t, "calendar opening", pt.OpeningAssetsCNY, 126000, 0)
		assertNear(t, "calendar P&L", pt.PeriodPnLCNY, -311, 0)
		assertNear(t, "calendar return", pt.PeriodReturnPct, -311.0/126000*100, 1e-9)
		assertNear(t, "tracking P&L", pt.CumPnLCNY, -191, 0)
		if pt.PeriodStartAt != "2026-12-01 00:00:00 +08:00" || pt.Quality != QualityEstimate {
			t.Fatalf("incorrect opening timestamp or benchmark quality: %+v", pt)
		}
	}
	assertNear(t, "first calendar point includes gains/losses before tracking", perf.Today[0].PeriodPnLCNY, -120, 0)

	before, err := os.ReadFile(restarted.HistoryPath())
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	reportSnapshot, attribution := restarted.AnalysisSnapshot(quoteInputs(2.387, 101), FXInput{}, "")
	assertNear(t, "AI day return matches chart", reportSnapshot.Performance.Daily[0].PeriodPnLCNY, -311, 0)
	if attribution == nil || len(attribution.Positions) != 2 ||
		attribution.Positions[0].Symbol != "159632.SZ" || attribution.Positions[0].PnLCNY != -511 ||
		attribution.Positions[0].BuyCount != 1 || attribution.Positions[1].PnLCNY != 200 ||
		!attribution.Positions[1].Estimated || attribution.CashAndOtherCNY != 0 {
		t.Fatalf("attribution did not reconcile trades, fees and benchmark estimates: %+v", attribution)
	}
	after, err := os.ReadFile(restarted.HistoryPath())
	if err != nil || string(before) != string(after) {
		t.Fatalf("report took ownership of the chart's history file: %v", err)
	}
}

func TestQuoteGainsAndBeijingDayGainsUseDifferentBaselines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portfolio.json")
	midnight := cst(2026, time.December, 2, 0, 0, 0)
	now := midnight.Add(15 * time.Hour)
	opened := FormatSortableTime(midnight.AddDate(0, 0, -1))
	ledger := EmptyLedger()
	ledger.Opening = OpeningState{
		ImportedAt: opened,
		Positions: []OpeningPosition{
			{ID: "local", Account: "Test", Market: MarketSZSE, Symbol: "159632.SZ",
				SymbolKey: "159632.SZ", Currency: "CNY", Shares: "100", CostOrig: "10000", ValuationMode: ModeLive},
			{ID: "proxy", Account: "Test", Name: "Fund", SymbolKey: "MANUAL:Fund", Currency: "CNY",
				ValuationMode: ModeBenchmark, BenchmarkSymbol: "QQQ", BenchmarkPrice: "100", BenchmarkMarketValue: "12000",
				BenchmarkTime: opened, BenchmarkSharesUnchanged: true},
		},
	}
	if err := SaveLedgerTo(path, ledger); err != nil {
		t.Fatal(err)
	}
	svc := NewService(path)
	svc.SetClockForTest(func() time.Time { return now })
	date := ToBeijingDate(now)
	svc.history = emptyHistoryFile()
	previous := ToBeijingDate(midnight.AddDate(0, 0, -1))
	svc.history.Days[previous] = HistoricalDay{
		Date: previous, ValuedAt: opened, Quality: QualityVerified,
		TotalAssetsCNY: "22000.00", IsOriginAnchor: true,
	}
	svc.history.Days[date] = HistoricalDay{
		Date: date,
		DayStartMarket: &OriginMarketInputs{Quotes: map[string]HistoricalQuote{
			"QQQ": {Price: 100, TradeTime: midnight.Unix(), Currency: "USD", Status: QuoteDelayed},
		}},
	}
	snapshot := svc.Snapshot(map[string]QuoteInput{
		"159632.SZ": {Price: 104.70, PreviousClose: 100, ChangeBase: 100, Currency: "CNY", TradeTime: now.Unix(), Status: QuoteFresh},
		"QQQ":       {Price: 101, ChangeBase: 101, Currency: "USD", TradeTime: now.Unix(), Status: QuoteFresh},
	}, FXInput{}, "")
	assertNear(t, "holdings quote gain", snapshot.Summary.DailyUnrealizedCNY, 470, 0.01)
	perf := snapshot.Performance
	if perf == nil || len(perf.Daily) == 0 || len(perf.Today) == 0 {
		t.Fatal("expected a daily and intraday valuation")
	}
	assertNear(t, "calendar day portfolio gain", perf.Daily[len(perf.Daily)-1].PeriodPnLCNY, 590, 0.01)
	assertNear(t, "calendar day gain on the chart", perf.Today[len(perf.Today)-1].PeriodPnLCNY, 590, 0.01)

	// A stored sample at the same second can predate a recalculation of the daily valuation.
	svc.history.Intraday[len(svc.history.Intraday)-1].TotalAssetsCNY = "22470.00"
	reloaded, err := svc.Performance()
	if err != nil {
		t.Fatal(err)
	}
	assertNear(t, "intraday end uses the current daily valuation at the same second", reloaded.Today[len(reloaded.Today)-1].PeriodPnLCNY, 590, 0.01)
}
