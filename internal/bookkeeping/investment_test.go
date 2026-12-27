package bookkeeping

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/portfolio"
)

func TestInvestmentTransferIsCashOutWithoutConsumption(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, portfolio.BeijingLocation())
	portfolioPath := filepath.Join(dir, "portfolio.json")
	svc := portfolio.NewService(portfolioPath)
	svc.SetClockForTest(func() time.Time { return now })
	store := Store{Path: filepath.Join(dir, "bookkeeping.json"), Portfolio: svc}
	current, err := store.Read("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	change := func(action string, m Mutation) Book {
		t.Helper()
		m.Expected = &current.Revision
		m.ExpectedPortfolio = current.PortfolioRevision
		result, err := store.Change(action, "Asia/Shanghai", m, now)
		if err != nil {
			t.Fatal(err)
		}
		current = result
		return result
	}
	opening := int64(100000)
	change("opening", Mutation{Date: "2026-12-01", Amount: &opening})
	spend := int64(12345)
	change("add", Mutation{ID: "groceries", Type: Expense, Date: "2026-12-04", Category: "food", Amount: &spend})
	budget := int64(20000)
	change("budget", Mutation{Month: "2026-12", Amount: &budget})

	amount := int64(20000)
	change("add", Mutation{ID: "save-for-investing", Type: InvestmentTransfer, Date: "2026-12-04",
		PortfolioAccount: portfolio.DefaultAccountName, Amount: &amount, Note: "Monthly savings"})

	store.Portfolio = portfolio.NewService(portfolioPath)
	reopened, err := store.Read("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	view, err := reopened.Snapshot(Query{Month: "2026-12"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if view.Cash == nil || *view.Cash != 67655 || view.Monthly.Expense != 12345 || view.Monthly.Investment != 20000 ||
		view.Monthly.Net != -32345 || view.Budget.Used != 12345 || len(view.ExpenseBreakdown) != 1 {
		t.Fatalf("cash, spending, budget and investment did not reconcile: cash=%v monthly=%+v budget=%+v", view.Cash, view.Monthly, view.Budget)
	}
	if len(view.Entries) != 2 || reopened.entry("save-for-investing").PortfolioAccount != portfolio.DefaultAccountName {
		t.Fatalf("linked entry missing after restarting: %+v", view.Entries)
	}
	snapshot := store.Portfolio.Snapshot(nil, portfolio.FXInput{}, "")
	if snapshot.Summary.CashTotalCNY == nil || *snapshot.Summary.CashTotalCNY != 200 ||
		snapshot.Summary.NetInvestedCNY == nil || *snapshot.Summary.NetInvestedCNY != 200 {
		t.Fatalf("investment must be the same CNY deposit and count as net invested: %+v", snapshot.Summary)
	}
}

func TestInvestmentTransferCommitRetryAndUndo(t *testing.T) {
	const zone = "Asia/Shanghai"
	dir := t.TempDir()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, portfolio.BeijingLocation())
	svc := portfolio.NewService(filepath.Join(dir, "portfolio.json"))
	svc.SetClockForTest(func() time.Time { return now })
	store := Store{Path: filepath.Join(dir, "bookkeeping.json"), Portfolio: svc}
	read := func() Book {
		t.Helper()
		book, err := store.Read(zone)
		if err != nil {
			t.Fatal(err)
		}
		return book
	}
	first := read()
	amount := int64(30000)
	request := Mutation{ID: "investment", Type: InvestmentTransfer, Date: "2026-11-30",
		Amount: &amount, PortfolioAccount: portfolio.DefaultAccountName,
		Expected: &first.Revision, ExpectedPortfolio: first.PortfolioRevision}

	svc.SetSaveHookForTest(func(string, portfolio.Ledger) error { return errors.New("test save failure") })
	if _, err := store.Change("add", zone, request, now); err == nil {
		t.Fatal("investment must report a failed portfolio save")
	}
	svc.SetSaveHookForTest(nil)
	if len(read().Entries) != 0 || len(svc.LedgerCopy().Transactions) != 0 {
		t.Fatal("a failed save left a transfer in one of the ledgers")
	}

	// Two retries with the same ID and the original revision are one transfer.
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := store.Change("add", zone, request, now)
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	book := read()
	deposits := svc.LedgerCopy().Transactions
	if len(book.Entries) != 1 || len(deposits) != 1 || deposits[0].Amount != "300.00" {
		t.Fatalf("retry produced multiple transfers: %+v", deposits)
	}
	if _, err := os.Stat(store.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the linked entry should only be stored in the portfolio file, stat error: %v", err)
	}

	linkedID := portfolio.BookkeepingDepositID(request.ID)
	if err := svc.DeleteTransaction(linkedID); err == nil {
		t.Fatal("the portfolio must direct linked reversals to bookkeeping")
	}
	if preview := svc.PreviewEditTransaction(deposits[0]); preview.Valid {
		t.Fatal("the portfolio must not preview a one-sided edit")
	}
	if _, err := svc.ApplyEditTransaction(deposits[0]); err == nil {
		t.Fatal("the portfolio must reject an independent edit")
	}

	changed := int64(40000)
	request.Amount = &changed
	request.Date = "2026-12-04"
	if _, err := store.Change("edit", zone, request, now); err == nil {
		t.Fatal("an edit using the original portfolio revision must be rejected")
	}
	request.ExpectedPortfolio = book.PortfolioRevision
	edited, err := store.Change("edit", zone, request, now)
	if err != nil {
		t.Fatal(err)
	}
	november, err := edited.Snapshot(Query{Month: "2026-11"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if november.Monthly.Investment != 0 || november.Annual.Investment != changed || november.Annual.Net != -changed ||
		november.Months[11].Totals == nil || november.Months[11].Totals.Investment != changed {
		t.Fatalf("investment did not move between periods: %+v", november.Annual)
	}
	if got := svc.LedgerCopy().Transactions[0]; got.ID != linkedID || got.Amount != "400.00" {
		t.Fatalf("the linked deposit was not updated in place: %+v", got)
	}

	trade, err := svc.ApplyTransaction(portfolio.Transaction{
		Type: portfolio.TxBuy, Account: portfolio.DefaultAccountName, Currency: "CNY",
		Market: portfolio.MarketSZSE, Code: "159632", Price: "350", Quantity: "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	book = read()
	undo := Mutation{ID: request.ID, Expected: &book.Revision, ExpectedPortfolio: book.PortfolioRevision}
	if _, err = store.Change("delete", zone, undo, now); err == nil {
		t.Fatal("cannot undo a transfer that funds a later buy")
	}
	if len(read().Entries) != 1 || len(svc.LedgerCopy().Transactions) != 2 {
		t.Fatal("a rejected undo changed either ledger")
	}
	if err := svc.DeleteTransaction(trade.ID); err != nil {
		t.Fatal(err)
	}
	book = read()
	undo.ExpectedPortfolio = book.PortfolioRevision
	if _, err = store.Change("delete", zone, undo, now); err != nil {
		t.Fatal(err)
	}
	if len(read().Entries) != 0 || len(svc.LedgerCopy().Transactions) != 0 {
		t.Fatal("the successful undo must remove both ledger views")
	}
}
