package portfolio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func buildCaseAService(t *testing.T, dir string) (*Service, map[string]QuoteInput) {
	t.Helper()
	svc := NewService(filepath.Join(dir, "portfolio.json"))
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	svc.SetClockForTest(fixedClock(now))

	if _, err := svc.ApplyTransaction(Transaction{
		ID: "tx-dep-1", Type: TxDeposit, Account: "券商", Currency: "CNY", Amount: "100000",
		OccurredAt: now.Add(-3 * time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "tx-buy-1", Type: TxBuy, Account: "券商", Market: MarketSZSE, Code: "159632", Name: "纳指ETF", Currency: "CNY",
		Quantity: "10000", Price: "2.000", Fee: "10", OccurredAt: now.Add(-2 * time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "tx-buy-2", Type: TxBuy, Account: "券商", Market: MarketSZSE, Code: "159655", Name: "标普500ETF", Currency: "CNY",
		Quantity: "5000", Price: "4.000", Fee: "10", OccurredAt: now.Add(-1 * time.Minute).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}

	quotes := map[string]QuoteInput{
		"159632.SZ": {
			Symbol: "159632.SZ", Name: "纳指ETF", Price: 2.200, ChangePercent: 10.00, Currency: "CNY",
			TradeTime: now.Unix(), ReceivedAt: now.Unix(), SessionState: market.StateRegular, SessionLabel: "盘中 (Regular)",
			Source: "Tencent Finance", Decimals: 3, Status: QuoteFresh,
		},
		"159655.SZ": {
			Symbol: "159655.SZ", Name: "标普500ETF", Price: 3.800, ChangePercent: (3.800 - 3.600) / 3.600 * 100.0, Currency: "CNY",
			TradeTime: now.Unix(), ReceivedAt: now.Unix(), SessionState: market.StateRegular, SessionLabel: "盘中 (Regular)",
			Source: "Tencent Finance", Decimals: 3, Status: QuoteFresh,
		},
	}
	return svc, quotes
}

func assertCaseA(t *testing.T, snap ValuationSnapshot) {
	t.Helper()
	if snap.Summary.NetInvestedCNY == nil || !almostEqual(*snap.Summary.NetInvestedCNY, 100000, 0.001) {
		t.Fatalf("net invested = %v", snap.Summary.NetInvestedCNY)
	}
	if snap.Summary.CashTotalCNY == nil || !almostEqual(*snap.Summary.CashTotalCNY, 59980, 0.001) {
		t.Fatalf("cash = %v", snap.Summary.CashTotalCNY)
	}
	if snap.Summary.TotalAssetsCNY == nil || !almostEqual(*snap.Summary.TotalAssetsCNY, 100980, 0.001) {
		t.Fatalf("total assets = %v", snap.Summary.TotalAssetsCNY)
	}
	if snap.Summary.UnrealizedPnLCNY == nil || !almostEqual(*snap.Summary.UnrealizedPnLCNY, 980, 0.001) {
		t.Fatalf("unrealized = %v", snap.Summary.UnrealizedPnLCNY)
	}
	if snap.Summary.ClosedLossCNY == nil || !almostEqual(*snap.Summary.ClosedLossCNY, 0, 0.001) {
		t.Fatalf("closed loss = %v", snap.Summary.ClosedLossCNY)
	}
	if snap.Summary.TotalLossCNY == nil || !almostEqual(*snap.Summary.TotalLossCNY, -980, 0.001) {
		t.Fatalf("total loss = %v", snap.Summary.TotalLossCNY)
	}
	if len(snap.Positions) != 2 {
		t.Fatalf("positions len = %d", len(snap.Positions))
	}
	p1, p2 := snap.Positions[0], snap.Positions[1]
	if p1.Symbol != "159632.SZ" || !almostEqual(*p1.CostCNY, 20010, 0.001) || !almostEqual(*p1.MarketValueCNY, 22000, 0.001) ||
		!almostEqual(*p1.WeightPct, 21.79, 0.01) || !almostEqual(*p1.UnrealizedCNY, 1990, 0.001) {
		t.Fatalf("p1 mismatch: %+v", p1)
	}
	if p2.Symbol != "159655.SZ" || !almostEqual(*p2.CostCNY, 20010, 0.001) || !almostEqual(*p2.MarketValueCNY, 19000, 0.001) ||
		!almostEqual(*p2.WeightPct, 18.82, 0.01) || !almostEqual(*p2.UnrealizedCNY, -1010, 0.001) ||
		!almostEqual(*p2.QuoteChangePct, 5.56, 0.01) || !almostEqual(*p2.UnrealizedPct, -5.05, 0.01) {
		t.Fatalf("p2 mismatch: %+v", p2)
	}
}

func TestSection5CasesAtoH(t *testing.T) {
	t.Run("CaseA_TwoCNYETFs", func(t *testing.T) {
		svc, quotes := buildCaseAService(t, t.TempDir())
		snap := svc.Snapshot(quotes, FXInput{}, "")
		assertCaseA(t, snap)
	})

	t.Run("CaseB_QuoteChangeAndIdempotentReplay", func(t *testing.T) {
		svc, quotes := buildCaseAService(t, t.TempDir())
		q1 := quotes["159632.SZ"]
		q1.Price = 2.210
		quotes["159632.SZ"] = q1

		var first ValuationSnapshot
		for i := 0; i < 10; i++ {
			snap := svc.Snapshot(quotes, FXInput{}, "")
			if snap.Summary.TotalAssetsCNY == nil || !almostEqual(*snap.Summary.TotalAssetsCNY, 101080, 0.001) {
				t.Fatalf("iter %d total assets = %v", i, snap.Summary.TotalAssetsCNY)
			}
			if snap.Summary.UnrealizedPnLCNY == nil || !almostEqual(*snap.Summary.UnrealizedPnLCNY, 1080, 0.001) {
				t.Fatalf("iter %d unrealized = %v", i, snap.Summary.UnrealizedPnLCNY)
			}
			if snap.Summary.CashTotalCNY == nil || !almostEqual(*snap.Summary.CashTotalCNY, 59980, 0.001) {
				t.Fatalf("iter %d cash = %v", i, snap.Summary.CashTotalCNY)
			}
			if snap.Summary.NetInvestedCNY == nil || !almostEqual(*snap.Summary.NetInvestedCNY, 100000, 0.001) {
				t.Fatalf("iter %d net invested = %v", i, snap.Summary.NetInvestedCNY)
			}
			if i == 0 {
				first = snap
			} else if *snap.Positions[0].MarketValueCNY != *first.Positions[0].MarketValueCNY {
				t.Fatalf("quote replay mutated MV")
			}
		}
	})

	t.Run("CaseC_PartialSellAndCumulativeBuy", func(t *testing.T) {
		svc, quotes := buildCaseAService(t, t.TempDir())
		sellView, err := svc.ApplyTransaction(Transaction{
			ID: "tx-sell-1", Type: TxSell, Account: "券商", Market: MarketSZSE, Code: "159632", Currency: "CNY",
			Quantity: "2000", Price: "2.200", Fee: "4", OccurredAt: "2026-11-10T10:05:00+08:00",
		})
		if err != nil {
			t.Fatal(err)
		}
		if sellView.RealizedPnLCNY == nil || !almostEqual(*sellView.RealizedPnLCNY, 394, 0.001) {
			t.Fatalf("realized = %v", sellView.RealizedPnLCNY)
		}
		snap := svc.Snapshot(quotes, FXInput{}, "")
		if !almostEqual(*snap.Summary.CashTotalCNY, 64376, 0.001) {
			t.Fatalf("cash = %v", snap.Summary.CashTotalCNY)
		}
		if !almostEqual(*snap.Summary.TotalAssetsCNY, 100976, 0.001) {
			t.Fatalf("total = %v", snap.Summary.TotalAssetsCNY)
		}
		if !almostEqual(*snap.Summary.UnrealizedPnLCNY, 582, 0.001) {
			t.Fatalf("unrealized = %v", snap.Summary.UnrealizedPnLCNY)
		}
		if !almostEqual(*snap.Summary.TotalLossCNY, -976, 0.001) || !almostEqual(*snap.Summary.ClosedLossCNY, -394, 0.001) {
			t.Fatalf("loss breakdown = totalLoss=%v closedLoss=%v", snap.Summary.TotalLossCNY, snap.Summary.ClosedLossCNY)
		}
		if !almostEqual(*snap.Summary.NetInvestedCNY, 100000, 0.001) {
			t.Fatalf("net invested = %v", snap.Summary.NetInvestedCNY)
		}
		p1 := snap.Positions[0]
		if !almostEqual(*p1.Shares, 8000, 0.001) || !almostEqual(*p1.CostCNY, 16008, 0.001) {
			t.Fatalf("p1 post sell: %+v", p1)
		}
		if p1.BuyCumCNY == nil || !almostEqual(*p1.BuyCumCNY, 20010, 0.001) {
			t.Fatalf("cumulative buy mutated by sell: %v", p1.BuyCumCNY)
		}
	})

	t.Run("CaseD_DirectOpeningAndMovingAverage", func(t *testing.T) {
		dir := t.TempDir()
		svc := NewService(filepath.Join(dir, "portfolio.json"))
		if err := svc.AddOpeningDirect(AddOpeningRequest{
			Account: "券商", SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "100000",
			CashCurrency: "CNY", CashAmount: "59980",
			AddPosition: true, Market: MarketSZSE, Code: "159632", Name: "纳指ETF", Shares: "10000", CostOrig: "20010",
		}); err != nil {
			t.Fatal(err)
		}
		if err := svc.AddOpeningDirect(AddOpeningRequest{
			Account: "券商", AddPosition: true, Market: MarketSZSE, Code: "159655", Name: "标普500ETF", Shares: "5000", CostOrig: "20010",
		}); err != nil {
			t.Fatal(err)
		}
		_, quotes := buildCaseAService(t, t.TempDir())
		assertCaseA(t, svc.Snapshot(quotes, FXInput{}, ""))

		// Part 2: fresh empty account moving average test
		svc2 := NewService(filepath.Join(t.TempDir(), "portfolio.json"))
		if _, err := svc2.ApplyTransaction(Transaction{ID: "d1", Type: TxDeposit, Account: "测试", Currency: "CNY", Amount: "1000", OccurredAt: "2026-11-10T10:00:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc2.ApplyTransaction(Transaction{ID: "b1", Type: TxBuy, Account: "测试", Market: MarketSZSE, Code: "000001", Name: "平安银行", Currency: "CNY", Quantity: "10", Price: "10", Fee: "0", OccurredAt: "2026-11-10T10:01:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc2.ApplyTransaction(Transaction{ID: "b2", Type: TxBuy, Account: "测试", Market: MarketSZSE, Code: "000001", Currency: "CNY", Quantity: "10", Price: "20", Fee: "0", OccurredAt: "2026-11-10T10:02:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		snapMid := svc2.Snapshot(nil, FXInput{}, "")
		if !almostEqual(*snapMid.Positions[0].CostCNY, 300, 0.001) || !almostEqual(*snapMid.Positions[0].AvgCostOrig, 15, 0.001) || !almostEqual(*snapMid.Positions[0].BuyCumCNY, 300, 0.001) {
			t.Fatalf("moving avg before sell: %+v", snapMid.Positions[0])
		}
		sv, err := svc2.ApplyTransaction(Transaction{ID: "s1", Type: TxSell, Account: "测试", Market: MarketSZSE, Code: "000001", Currency: "CNY", Quantity: "5", Price: "20", Fee: "0", OccurredAt: "2026-11-10T10:03:00+08:00"})
		if err != nil {
			t.Fatal(err)
		}
		if !almostEqual(*sv.RealizedPnLCNY, 25, 0.001) {
			t.Fatalf("realized = %v", sv.RealizedPnLCNY)
		}
		snapEnd := svc2.Snapshot(nil, FXInput{}, "")
		if !almostEqual(*snapEnd.Positions[0].CostCNY, 225, 0.001) || !almostEqual(*snapEnd.Summary.CashTotalCNY, 800, 0.001) {
			t.Fatalf("after sell: pos=%+v cash=%v", snapEnd.Positions[0], snapEnd.Summary.CashTotalCNY)
		}
	})

	t.Run("CaseE_IndependentFXChangeAndUSDOnlyCash", func(t *testing.T) {
		svc := NewService(filepath.Join(t.TempDir(), "portfolio.json"))
		if err := svc.AddOpeningDirect(AddOpeningRequest{
			Account: "美股账户", SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "7000",
			AddPosition: true, Market: MarketUS, Code: "VOO", Name: "VOO", Shares: "10", CostOrig: "1000", CostFXRate: "7.00",
		}); err != nil {
			t.Fatal(err)
		}
		if !svc.NeedsFX() {
			t.Fatal("expected NeedsFX to be true for USD position")
		}
		quotes := map[string]QuoteInput{
			"VOO": {Symbol: "VOO", Name: "VOO", Price: 100, ChangePercent: 0, Currency: "USD", TradeTime: time.Now().Unix(), ReceivedAt: time.Now().Unix(), SessionState: market.StateRegular, Decimals: 2, Status: QuoteFresh},
		}
		fx := FXInput{Available: true, Rate: 7.20, At: time.Now().Unix(), Source: "Yahoo Finance (CNY=X)"}
		snap := svc.Snapshot(quotes, fx, "")
		p := snap.Positions[0]
		if !almostEqual(*p.UnrealizedOrig, 0, 0.001) || !almostEqual(*p.CostCNY, 7000, 0.001) ||
			!almostEqual(*p.MarketValueCNY, 7200, 0.001) || !almostEqual(*p.UnrealizedCNY, 200, 0.001) {
			t.Fatalf("FX valuation mismatch: %+v", p)
		}

		// USD-only cash account
		cashSvc := NewService(filepath.Join(t.TempDir(), "portfolio.json"))
		if _, err := cashSvc.ApplyTransaction(Transaction{
			ID: "usd-dep", Type: TxDeposit, Account: "美元现金户", Currency: "USD", Amount: "100", FXRate: "7.00", OccurredAt: "2026-11-10T10:00:00+08:00",
		}); err != nil {
			t.Fatal(err)
		}
		if !cashSvc.NeedsFX() {
			t.Fatal("expected NeedsFX to be true for USD-only cash account")
		}
		cashSnap := cashSvc.Snapshot(nil, fx, "")
		if cashSnap.Summary.CashTotalCNY == nil || !almostEqual(*cashSnap.Summary.CashTotalCNY, 720, 0.001) {
			t.Fatalf("USD cash valuation = %v, want 720", cashSnap.Summary.CashTotalCNY)
		}
	})

	t.Run("CaseF_NullsErrorsLeadingZerosAndPersistence", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "portfolio.json")
		svc, quotes := buildCaseAService(t, dir)

		// Empty account check
		emptySvc := NewService(filepath.Join(t.TempDir(), "empty.json"))
		emptySnap := emptySvc.Snapshot(nil, FXInput{}, "")
		if !emptySnap.IsEmpty || emptySnap.Summary.TotalAssetsCNY == nil || *emptySnap.Summary.TotalAssetsCNY != 0 {
			t.Fatalf("empty account unexpected: %+v", emptySnap.Summary)
		}

		// Missing quote -> full total assets & all weights pending, valued portion & net invested kept
		partialQuotes := map[string]QuoteInput{"159632.SZ": quotes["159632.SZ"]}
		pendingSnap := svc.Snapshot(partialQuotes, FXInput{}, "")
		if !pendingSnap.Summary.TotalAssetsPending || pendingSnap.Summary.TotalAssetsCNY != nil {
			t.Fatalf("expected pending total assets: %+v", pendingSnap.Summary)
		}
		if !almostEqual(pendingSnap.Summary.ValuedTotalAssetsCNY, 59980+22000, 0.001) {
			t.Fatalf("valued portion = %v", pendingSnap.Summary.ValuedTotalAssetsCNY)
		}
		if pendingSnap.Summary.NetInvestedCNY == nil || *pendingSnap.Summary.NetInvestedCNY != 100000 {
			t.Fatalf("net invested hidden during pending valuation")
		}
		for _, p := range pendingSnap.Positions {
			if p.WeightPct != nil {
				t.Fatalf("expected nil weight when total assets pending, got %v", *p.WeightPct)
			}
		}

		// Cached quote offline mode
		cachedQuotes := map[string]QuoteInput{
			"159632.SZ": quotes["159632.SZ"],
			"159655.SZ": quotes["159655.SZ"],
		}
		c1 := cachedQuotes["159632.SZ"]
		c1.Status = QuoteCached
		cachedQuotes["159632.SZ"] = c1
		cachedSnap := svc.Snapshot(cachedQuotes, FXInput{}, "network offline")
		if !cachedSnap.Summary.HasCachedEstimate || cachedSnap.Summary.TotalAssetsCNY == nil {
			t.Fatalf("expected cached valuation: %+v", cachedSnap.Summary)
		}

		// Reject duplicate tx, oversell, overspend
		if _, err := svc.ApplyTransaction(Transaction{ID: "tx-buy-1", Type: TxDeposit, Account: "券商", Currency: "CNY", Amount: "1"}); !errors.Is(err, ErrDuplicateTransaction) {
			t.Fatalf("expected duplicate error, got %v", err)
		}
		if _, err := svc.ApplyTransaction(Transaction{ID: "oversell", Type: TxSell, Account: "券商", Market: MarketSZSE, Code: "159632", Currency: "CNY", Quantity: "99999", Price: "2"}); err == nil {
			t.Fatal("accepted oversell")
		}
		if _, err := svc.ApplyTransaction(Transaction{ID: "overspend", Type: TxWithdraw, Account: "券商", Currency: "CNY", Amount: "999999"}); err == nil {
			t.Fatal("accepted overspend withdraw")
		}

		// Failed atomic write leaves memory & disk unchanged
		svc.SetSaveHookForTest(func(string, Ledger) error { return errors.New("disk full") })
		if _, err := svc.ApplyTransaction(Transaction{ID: "fail-dep", Type: TxDeposit, Account: "券商", Currency: "CNY", Amount: "5000"}); err == nil {
			t.Fatal("expected save failure")
		}
		svc.SetSaveHookForTest(nil)
		if afterFail := svc.Snapshot(quotes, FXInput{}, ""); *afterFail.Summary.CashTotalCNY != 59980 {
			t.Fatalf("failed save mutated cash: %v", *afterFail.Summary.CashTotalCNY)
		}

		// Full sell releases rounding tail & 000001 keeps market and 6 digits
		if _, err := svc.ApplyTransaction(Transaction{ID: "buy-000001", Type: TxBuy, Account: "券商", Market: MarketSZSE, Code: "000001", Name: "平安银行", Currency: "CNY", Quantity: "3", Price: "10.00", Fee: "1", OccurredAt: "2026-11-10T10:10:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ApplyTransaction(Transaction{ID: "sell-000001-part", Type: TxSell, Account: "券商", Market: MarketSZSE, Code: "000001", Currency: "CNY", Quantity: "1", Price: "11.00", Fee: "0", OccurredAt: "2026-11-10T10:11:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ApplyTransaction(Transaction{ID: "sell-000001-rest", Type: TxSell, Account: "券商", Market: MarketSZSE, Code: "000001", Currency: "CNY", Quantity: "2", Price: "11.00", Fee: "0", OccurredAt: "2026-11-10T10:12:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		// Restart from disk and check 000001 in transactions + code preserved
		restarted := NewService(path)
		snapRestart := restarted.Snapshot(quotes, FXInput{}, "")
		found000001 := false
		for _, tx := range snapRestart.Transactions {
			if tx.Symbol == "000001.SZ" {
				if tx.Code != "000001" {
					t.Fatalf("leading zero lost: %q", tx.Code)
				}
				found000001 = true
			}
		}
		if !found000001 {
			t.Fatal("missing 000001.SZ after restart")
		}
		for _, p := range snapRestart.Positions {
			if p.Symbol == "000001.SZ" {
				t.Fatal("fully sold position still active")
			}
		}

		// Corrupt file preservation
		corruptPath := filepath.Join(t.TempDir(), "portfolio.json")
		if err := os.WriteFile(corruptPath, []byte("{corrupt"), 0600); err != nil {
			t.Fatal(err)
		}
		corruptSvc := NewService(corruptPath)
		if corruptSvc.LoadError() == "" {
			t.Fatal("expected load error for corrupt file")
		}
		if raw, _ := os.ReadFile(corruptPath); string(raw) != "{corrupt" {
			t.Fatal("corrupt original file was overwritten")
		}
	})

	t.Run("CaseG_ExportFrozenSnapshotAndXLSXReadback", func(t *testing.T) {
		dir := t.TempDir()
		svc, quotes := buildCaseAService(t, dir)
		frozenSnap := svc.Snapshot(quotes, FXInput{}, "")
		bundle := ExportBundle{Snapshot: frozenSnap}

		// Mutate price & record trade AFTER freezing
		q1 := quotes["159632.SZ"]
		q1.Price = 2.210
		quotes["159632.SZ"] = q1
		if _, err := svc.ApplyTransaction(Transaction{ID: "after-freeze", Type: TxDeposit, Account: "券商", Currency: "CNY", Amount: "5000"}); err != nil {
			t.Fatal(err)
		}
		liveSnap := svc.Snapshot(quotes, FXInput{}, "")
		if !almostEqual(*liveSnap.Summary.TotalAssetsCNY, 106080, 0.001) {
			t.Fatalf("live screen didn't update: %v", *liveSnap.Summary.TotalAssetsCNY)
		}

		outXLSX := filepath.Join(dir, "caseA.xlsx")
		if err := ExportXLSX(bundle, outXLSX); err != nil {
			t.Fatal(err)
		}
		wb := readXLSXForTest(t, outXLSX)
		if len(wb.sheets) != 3 || wb.sheets[0].name != "资产总览" || wb.sheets[1].name != "持仓明细" || wb.sheets[2].name != "交易流水" {
			t.Fatalf("unexpected sheets: %+v", wb.sheets)
		}
		// Check Case A frozen total assets 100980, cash 59980, unrealized 980 in 资产总览
		overview := wb.sheets[0]
		assertCellNum(t, overview, "当前总资产（含现金）", 100980)
		assertCellNum(t, overview, "现金合计（折合 CNY）", 59980)
		assertCellNum(t, overview, "当前持仓浮盈亏（CNY）", 980)

		// Check 持仓明细 has text code "159632" and percentage cell 0.21786...
		holdings := wb.sheets[1]
		row := findRowByCellText(holdings, "159632")
		if row == nil {
			t.Fatal("missing 159632 in 持仓明细")
		}
		if row[4].cellType != "s" {
			t.Fatalf("code cell type = %q, want text ('s')", row[4].cellType)
		}
	})

	t.Run("CaseH_DepositThenWithdraw", func(t *testing.T) {
		svc, quotes := buildCaseAService(t, t.TempDir())
		if _, err := svc.ApplyTransaction(Transaction{ID: "h-dep", Type: TxDeposit, Account: "券商", Currency: "CNY", Amount: "1000", OccurredAt: "2026-11-10T10:10:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ApplyTransaction(Transaction{ID: "h-wd", Type: TxWithdraw, Account: "券商", Currency: "CNY", Amount: "400", OccurredAt: "2026-11-10T10:11:00+08:00"}); err != nil {
			t.Fatal(err)
		}
		snap := svc.Snapshot(quotes, FXInput{}, "")
		if !almostEqual(*snap.Summary.NetInvestedCNY, 100600, 0.001) ||
			!almostEqual(*snap.Summary.CashTotalCNY, 60580, 0.001) ||
			!almostEqual(*snap.Summary.TotalAssetsCNY, 101580, 0.001) ||
			!almostEqual(*snap.Summary.UnrealizedPnLCNY, 980, 0.001) {
			t.Fatalf("Case H mismatch: %+v", snap.Summary)
		}
	})
}

func TestSnapshotImportBenchmarkManualSplitAndCorrection(t *testing.T) {
	// Synthetic snapshot import (no personal balances)
	importJSON := []byte(`{
		"schema": "samuel.portfolio.opening.v1",
		"batch_id": "synthetic-test-batch",
		"currency": "CNY",
		"net_invested_known": false,
		"snapshot_time_known": false,
		"cash": [
			{"account": "账户B", "currency": "CNY", "amount": "10000.00", "name": "账户B现金"}
		],
		"positions": [
			{"account": "账户A", "name": "手工美股汇总", "market": "MANUAL", "currency": "CNY", "snapshot_market_value": "5000.00", "snapshot_unrealized_pnl": "-1000.00"},
			{"account": "账户B", "name": "平安银行", "market": "SZSE", "code": "000001", "currency": "CNY", "snapshot_market_value": "12000.00", "snapshot_unrealized_pnl": "2000.00"},
			{"account": "账户B", "name": "日经ETF", "market": "SSE", "code": "513880", "currency": "CNY", "snapshot_market_value": "8000.00", "snapshot_unrealized_pnl": "-500.00"}
		],
		"expected_totals": {
			"positions_market_value": "25000.00",
			"cash_total": "10000.00",
			"total_assets": "35000.00",
			"unrealized_pnl": "500.00",
			"inferred_positions_cost": "24500.00",
			"reconcile_cost_with_cash": "34500.00"
		}
	}`)

	dir := t.TempDir()
	path := filepath.Join(dir, "portfolio.json")
	svc := NewService(path)

	// Import twice -> idempotent!
	p1, err := svc.ImportOpeningApply(importJSON, false)
	if err != nil || !p1.Valid || p1.TotalAssets != 35000 {
		t.Fatalf("first import failed: %+v %v", p1, err)
	}
	p2, err := svc.ImportOpeningApply(importJSON, true)
	if err != nil || !p2.SameBatchAlready {
		t.Fatalf("second import failed: %+v %v", p2, err)
	}
	restarted := NewService(path)
	snap := restarted.Snapshot(nil, FXInput{}, "")
	if len(snap.Positions) != 3 || len(snap.CashRows) != 1 || !almostEqual(*snap.Summary.TotalAssetsCNY, 35000, 0.001) {
		t.Fatalf("after restart mismatch: %+v", snap)
	}
	if snap.Summary.NetInvestedKnown || snap.Summary.NetInvestedText != "待补录" || !snap.Summary.HasSnapshotOrManual {
		t.Fatalf("snapshot flags mismatch: %+v", snap.Summary)
	}

	// Leading zero preserved on 000001.SZ
	if snap.Positions[1].Code != "000001" || snap.Positions[1].Symbol != "000001.SZ" {
		t.Fatalf("000001 code mismatch: %+v", snap.Positions[1])
	}

	// Benchmark mode on 513880.SS (shares still unknown)
	etfID := snap.Positions[2].ID
	if err := restarted.SupplementOpeningPosition(SupplementRequest{
		PositionID:               etfID,
		SetBenchmark:             true,
		BenchmarkMarketValue:     "8000",
		BenchmarkPrice:           "1.600",
		BenchmarkTime:            "2026-11-10T15:00:00+08:00",
		BenchmarkSharesUnchanged: true,
	}); err != nil {
		t.Fatal(err)
	}
	quotes := map[string]QuoteInput{
		"513880.SS": {Symbol: "513880.SS", Price: 1.760, ChangePercent: 10.0, Currency: "CNY", TradeTime: time.Now().Unix(), ReceivedAt: time.Now().Unix(), SessionState: market.StateRegular, Decimals: 3, Status: QuoteFresh},
	}
	snapBench := restarted.Snapshot(quotes, FXInput{}, "")
	if snapBench.Positions[2].ValuationMode != ModeBenchmark || !almostEqual(*snapBench.Positions[2].MarketValueCNY, 8800, 0.001) {
		t.Fatalf("benchmark valuation mismatch: %+v", snapBench.Positions[2])
	}

	// Supplement actual shares for 513880.SS -> switches to shares * price, keeps inferred cost & cash unchanged!
	if err := restarted.SupplementOpeningPosition(SupplementRequest{
		PositionID: etfID,
		Shares:     "5000",
	}); err != nil {
		t.Fatal(err)
	}
	snapLive := restarted.Snapshot(quotes, FXInput{}, "")
	if snapLive.Positions[2].ValuationMode != ModeLive || !almostEqual(*snapLive.Positions[2].MarketValueCNY, 8800, 0.001) ||
		!almostEqual(*snapLive.Positions[2].CostCNY, 8500, 0.001) || !almostEqual(*snapLive.Summary.CashTotalCNY, 10000, 0.001) {
		t.Fatalf("supplement shares mismatch: %+v", snapLive.Positions[2])
	}

	// Manual valuation +100 simulation
	manualID := snap.Positions[0].ID
	if _, err := restarted.ApplyTransaction(Transaction{
		ID: "sim-manual-1", Type: TxManualValuation, Account: "账户A", SymbolKey: "MANUAL:手工美股汇总", Name: "手工美股汇总",
		Currency: "CNY", Amount: "5100.00", OccurredAt: "2026-11-11T10:00:00+08:00",
	}); err != nil {
		t.Fatal(err)
	}
	snapManual := restarted.Snapshot(quotes, FXInput{}, "")
	if !almostEqual(*snapManual.Positions[0].UnrealizedCNY, -900, 0.001) || !almostEqual(*snapManual.Summary.CashTotalCNY, 10000, 0.001) {
		t.Fatalf("manual valuation mismatch: %+v", snapManual.Positions[0])
	}

	// Split manual summary holding into two detail holdings -> replaces summary (never double-counted!)
	if err := restarted.SplitManualPosition(SplitManualRequest{
		PositionID: manualID,
		Items: []SplitDetailItem{
			{Name: "基金甲", Market: MarketManual, ManualMV: "3000.00", CostOrig: "3500.00"},
			{Name: "基金乙", Market: MarketManual, ManualMV: "2100.00", CostOrig: "2500.00"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	snapSplit := restarted.Snapshot(quotes, FXInput{}, "")
	if len(snapSplit.Positions) != 4 {
		t.Fatalf("expected 4 positions after replacing 1 with 2, got %d", len(snapSplit.Positions))
	}

	// Verify transaction correction ("纠错") rejects invalid edit & accepts valid edit
	dep, _ := restarted.ApplyTransaction(Transaction{ID: "corr-dep", Type: TxDeposit, Account: "账户B", Currency: "CNY", Amount: "5000", OccurredAt: "2026-11-10T10:00:00+08:00"})
	if _, err := restarted.ApplyTransaction(Transaction{ID: "corr-buy", Type: TxBuy, Account: "账户B", Market: MarketSZSE, Code: "159632", Currency: "CNY", Quantity: "1000", Price: "12.00", Fee: "0", OccurredAt: "2026-11-10T10:05:00+08:00"}); err != nil {
		t.Fatal(err)
	}
	// Editing deposit smaller to 1000 leaves cash 10000+1000=11000 < 12000 buy -> must fail and leave ledger untouched!
	if _, err := restarted.ApplyEditTransaction(Transaction{
		ID: dep.ID, Type: TxDeposit, Account: "账户B", Currency: "CNY", Amount: "1000", OccurredAt: "2026-11-10T10:00:00+08:00",
	}); err == nil {
		t.Fatal("accepted edit causing downstream negative cash")
	}
	// Editing deposit to 3000 (10000+3000=13000 >= 12000) -> succeeds!
	if _, err := restarted.ApplyEditTransaction(Transaction{
		ID: dep.ID, Type: TxDeposit, Account: "账户B", Currency: "CNY", Amount: "3000", OccurredAt: "2026-11-10T10:00:00+08:00",
	}); err != nil {
		t.Fatalf("valid edit rejected: %v", err)
	}
	if sAfterEdit := restarted.Snapshot(quotes, FXInput{}, ""); !almostEqual(*sAfterEdit.Summary.CashTotalCNY, 1000, 0.001) {
		t.Fatalf("post-correction cash = %v, want 1000", *sAfterEdit.Summary.CashTotalCNY)
	}

	// Verify ClosedLossCNY & TotalLossCNY when opening net invested exceeds total assets + current loss
	lossSvc := NewService(filepath.Join(t.TempDir(), "loss.json"))
	if err := lossSvc.AddOpeningDirect(AddOpeningRequest{
		Account: "测试", SetNetInvested: true, NetInvestedKnown: true, NetInvestedCNY: "50000.00",
		CashCurrency: "CNY", CashAmount: "10000.00",
		AddPosition: true, Market: MarketManual, Name: "基金", SnapshotMarketValue: "25000.00", SnapshotUnrealizedPnL: "-5000.00",
	}); err != nil {
		t.Fatal(err)
	}
	lossSnap := lossSvc.Snapshot(nil, FXInput{}, "")
	// NetInvested = 50000, TotalAssets = 35000 -> TotalLoss = 15000; OpenLoss = 5000 -> ClosedLoss = 10000
	if !almostEqual(*lossSnap.Summary.TotalLossCNY, 15000, 0.001) || !almostEqual(*lossSnap.Summary.ClosedLossCNY, 10000, 0.001) {
		t.Fatalf("loss metrics mismatch: totalLoss=%v closedLoss=%v", lossSnap.Summary.TotalLossCNY, lossSnap.Summary.ClosedLossCNY)
	}

	// Verify DeletePosition on opening holding and trade-backed holding
	if err := lossSvc.DeletePosition(DeletePositionRequest{PositionID: lossSnap.Positions[0].ID}); err != nil {
		t.Fatalf("delete opening position failed: %v", err)
	}
	afterDel := lossSvc.Snapshot(nil, FXInput{}, "")
	if len(afterDel.Positions) != 0 || !almostEqual(*afterDel.Summary.CashTotalCNY, 10000, 0.001) {
		t.Fatalf("after opening delete: %+v", afterDel)
	}

	// Trade-backed holding requires DeleteTrades=true and restores cash cleanly
	tradeSvc, _ := buildCaseAService(t, t.TempDir())
	tradeSnap := tradeSvc.Snapshot(nil, FXInput{}, "")
	posID := tradeSnap.Positions[0].ID
	if err := tradeSvc.DeletePosition(DeletePositionRequest{PositionID: posID}); err == nil {
		t.Fatal("expected error deleting trade-backed holding without DeleteTrades")
	}
	if err := tradeSvc.DeletePosition(DeletePositionRequest{PositionID: posID, DeleteTrades: true}); err != nil {
		t.Fatalf("delete trade-backed holding failed: %v", err)
	}
	afterTradeDel := tradeSvc.Snapshot(nil, FXInput{}, "")
	if len(afterTradeDel.Positions) != 1 || !almostEqual(*afterTradeDel.Summary.CashTotalCNY, 59980+20010, 0.001) {
		t.Fatalf("after trade-backed delete: pos=%d cash=%v", len(afterTradeDel.Positions), afterTradeDel.Summary.CashTotalCNY)
	}
}

func TestUncodedHoldingProxyBenchmarkTracksQQQ(t *testing.T) {
	importJSON := []byte(`{
		"schema": "samuel.portfolio.opening.v1",
		"batch_id": "synthetic-proxy-benchmark",
		"currency": "CNY",
		"net_invested_known": true,
		"net_invested_cny": "15000.00",
		"snapshot_time_known": false,
		"cash": [
			{"account": "支付宝", "currency": "CNY", "amount": "2000.00"}
		],
		"positions": [
			{"account": "支付宝", "name": "测试支付宝美股", "market": "MANUAL", "currency": "CNY", "snapshot_market_value": "10000.00", "snapshot_unrealized_pnl": "-2000.00"}
		]
	}`)
	svc := NewService(filepath.Join(t.TempDir(), "portfolio.json"))
	if _, err := svc.ImportOpeningApply(importJSON, false); err != nil {
		t.Fatal(err)
	}
	snap0 := svc.Snapshot(nil, FXInput{}, "")
	posID := snap0.Positions[0].ID

	if err := svc.SupplementOpeningPosition(SupplementRequest{
		PositionID:               posID,
		SetBenchmark:             true,
		BenchmarkSymbol:          "qqq",
		BenchmarkMarketValue:     "10000.00",
		BenchmarkPrice:           "500.00",
		BenchmarkTime:            "2026-11-10T16:00:00-05:00",
		BenchmarkSharesUnchanged: true,
	}); err != nil {
		t.Fatal(err)
	}

	syms := svc.ActiveSymbols()
	if len(syms) != 1 || syms[0] != "QQQ" {
		t.Fatalf("ActiveSymbols = %v, want [QQQ]", syms)
	}
	if svc.NeedsFX() {
		t.Fatalf("CNY fund tracking QQQ ratio should not require USD/CNY FX")
	}

	quotes := map[string]QuoteInput{
		"QQQ": {
			Symbol: "QQQ", Price: 510.00, ChangeBase: 500, ChangePercent: 2.0, Currency: "USD",
			TradeTime: time.Now().Unix(), ReceivedAt: time.Now().Unix(),
			SessionState: market.StateOvernight, SessionLabel: "夜盘；显示Yahoo夜盘报价",
			Source: "Yahoo Finance (BOATS)", Decimals: 2, Status: QuoteFresh,
		},
	}
	snap1 := svc.Snapshot(quotes, FXInput{}, "")
	p := snap1.Positions[0]
	if p.Currency != "CNY" || p.Symbol != "" || p.BenchmarkSymbol != "QQQ" || p.ValuationMode != ModeBenchmark {
		t.Fatalf("position metadata mismatch: %+v", p)
	}
	if !almostEqual(*p.MarketValueCNY, 10200, 0.001) || !almostEqual(*p.UnrealizedCNY, -1800, 0.001) {
		t.Fatalf("proxy benchmark math mismatch: mv=%v pnl=%v", p.MarketValueCNY, p.UnrealizedCNY)
	}
	if p.AvgCostOrig != nil || p.DailyUnrealizedCNY == nil || *p.DailyUnrealizedCNY != 200 {
		t.Fatalf("proxy benchmark should have an estimated daily P&L of 200 CNY and no unit cost: %+v", p)
	}
	if p.QuoteSessionState != string(market.StateOvernight) || !strings.Contains(p.ValuationLabel, "QQQ") {
		t.Fatalf("session/label mismatch: state=%s label=%s", p.QuoteSessionState, p.ValuationLabel)
	}
	// Total assets = 2000 + 10200 = 12200; TotalLoss = 15000 - 12200 = 2800; ClosedLoss = 2800 + (-1800) = 1000 (invariant!)
	if !almostEqual(*snap1.Summary.TotalAssetsCNY, 12200, 0.001) || !almostEqual(*snap1.Summary.TotalLossCNY, 2800, 0.001) || !almostEqual(*snap1.Summary.ClosedLossCNY, 1000, 0.001) {
		t.Fatalf("summary totals mismatch: %+v", snap1.Summary)
	}

	// Clearing resets BenchmarkSymbol and falls back cleanly to ModeSnapshot (10000.00)
	if err := svc.SupplementOpeningPosition(SupplementRequest{PositionID: posID, ClearBenchmark: true}); err != nil {
		t.Fatal(err)
	}
	snap2 := svc.Snapshot(quotes, FXInput{}, "")
	if snap2.Positions[0].ValuationMode != ModeSnapshot || snap2.Positions[0].BenchmarkSymbol != "" || !almostEqual(*snap2.Positions[0].MarketValueCNY, 10000, 0.001) {
		t.Fatalf("clear benchmark mismatch: %+v", snap2.Positions[0])
	}
	if snap2.Positions[0].DailyUnrealizedCNY != nil || snap2.Summary.DailyUnrealizedCNY != nil {
		t.Fatal("snapshot valuation should leave daily P&L unavailable")
	}
	if len(svc.ActiveSymbols()) != 0 {
		t.Fatalf("ActiveSymbols after clear = %v, want empty", svc.ActiveSymbols())
	}
}

func TestDailyUnrealizedDistinguishesFlatQuoteFromMissingInputs(t *testing.T) {
	ledger := EmptyLedger()
	ledger.Opening.Positions = []OpeningPosition{{
		Account: "Broker", Name: "AAPL", Symbol: "AAPL", Currency: "USD", Shares: "10",
	}}
	now := time.Date(2026, 11, 10, 16, 0, 0, 0, time.UTC)
	q := QuoteInput{Price: 110, ChangeBase: 110, Status: QuoteFresh}
	quotes := map[string]QuoteInput{"AAPL": q}
	fx := FXInput{Available: true, Rate: 7.2}

	flat := EvaluateLedger(ledger, now, quotes, fx, "", 0)
	pos := flat.Positions[0]
	if pos.AvgCostOrig != nil || pos.DailyUnrealizedCNY == nil || *pos.DailyUnrealizedCNY != 0 {
		t.Fatalf("expected a flat daily P&L and unavailable unit cost: %+v", pos)
	}
	if got := flat.Summary.DailyUnrealizedCNY; got == nil || *got != 0 {
		t.Fatalf("daily P&L total = %v, want 0", got)
	}
	noFX := EvaluateLedger(ledger, now, quotes, FXInput{}, "", 0)
	if noFX.Positions[0].DailyUnrealizedCNY != nil || noFX.Summary.DailyUnrealizedCNY != nil {
		t.Fatal("a USD position requires FX to compute daily P&L in CNY")
	}
	q.ChangeBase = 0
	quotes["AAPL"] = q
	noBase := EvaluateLedger(ledger, now, quotes, fx, "", 0)
	if noBase.Positions[0].DailyUnrealizedCNY != nil || noBase.Summary.DailyUnrealizedCNY != nil {
		t.Fatal("a missing quote basis should leave daily P&L unavailable")
	}
}

func TestManualValuationThenBenchmarkModeTransitions(t *testing.T) {
	importJSON := []byte(`{
		"schema": "samuel.portfolio.opening.v1",
		"batch_id": "manual-then-bench",
		"currency": "CNY",
		"net_invested_known": true,
		"net_invested_cny": "15000.00",
		"snapshot_time_known": false,
		"cash": [],
		"positions": [
			{"account": "支付宝", "name": "测试支付宝美股", "market": "MANUAL", "currency": "CNY", "snapshot_market_value": "10000.00", "snapshot_unrealized_pnl": "-2000.00"}
		]
	}`)
	path := filepath.Join(t.TempDir(), "portfolio.json")
	svc := NewService(path)
	if _, err := svc.ImportOpeningApply(importJSON, false); err != nil {
		t.Fatal(err)
	}
	posID := svc.Snapshot(nil, FXInput{}, "").Positions[0].ID

	// 1. Update manual valuation FIRST (creating a TxManualValuation with newer timestamp than Friday close)
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "mv-before-bench", Type: TxManualValuation, Account: "支付宝", SymbolKey: "MANUAL:测试支付宝美股", Name: "测试支付宝美股",
		Currency: "CNY", Amount: "10000.00", OccurredAt: "2026-11-29 23:55:00 +08:00",
	}); err != nil {
		t.Fatal(err)
	}

	// 2. Enable benchmark tracking AFTER manual valuation, anchored at an earlier Friday close BenchmarkTime
	if err := svc.SupplementOpeningPosition(SupplementRequest{
		PositionID:               posID,
		SetBenchmark:             true,
		BenchmarkSymbol:          "QQQ",
		BenchmarkMarketValue:     "10000.00",
		BenchmarkPrice:           "500.00",
		BenchmarkTime:            "2026-11-28 02:00:00 +08:00",
		BenchmarkSharesUnchanged: true,
	}); err != nil {
		t.Fatal(err)
	}

	quotes := map[string]QuoteInput{
		"QQQ": {
			Symbol: "QQQ", Price: 525.00, ChangePercent: 5.0, Currency: "USD",
			TradeTime: time.Now().Unix(), ReceivedAt: time.Now().Unix(),
			SessionState: market.StateOvernight, SessionLabel: "夜盘",
			Source: "Yahoo Finance", Decimals: 2, Status: QuoteFresh,
		},
	}
	snapBench := svc.Snapshot(quotes, FXInput{}, "")
	if snapBench.Positions[0].ValuationMode != ModeBenchmark || !almostEqual(*snapBench.Positions[0].MarketValueCNY, 10500, 0.001) {
		t.Fatalf("expected ModeBenchmark 10500 after prior manual valuation, got mode=%s mv=%v", snapBench.Positions[0].ValuationMode, snapBench.Positions[0].MarketValueCNY)
	}
	if len(svc.ActiveSymbols()) != 1 || svc.ActiveSymbols()[0] != "QQQ" {
		t.Fatalf("ActiveSymbols = %v, want [QQQ]", svc.ActiveSymbols())
	}

	// 2b. Verify legacy file without benchmark_seq still recovers ModeBenchmark via audit seq
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var l Ledger
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatal(err)
	}
	l.Opening.Positions[0].BenchmarkSeq = 0
	if err := SaveLedgerTo(path, l); err != nil {
		t.Fatal(err)
	}
	legacySvc := NewService(path)
	legacySnap := legacySvc.Snapshot(quotes, FXInput{}, "")
	if legacySnap.Positions[0].ValuationMode != ModeBenchmark || !almostEqual(*legacySnap.Positions[0].MarketValueCNY, 10500, 0.001) {
		t.Fatalf("legacy audit recovery failed: mode=%s mv=%v", legacySnap.Positions[0].ValuationMode, legacySnap.Positions[0].MarketValueCNY)
	}

	// 3. A NEW manual valuation submitted AFTER benchmark switches cleanly back to ModeManual
	if _, err := svc.ApplyTransaction(Transaction{
		ID: "mv-after-bench", Type: TxManualValuation, Account: "支付宝", SymbolKey: "MANUAL:测试支付宝美股", Name: "测试支付宝美股",
		Currency: "CNY", Amount: "10800.00", OccurredAt: "2026-11-30 00:05:00 +08:00",
	}); err != nil {
		t.Fatal(err)
	}
	snapManual := svc.Snapshot(quotes, FXInput{}, "")
	if snapManual.Positions[0].ValuationMode != ModeManual || !almostEqual(*snapManual.Positions[0].MarketValueCNY, 10800, 0.001) {
		t.Fatalf("expected ModeManual 10800 after newer manual tx, got mode=%s mv=%v", snapManual.Positions[0].ValuationMode, snapManual.Positions[0].MarketValueCNY)
	}
	if len(svc.ActiveSymbols()) != 0 {
		t.Fatalf("expected ActiveSymbols empty while switched back to manual, got %v", svc.ActiveSymbols())
	}

	// 4. Undoing that manual valuation cleanly restores ModeBenchmark!
	if err := svc.DeleteTransaction("mv-after-bench"); err != nil {
		t.Fatal(err)
	}
	snapRestored := svc.Snapshot(quotes, FXInput{}, "")
	if snapRestored.Positions[0].ValuationMode != ModeBenchmark || !almostEqual(*snapRestored.Positions[0].MarketValueCNY, 10500, 0.001) {
		t.Fatalf("expected ModeBenchmark restored after undo, got mode=%s mv=%v", snapRestored.Positions[0].ValuationMode, snapRestored.Positions[0].MarketValueCNY)
	}
}

// --- Independent OOXML Reader for Tests ---

type parsedCell struct {
	ref      string
	cellType string
	val      string
}

type parsedSheet struct {
	name string
	rows [][]parsedCell
}

type parsedWorkbook struct {
	sheets []parsedSheet
}

func readXLSXForTest(t *testing.T, path string) parsedWorkbook {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(rc)
		_ = rc.Close()
		files[f.Name] = b.Bytes()
	}

	var sst struct {
		SI []struct {
			T string `xml:"t"`
		} `xml:"si"`
	}
	if err := xml.Unmarshal(files["xl/sharedStrings.xml"], &sst); err != nil {
		t.Fatal(err)
	}
	var wbXML struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(files["xl/workbook.xml"], &wbXML); err != nil {
		t.Fatal(err)
	}

	var out parsedWorkbook
	for i, sh := range wbXML.Sheets {
		var ws struct {
			Rows []struct {
				Cells []struct {
					R string `xml:"r,attr"`
					T string `xml:"t,attr"`
					V string `xml:"v"`
				} `xml:"c"`
			} `xml:"sheetData>row"`
		}
		key := "xl/worksheets/sheet" + string(rune('1'+i)) + ".xml"
		if err := xml.Unmarshal(files[key], &ws); err != nil {
			t.Fatal(err)
		}
		ps := parsedSheet{name: sh.Name}
		for _, r := range ws.Rows {
			var row []parsedCell
			for _, c := range r.Cells {
				val := c.V
				if c.T == "s" {
					idx := 0
					for _, ch := range c.V {
						idx = idx*10 + int(ch-'0')
					}
					val = sst.SI[idx].T
				}
				row = append(row, parsedCell{ref: c.R, cellType: c.T, val: val})
			}
			ps.rows = append(ps.rows, row)
		}
		out.sheets = append(out.sheets, ps)
	}
	return out
}

func assertCellNum(t *testing.T, sh parsedSheet, label string, want float64) {
	t.Helper()
	for _, row := range sh.rows {
		if len(row) >= 2 && row[0].val == label {
			if row[1].cellType != "n" {
				t.Fatalf("%s cell type = %q, want 'n'", label, row[1].cellType)
			}
			r, err := ParseDecimal(row[1].val)
			if err != nil || !almostEqual(RatFloat(r), want, 0.01) {
				t.Fatalf("%s value = %q, want %.2f", label, row[1].val, want)
			}
			return
		}
	}
	t.Fatalf("row %q not found in %s", label, sh.name)
}

func findRowByCellText(sh parsedSheet, text string) []parsedCell {
	for _, row := range sh.rows {
		for _, c := range row {
			if strings.TrimSpace(c.val) == text {
				return row
			}
		}
	}
	return nil
}
