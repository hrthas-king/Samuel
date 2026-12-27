package bookkeeping

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustChange(t *testing.T, s Store, action string, m Mutation, now time.Time) Book {
	t.Helper()
	b, err := s.Change(action, "Asia/Shanghai", m, now)
	if err != nil {
		t.Fatalf("Change(%s) failed: %v", action, err)
	}
	return b
}

func TestReconciliationThresholdsAndCrossMonthEdits(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "bookkeeping.json")}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 2, 15, 12, 0, 0, 0, loc)

	// Initial baseline: opening 1,000.00 on 2026-01-01, Jan & Feb budgets 100.00 each.
	b := mustChange(t, store, "opening", Mutation{Expected: int64Ptr(0), Date: "2026-01-01", Amount: int64Ptr(100000)}, now)
	b = mustChange(t, store, "budget", Mutation{Expected: int64Ptr(b.Revision), Month: "2026-01", Amount: int64Ptr(10000)}, now)
	b = mustChange(t, store, "copy_budget", Mutation{Expected: int64Ptr(b.Revision), Month: "2026-02"}, now)
	b = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "inc1", Date: "2026-01-31", Type: Income, Amount: int64Ptr(20000), Category: "salary", Note: "Bonus"}, now)
	b = mustChange(t, store, "add", Mutation{Expected: int64Ptr(b.Revision), ID: "exp1", Date: "2026-01-31", Type: Expense, Amount: int64Ptr(8000), Category: "food", Note: "Dinner"}, now)

	snapJan, err := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-01", Year: 2026}, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapJan.Cash == nil || *snapJan.Cash != 112000 {
		t.Fatalf("Jan scenario cash = %v, want 112000", snapJan.Cash)
	}
	if snapJan.Months[0].Cash == nil || *snapJan.Months[0].Cash != 112000 {
		t.Fatalf("Jan closing cash = %v, want 112000", snapJan.Months[0].Cash)
	}
	if snapJan.Budget.State != "warning" || snapJan.Budget.Ratio == nil || *snapJan.Budget.Ratio != 0.8 {
		t.Fatalf("Jan budget = %+v, want warning 0.8", snapJan.Budget)
	}

	// Move expense to 2026-02-01 -> Jan recovers to 1,200.00 (0%), Feb drops to 1,120.00 (80% warning).
	b = mustChange(t, store, "edit", Mutation{Expected: int64Ptr(b.Revision), ID: "exp1", Date: "2026-02-01", Type: Expense, Amount: int64Ptr(8000), Category: "food", Note: "Dinner"}, now)
	snapJanAfter, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-01", Year: 2026}, now)
	snapFebAfter, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-02", Year: 2026}, now)
	if *snapJanAfter.Months[0].Cash != 120000 || snapJanAfter.Budget.State != "normal" || snapJanAfter.Budget.Used != 0 {
		t.Fatalf("after move Jan = cash %d budget %+v", *snapJanAfter.Months[0].Cash, snapJanAfter.Budget)
	}
	if *snapFebAfter.Cash != 112000 || snapFebAfter.Budget.State != "warning" || *snapFebAfter.Budget.Ratio != 0.8 {
		t.Fatalf("after move Feb = cash %d budget %+v", *snapFebAfter.Cash, snapFebAfter.Budget)
	}

	// Edit expense to 100.00 -> triggers 100% full.
	b = mustChange(t, store, "edit", Mutation{Expected: int64Ptr(b.Revision), ID: "exp1", Date: "2026-02-01", Type: Expense, Amount: int64Ptr(10000), Category: "food", Note: "Dinner"}, now)
	snapFull, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-02", Year: 2026}, now)
	if snapFull.Budget.State != "full" || *snapFull.Cash != 110000 || *snapFull.Budget.Remaining != 0 {
		t.Fatalf("100%% scenario = %+v cash %d", snapFull.Budget, *snapFull.Cash)
	}

	// Edit expense to 120.00 -> 120% over budget, negative remaining.
	b = mustChange(t, store, "edit", Mutation{Expected: int64Ptr(b.Revision), ID: "exp1", Date: "2026-02-01", Type: Expense, Amount: int64Ptr(12000), Category: "food", Note: "Dinner"}, now)
	snapOver, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-02", Year: 2026}, now)
	if snapOver.Budget.State != "over" || *snapOver.Budget.Ratio != 1.2 || *snapOver.Budget.Remaining != -2000 {
		t.Fatalf("over scenario = %+v", snapOver.Budget)
	}

	// Delete expense -> cash recovers to 1,200.00, Feb budget back to 0%.
	b = mustChange(t, store, "delete", Mutation{Expected: int64Ptr(b.Revision), ID: "exp1"}, now)
	snapDel, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-02", Year: 2026}, now)
	if *snapDel.Cash != 120000 || snapDel.Budget.Used != 0 || snapDel.Budget.State != "normal" {
		t.Fatalf("after delete = cash %d budget %+v", *snapDel.Cash, snapDel.Budget)
	}
}

