package bookkeeping

import (
	"math"
	"testing"
	"time"
)

func TestReportsLeapYearYearEndEmptyNegativeAndUnknownOpening(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")

	// 1. Leap year Feb 29 + December cross-year + empty month + negative net balance.
	b, _ := New("Asia/Shanghai")
	openAmt := int64(50000) // 500.00
	b.Opening = Opening{Date: "2024-02-28", Amount: &openAmt}
	b.Entries = []Entry{
		{ID: "leap", Date: "2024-02-29", Type: Expense, Amount: 80000, CategoryID: "housing", CreatedAt: "2024-02-29T10:00:00Z", UpdatedAt: "2024-02-29T10:00:00Z"}, // cash -> -300.00
		{ID: "dec", Date: "2024-12-31", Type: Income, Amount: 40000, CategoryID: "salary", CreatedAt: "2024-12-31T10:00:00Z", UpdatedAt: "2024-12-31T10:00:00Z"},    // cash -> +100.00
		{ID: "jan", Date: "2025-01-01", Type: Expense, Amount: 5000, CategoryID: "food", CreatedAt: "2025-01-01T10:00:00Z", UpdatedAt: "2025-01-01T10:00:00Z"},      // cash -> +50.00
	}
	today := time.Date(2025, 3, 15, 10, 0, 0, 0, loc)

	// Leap Feb 2024: 29 days; days before 2024-02-28 blank, 02-28 cash 500.00, 02-29 expense 800.00 & cash -300.00.
	snapLeap, err := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2024-02", Year: 2024}, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapLeap.Days) != 29 || snapLeap.Days[28].Date != "2024-02-29" {
		t.Fatalf("leap month days = %d, last = %v", len(snapLeap.Days), snapLeap.Days[len(snapLeap.Days)-1])
	}
	if snapLeap.Days[0].Totals != nil || snapLeap.Days[0].Cash != nil {
		t.Fatalf("pre-opening day must be blank: %+v", snapLeap.Days[0])
	}
	if *snapLeap.Days[27].Cash != 50000 || snapLeap.Days[27].Totals.Expense != 0 {
		t.Fatalf("2024-02-28 mismatch: %+v", snapLeap.Days[27])
	}
	if *snapLeap.Days[28].Cash != -30000 || snapLeap.Days[28].Totals.Net != -80000 {
		t.Fatalf("2024-02-29 mismatch: %+v", snapLeap.Days[28])
	}

	// Empty covered month (2024-03): all 31 days have zero totals and carry closing balance -300.00; Shares empty.
	snapEmpty, err := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2024-03", Year: 2024}, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapEmpty.Days) != 31 || len(snapEmpty.Shares) != 0 {
		t.Fatalf("empty month days=%d shares=%d", len(snapEmpty.Days), len(snapEmpty.Shares))
	}
	for _, d := range snapEmpty.Days {
		if d.Totals == nil || d.Totals.Income != 0 || d.Totals.Expense != 0 || *d.Cash != -30000 {
			t.Fatalf("empty month day mismatch: %+v", d)
		}
	}

	// Annual 2024: month 1 (Jan) blank; month 2 net -80000 cash -30000; months 3-11 carry -30000; month 12 income 40000 cash +10000.
	if len(snapLeap.Months) != 12 || snapLeap.Months[0].Totals != nil || snapLeap.Months[0].Cash != nil {
		t.Fatalf("2024 Jan before opening must be blank: %+v", snapLeap.Months[0])
	}
	if *snapLeap.Months[10].Cash != -30000 || snapLeap.Months[10].Totals.Net != 0 {
		t.Fatalf("2024 Nov carry-forward mismatch: %+v", snapLeap.Months[10])
	}
	if snapLeap.Months[11].Date != "2024-12" || *snapLeap.Months[11].Cash != 10000 || snapLeap.Annual.Net != -40000 || *snapLeap.YearCash != 10000 {
		t.Fatalf("2024 Dec / Annual mismatch: month12=%+v annual=%+v yearCash=%v", snapLeap.Months[11], snapLeap.Annual, snapLeap.YearCash)
	}

	// Unfinished current month (2025-03 with today = 2025-03-15): 03-01..03-15 covered, 03-16..03-31 blank; annual 04..12 blank.
	snapCur, err := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2025-03", Year: 2025}, today)
	if err != nil {
		t.Fatal(err)
	}
	if snapCur.Days[14].Date != "2025-03-15" || snapCur.Days[14].Totals == nil || *snapCur.Days[14].Cash != 5000 {
		t.Fatalf("today point mismatch: %+v", snapCur.Days[14])
	}
	if snapCur.Days[15].Date != "2025-03-16" || snapCur.Days[15].Totals != nil || snapCur.Days[15].Cash != nil {
		t.Fatalf("future point must be blank: %+v", snapCur.Days[15])
	}
	if len(snapCur.Months) != 12 || *snapCur.Months[2].Cash != 5000 || snapCur.Months[3].Totals != nil || snapCur.Months[3].Cash != nil {
		t.Fatalf("2025 partial year mismatch: mar=%+v apr=%+v", snapCur.Months[2], snapCur.Months[3])
	}

	// Non-leap Feb 2025 has 28 days.
	snapNonLeap, _ := b.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2025-02", Year: 2025}, today)
	if len(snapNonLeap.Days) != 28 {
		t.Fatalf("2025-02 days = %d, want 28", len(snapNonLeap.Days))
	}

	// 2. Unknown opening: cash nil everywhere, totals and category shares remain accurate.
	unk, _ := New("Asia/Shanghai")
	unk.Entries = []Entry{
		{ID: "u1", Date: "2026-01-10", Type: Expense, Amount: 3000, CategoryID: "food", CreatedAt: "2026-01-10T01:00:00Z", UpdatedAt: "2026-01-10T01:00:00Z"},
		{ID: "u2", Date: "2026-01-10", Type: Expense, Amount: 1000, CategoryID: "transport", CreatedAt: "2026-01-10T02:00:00Z", UpdatedAt: "2026-01-10T02:00:00Z"},
	}
	snapUnk, err := unk.Snapshot(Query{Zone: "Asia/Shanghai", Month: "2026-01", Year: 2026}, time.Date(2026, 2, 1, 10, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if snapUnk.Cash != nil || snapUnk.YearCash != nil || snapUnk.Days[9].Cash != nil || snapUnk.Months[0].Cash != nil {
		t.Fatalf("unknown opening must leave cash nil")
	}
	if len(snapUnk.Shares) != 2 || snapUnk.Shares[0].Category != "food" || math.Abs(snapUnk.Shares[0].Ratio-0.75) > 1e-9 || math.Abs(snapUnk.Shares[1].Ratio-0.25) > 1e-9 {
		t.Fatalf("shares mismatch: %+v", snapUnk.Shares)
	}
}
