//go:build ignore

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
	"github.com/hrthas-king/Samuel/internal/portfolio"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/export_sample_xlsx.go <output.xlsx>")
		os.Exit(1)
	}
	outPath := os.Args[1]
	tmpDir, err := os.MkdirTemp("", "samuel-sample-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	now := time.Date(2026, 11, 29, 15, 0, 0, 0, time.FixedZone("CST", 8*3600))
	svc := portfolio.NewService(filepath.Join(tmpDir, "portfolio.json"))
	svc.SetClockForTest(func() time.Time { return now })

	must := func(_ portfolio.TransactionView, err error) {
		if err != nil {
			panic(err)
		}
	}
	must(svc.ApplyTransaction(portfolio.Transaction{
		ID: "sample-dep-1", Type: portfolio.TxDeposit, Account: "模拟券商", Currency: "CNY", Amount: "100000",
		OccurredAt: now.Add(-30 * time.Minute).Format(time.RFC3339), Note: "情形 A：初始净入金 100,000 元",
	}))
	must(svc.ApplyTransaction(portfolio.Transaction{
		ID: "sample-buy-159632", Type: portfolio.TxBuy, Account: "模拟券商", Market: portfolio.MarketSZSE, Code: "159632", Name: "纳指ETF",
		Currency: "CNY", Quantity: "10000", Price: "2.000", Fee: "10",
		OccurredAt: now.Add(-20 * time.Minute).Format(time.RFC3339), Note: "买入 159632 共 10,000 份 × 2.000，费 10 元",
	}))
	must(svc.ApplyTransaction(portfolio.Transaction{
		ID: "sample-buy-159655", Type: portfolio.TxBuy, Account: "模拟券商", Market: portfolio.MarketSZSE, Code: "159655", Name: "标普500ETF",
		Currency: "CNY", Quantity: "5000", Price: "4.000", Fee: "10",
		OccurredAt: now.Add(-10 * time.Minute).Format(time.RFC3339), Note: "买入 159655 共 5,000 份 × 4.000，费 10 元",
	}))

	quotes := map[string]portfolio.QuoteInput{
		"159632.SZ": {
			Symbol: "159632.SZ", Name: "纳指ETF", Price: 2.200, ChangePercent: 10.00, Currency: "CNY",
			TradeTime: now.Unix(), ReceivedAt: now.Unix(), SessionState: market.StateRegular, SessionLabel: "盘中 (Regular)",
			Source: "Tencent Finance (模拟行情)", Decimals: 3, Status: portfolio.QuoteFresh,
		},
		"159655.SZ": {
			Symbol: "159655.SZ", Name: "标普500ETF", Price: 3.800, ChangePercent: (3.800 - 3.600) / 3.600 * 100.0, Currency: "CNY",
			TradeTime: now.Unix(), ReceivedAt: now.Unix(), SessionState: market.StateRegular, SessionLabel: "盘中 (Regular)",
			Source: "Tencent Finance (模拟行情)", Decimals: 3, Status: portfolio.QuoteFresh,
		},
	}

	snap := svc.Snapshot(quotes, portfolio.FXInput{}, "")
	if err := portfolio.ExportXLSX(portfolio.ExportBundle{Snapshot: snap}, outPath); err != nil {
		panic(err)
	}
	fmt.Printf("Exported sample Case A workbook to %s (total=%.2f, cash=%.2f, pnl=%.2f)\n",
		outPath, *snap.Summary.TotalAssetsCNY, *snap.Summary.CashTotalCNY, *snap.Summary.UnrealizedPnLCNY)
}