func TestPennyThresholdsZeroBudgetOverflowDuplicatesAndCategories(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 3, 15, 10, 0, 0, 0, loc)
	b, _ := New("Asia/Shanghai")
	b.Budgets["2026-03"] = 10000
	if got := b.Budget("2026-03", 7999); got.State != "normal" {
		t.Fatalf("7999/10000 state = %s, want normal", got.State)
	}
	if got := b.Budget("2026-03", 8000); got.State != "warning" {
		t.Fatalf("8000/10000 state = %s, want warning", got.State)
	}
	if got := b.Budget("2026-03", 9999); got.State != "warning" {
		t.Fatalf("9999/10000 state = %s, want warning", got.State)
	}
	if got := b.Budget("2026-03", 10000); got.State != "full" {
		t.Fatalf("10000/10000 state = %s, want full", got.State)
	}
	if got := b.Budget("2026-03", 10001); got.State != "over" || *got.Remaining != -1 {
		t.Fatalf("10001/10000 = %+v", got)
	}

	b.Budgets["2026-03"] = 0
	if got := b.Budget("2026-03", 0); got.State != "zero" || got.Ratio != nil {
		t.Fatalf("0/0 = %+v", got)
	}
	if got := b.Budget("2026-03", 1); got.State != "over" || got.Ratio != nil || *got.Remaining != -1 {
		t.Fatalf("1/0 = %+v", got)
	}
	delete(b.Budgets, "2026-03")
	if got := b.Budget("2026-03", 500); got.State != "unset" || got.Limit != nil || got.Used != 500 {
		t.Fatalf("unset = %+v", got)
	}

	// Store-level idempotency, stale revision, copy_budget failure, overflow, categories, and opening backfill.
	store := Store{Path: filepath.Join(t.TempDir(), "bookkeeping.json")}
	if _, err := store.Change("copy_budget", "Asia/Shanghai", Mutation{Expected: int64Ptr(0), Month: "2026-03"}, now); err == nil {
		t.Fatalf("copy_budget without previous month must fail")
	}

	addCoffee := Mutation{Expected: int64Ptr(0), ID: "c1", Date: "2026-03-10", Type: Expense, Amount: int64Ptr(3500), Category: "food", Note: "Coffee"}
	book := mustChange(t, store, "add", addCoffee, now)

	// Exact duplicate retry is idempotent even with old expectedRevision.
	dupBook := mustChange(t, store, "add", addCoffee, now)
	if dupBook.Revision != book.Revision || len(dupBook.Entries) != 1 {
		t.Fatalf("duplicate add changed state: %+v", dupBook)
	}

	// Stale revision on non-duplicate mutation is rejected.
	if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(0), ID: "c2", Date: "2026-03-11", Type: Expense, Amount: int64Ptr(100), Category: "food"}, now); err == nil {
		t.Fatalf("stale expectedRevision must fail")
	}

	// Overflow beyond MaxFen is rejected.
	if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "big", Date: "2026-03-11", Type: Income, Amount: int64Ptr(MaxFen + 1), Category: "salary"}, now); err == nil {
		t.Fatalf("amount > MaxFen must fail")
	}

	// Custom category add -> use -> rename -> archive.
	book = mustChange(t, store, "add_category", Mutation{Expected: int64Ptr(book.Revision), ID: "pet", Type: Expense, Name: "宠物"}, now)
	book = mustChange(t, store, "add", Mutation{Expected: int64Ptr(book.Revision), ID: "e-pet", Date: "2026-03-11", Type: Expense, Amount: int64Ptr(12000), Category: "pet", Note: "Cat food"}, now)
	book = mustChange(t, store, "rename_category", Mutation{Expected: int64Ptr(book.Revision), ID: "pet", Name: "猫狗宠物"}, now)
	book = mustChange(t, store, "archive_category", Mutation{Expected: int64Ptr(book.Revision), ID: "pet"}, now)
	if _, err := store.Change("rename_category", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "food", Name: "吃喝"}, now); err == nil {
		t.Fatalf("built-in category rename must fail")
	}
	if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "e-pet2", Date: "2026-03-12", Type: Expense, Amount: int64Ptr(500), Category: "pet"}, now); err == nil {
		t.Fatalf("new entry in archived category must fail")
	}
	// Archived category remains queryable by filter and search on renamed name; Monthly budget remains full month.
	snapFiltered, err := book.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-03", Year: 2026, Type: Expense, Category: "pet", Search: "猫狗"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapFiltered.Count != 1 || snapFiltered.DayTotals["2026-03-11"].Expense != 12000 || snapFiltered.Monthly.Expense != 15500 {
		t.Fatalf("filtered snapshot mismatch: %+v", snapFiltered)
	}

	// Confirmed opening prevents earlier backdated entry unless opening shifts back atomically.
	book = mustChange(t, store, "opening", Mutation{Expected: int64Ptr(book.Revision), Date: "2026-03-10", Amount: int64Ptr(50000)}, now)
	if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "early", Date: "2026-03-01", Type: Income, Amount: int64Ptr(10000), Category: "salary"}, now); err == nil || !strings.Contains(err.Error(), "期初") {
		t.Fatalf("early entry without opening shift should fail gracefully, got: %v", err)
	}
	book = mustChange(t, store, "add", Mutation{
		Expected:      int64Ptr(book.Revision),
		ID:            "early",
		Date:          "2026-03-01",
		Type:          Income,
		Amount:        int64Ptr(10000),
		Category:      "salary",
		OpeningDate:   "2026-03-01",
		OpeningAmount: int64Ptr(40000),
	}, now)
	if book.Opening.Date != "2026-03-01" || *book.Opening.Amount != 40000 {
		t.Fatalf("atomic opening shift failed: %+v", book.Opening)
	}
}

func TestTwoLevelCategoriesHierarchyFilterAndBreakdown(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 4, 20, 10, 0, 0, 0, loc)
	store := Store{Path: filepath.Join(t.TempDir(), "bookkeeping.json")}

	book, err := store.Read("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	// Built-in secondary categories exist right away.
	book = mustChange(t, store, "add", Mutation{Expected: int64Ptr(book.Revision), ID: "e-drinks", Date: "2026-04-05", Type: Expense, Amount: int64Ptr(3500), Category: "food-drinks", Note: "Latte"}, now)
	book = mustChange(t, store, "add", Mutation{Expected: int64Ptr(book.Revision), ID: "e-meals", Date: "2026-04-06", Type: Expense, Amount: int64Ptr(6500), Category: "food-meals", Note: "Lunch"}, now)
	book = mustChange(t, store, "add", Mutation{Expected: int64Ptr(book.Revision), ID: "e-sal", Date: "2026-04-10", Type: Income, Amount: int64Ptr(800000), Category: "salary-base", Note: "April payroll"}, now)
	book = mustChange(t, store, "add", Mutation{Expected: int64Ptr(book.Revision), ID: "e-bon", Date: "2026-04-12", Type: Income, Amount: int64Ptr(200000), Category: "salary-bonus", Note: "Q1 bonus"}, now)

	// Custom root + custom subcategory, and sibling subcategory with same name under another root.
	book = mustChange(t, store, "add_category", Mutation{Expected: int64Ptr(book.Revision), ID: "hobby", Type: Expense, Name: "兴趣"}, now)
	book = mustChange(t, store, "add_category", Mutation{Expected: int64Ptr(book.Revision), ID: "hobby-misc", ParentID: "hobby", Type: Expense, Name: "杂项"}, now)
	book = mustChange(t, store, "add_category", Mutation{Expected: int64Ptr(book.Revision), ID: "food-misc", ParentID: "food", Type: Expense, Name: "杂项"}, now)

	// Reject 3rd-level child and cross-type child.
	if _, err := store.Change("add_category", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "bad-3rd", ParentID: "hobby-misc", Type: Expense, Name: "Third"}, now); err == nil {
		t.Fatalf("3rd-level category must be rejected")
	}
	if _, err := store.Change("add_category", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "bad-type", ParentID: "food", Type: Income, Name: "WrongType"}, now); err == nil {
		t.Fatalf("cross-type child category must be rejected")
	}

	// Filtering by primary category matches all its subcategories; filtering by subcategory matches only that leaf.
	snapFood, err := book.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-04", Year: 2026, Category: "food"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if snapFood.Count != 2 || snapFood.DayTotals["2026-04-05"].Expense != 3500 || snapFood.DayTotals["2026-04-06"].Expense != 6500 {
		t.Fatalf("primary category filter mismatch: %+v", snapFood)
	}
	snapDrinks, _ := book.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-04", Year: 2026, Category: "food-drinks"}, now)
	if snapDrinks.Count != 1 || snapDrinks.Entries[0].ID != "e-drinks" {
		t.Fatalf("secondary category filter mismatch: %+v", snapDrinks)
	}
	// Search by primary category name ("餐饮") finds entries posted to subcategories.
	snapSearchParent, _ := book.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-04", Year: 2026, Search: "餐饮"}, now)
	if snapSearchParent.Count != 2 {
		t.Fatalf("search by parent name count = %d, want 2", snapSearchParent.Count)
	}

	// Verify 2-level breakdowns for both Monthly and Annual expense & income.
	if len(snapFood.ExpenseBreakdown) != 1 || snapFood.ExpenseBreakdown[0].CategoryID != "food" || snapFood.ExpenseBreakdown[0].AmountFen != 10000 || len(snapFood.ExpenseBreakdown[0].Subcategories) != 2 {
		t.Fatalf("monthly expense breakdown = %+v", snapFood.ExpenseBreakdown)
	}
	if snapFood.ExpenseBreakdown[0].Subcategories[0].CategoryID != "food-meals" || snapFood.ExpenseBreakdown[0].Subcategories[1].CategoryID != "food-drinks" {
		t.Fatalf("unexpected expense subcategory ordering: %+v", snapFood.ExpenseBreakdown[0].Subcategories)
	}
	if len(snapFood.IncomeBreakdown) != 1 || snapFood.IncomeBreakdown[0].CategoryID != "salary" || snapFood.IncomeBreakdown[0].AmountFen != 1000000 || len(snapFood.IncomeBreakdown[0].Subcategories) != 2 {
		t.Fatalf("monthly income breakdown = %+v", snapFood.IncomeBreakdown)
	}
	if len(snapFood.AnnualExpenseBreakdown) != 1 || len(snapFood.AnnualIncomeBreakdown) != 1 {
		t.Fatalf("annual breakdowns = exp:%+v inc:%+v", snapFood.AnnualExpenseBreakdown, snapFood.AnnualIncomeBreakdown)
	}

	// Archiving custom parent also archives its children.
	book = mustChange(t, store, "archive_category", Mutation{Expected: int64Ptr(book.Revision), ID: "hobby"}, now)
	if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(book.Revision), ID: "e-arch", Date: "2026-04-15", Type: Expense, Amount: int64Ptr(500), Category: "hobby-misc"}, now); err == nil {
		t.Fatalf("entry under archived parent child must fail")
	}
}
