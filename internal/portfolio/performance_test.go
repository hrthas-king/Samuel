package portfolio

import (
	"math"
	"math/big"
	"testing"
	"time"
)

func ratStr(s string) *big.Rat {
	r, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return r
}

func cst(y int, m time.Month, d, hh, mm, ss int) time.Time {
	return time.Date(y, m, d, hh, mm, ss, 0, BeijingLocation())
}

func assertNear(t *testing.T, label string, got *float64, want float64, tol float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %.4f", label, want)
	}
	if math.Abs(*got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol %.6f)", label, *got, want, tol)
	}
}

func TestPerformanceGoldenReconciliation(t *testing.T) {
	// Synthetic reconciliation case (plan section 5):
	// Opening anchor 100,000 -> Day+1 deposit +20,000 (flat) -> Day+2 gain +2,400 -> Day+3 withdraw -10,000 (flat).
	// All inside one week (Mon 2026-11-02 .. Sun 2026-11-08) and one month (2026-11).
	now := cst(2026, 11, 5, 16, 0, 0)
	perf := ComputePerformance(PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{
				Date:           "2026-11-02",
				ValuedAt:       cst(2026, 11, 2, 15, 0, 0),
				TotalAssetsCNY: ratStr("100000"),
				PositionsMVCNY: ratStr("80000"),
				CashCNY:        ratStr("20000"),
				Quality:        QualityVerified,
				IsOriginAnchor: true,
			},
			{
				Date:           "2026-11-03",
				ValuedAt:       cst(2026, 11, 3, 15, 0, 0),
				TotalAssetsCNY: ratStr("120000"),
				PositionsMVCNY: ratStr("80000"),
				CashCNY:        ratStr("40000"),
				Quality:        QualityVerified,
			},
			{
				Date:           "2026-11-04",
				ValuedAt:       cst(2026, 11, 4, 15, 0, 0),
				TotalAssetsCNY: ratStr("122400"),
				PositionsMVCNY: ratStr("82400"),
				CashCNY:        ratStr("40000"),
				Quality:        QualityVerified,
			},
			{
				Date:           "2026-11-05",
				ValuedAt:       cst(2026, 11, 5, 16, 0, 0),
				TotalAssetsCNY: ratStr("112400"),
				PositionsMVCNY: ratStr("82400"),
				CashCNY:        ratStr("30000"),
				Quality:        QualityVerified,
			},
		},
		CashFlows: []CashFlowInput{
			{
				ID:           "dep-1",
				At:           cst(2026, 11, 3, 10, 0, 0),
				NetAmountCNY: ratStr("20000"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("100000"),
			},
			{
				ID:           "wd-1",
				At:           cst(2026, 11, 5, 10, 0, 0),
				NetAmountCNY: ratStr("-10000"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("122400"),
			},
		},
	})

	if perf.OriginDate != "2026-11-02" {
		t.Fatalf("OriginDate = %q, want 2026-11-02", perf.OriginDate)
	}
	if len(perf.Daily) != 4 {
		t.Fatalf("len(Daily) = %d, want 4", len(perf.Daily))
	}

	// Day 0 (anchor)
	d0 := perf.Daily[0]
	if !d0.IsOrigin || d0.StatusBadge != "起点" || d0.PeriodPnLCNY != nil || d0.PeriodReturnPct != nil {
		t.Fatalf("unexpected origin day: %+v", d0)
	}
	assertNear(t, "d0 closing", d0.ClosingAssetsCNY, 100000, 0.01)
	assertNear(t, "d0 cumRet", d0.CumReturnPct, 0, 0.001)

	// Day 1 (+20,000 flat)
	d1 := perf.Daily[1]
	assertNear(t, "d1 closing", d1.ClosingAssetsCNY, 120000, 0.01)
	if math.Abs(d1.ExternalInflowCNY-20000) > 0.01 {
		t.Fatalf("d1 inflow = %.2f, want 20000", d1.ExternalInflowCNY)
	}
	assertNear(t, "d1 pnl", d1.PeriodPnLCNY, 0, 0.01)
	assertNear(t, "d1 periodRet", d1.PeriodReturnPct, 0, 0.001)
	assertNear(t, "d1 cumRet", d1.CumReturnPct, 0, 0.001)

	// Day 2 (+2,400 gain)
	d2 := perf.Daily[2]
	assertNear(t, "d2 closing", d2.ClosingAssetsCNY, 122400, 0.01)
	assertNear(t, "d2 pnl", d2.PeriodPnLCNY, 2400, 0.01)
	assertNear(t, "d2 periodRet", d2.PeriodReturnPct, 2.0, 0.001)
	assertNear(t, "d2 cumPnL", d2.CumPnLCNY, 2400, 0.01)
	assertNear(t, "d2 cumRet", d2.CumReturnPct, 2.0, 0.001)

	// Day 3 (-10,000 flat, today inProgress)
	d3 := perf.Daily[3]
	if !d3.InProgress || d3.AsOfText != "截至 16:00" {
		t.Fatalf("d3 should be inProgress with 截至 16:00, got inProgress=%v asOf=%q", d3.InProgress, d3.AsOfText)
	}
	assertNear(t, "d3 closing", d3.ClosingAssetsCNY, 112400, 0.01)
	if math.Abs(d3.ExternalInflowCNY-(-10000)) > 0.01 {
		t.Fatalf("d3 inflow = %.2f, want -10000", d3.ExternalInflowCNY)
	}
	assertNear(t, "d3 pnl", d3.PeriodPnLCNY, 0, 0.01)
	assertNear(t, "d3 cumPnL", d3.CumPnLCNY, 2400, 0.01)

	month := perf.Windows["m1"]
	if month.RequestedStartDate != "2026-10-07" || month.EffectiveStartAt != perf.OriginAt {
		t.Fatalf("month should use the recorded origin after its requested start: %+v", month)
	}
	assertNear(t, "month opening", month.OpeningAssetsCNY, 100000, 0.01)
	anchor := month.Points[d0.Key]
	assertNear(t, "window at origin", anchor.ReturnPct, 0, 0.000001)
	close := month.Points[d3.Key]
	assertNear(t, "month inflow", close.NetFlowCNY, 10000, 0.01)
	assertNear(t, "month profit", close.PnLCNY, 2400, 0.01)
	assertNear(t, "month TWR", close.ReturnPct, 2.0, 0.000001)
	assertNear(t, "d3 cumRet", d3.CumReturnPct, 2.0, 0.001)

	// Weekly & Monthly reconciliation
	if len(perf.Weekly) != 1 || len(perf.Monthly) != 1 {
		t.Fatalf("unexpected weekly/monthly counts: %d/%d", len(perf.Weekly), len(perf.Monthly))
	}
	for _, p := range []PerformancePoint{perf.Weekly[0], perf.Monthly[0]} {
		assertNear(t, p.Key+" opening", p.OpeningAssetsCNY, 100000, 0.01)
		assertNear(t, p.Key+" closing", p.ClosingAssetsCNY, 112400, 0.01)
		if math.Abs(p.ExternalInflowCNY-10000) > 0.01 {
			t.Fatalf("%s inflow = %.2f, want 10000", p.Key, p.ExternalInflowCNY)
		}
		assertNear(t, p.Key+" periodPnL", p.PeriodPnLCNY, 2400, 0.01)
		assertNear(t, p.Key+" periodRet", p.PeriodReturnPct, 2.0, 0.001)
		assertNear(t, p.Key+" cumPnL", p.CumPnLCNY, 2400, 0.01)
		assertNear(t, p.Key+" cumRet", p.CumReturnPct, 2.0, 0.001)
		if !p.InProgress || p.AsOfText != "截至今日" {
			t.Fatalf("%s should have 截至今日, got %q", p.Key, p.AsOfText)
		}
	}

	// Sum of full daily PnLs == Weekly PnL == Monthly PnL
	dailyPnLSum := 0.0
	for _, d := range perf.Daily {
		if d.PeriodPnLCNY != nil {
			dailyPnLSum += *d.PeriodPnLCNY
		}
	}
	if math.Abs(dailyPnLSum-*perf.Weekly[0].PeriodPnLCNY) > 0.01 {
		t.Fatalf("daily sum %.2f != weekly %.2f", dailyPnLSum, *perf.Weekly[0].PeriodPnLCNY)
	}

	// Weekly drilldown contains Mon..Sun (7 days), Monthly contains 30 days of Nov 2026.
	if len(perf.Weekly[0].Days) != 7 {
		t.Fatalf("weekly drilldown len = %d, want 7", len(perf.Weekly[0].Days))
	}
	if !perf.Weekly[0].Days[6].Future {
		t.Fatalf("Sunday 2026-11-08 should be marked Future on Thursday 2026-11-05")
	}
	if len(perf.Monthly[0].Days) != 30 {
		t.Fatalf("Nov monthly drilldown len = %d, want 30", len(perf.Monthly[0].Days))
	}
}

func TestPerformanceGeometricCompoundingFirstDepositAndZeroPrincipal(t *testing.T) {
	// 1) +10% then -10% -> -1.00% cumulative TWR.
	// 2) First deposit from empty 0 portfolio establishes baseline without 0-denominator error.
	// 3) Full withdrawal to zero yields zero-base ("—") cleanly afterwards.
	now := cst(2026, 11, 14, 18, 0, 0)
	perf := ComputePerformance(PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{
				Date:             "2026-11-10",
				OriginStartTime:  cst(2026, 11, 10, 9, 0, 0),
				ValuedAt:         cst(2026, 11, 10, 18, 0, 0),
				OpeningKnown:     true,
				OpeningAssetsCNY: ratStr("0"),
				TotalAssetsCNY:   ratStr("10000"),
				Quality:          QualityVerified,
			},
			{
				Date:           "2026-11-11",
				ValuedAt:       cst(2026, 11, 11, 18, 0, 0),
				TotalAssetsCNY: ratStr("11000"), // +10%
				Quality:        QualityVerified,
			},
			{
				Date:           "2026-11-12",
				ValuedAt:       cst(2026, 11, 12, 18, 0, 0),
				TotalAssetsCNY: ratStr("9900"), // -10% -> cumulative -1%
				Quality:        QualityVerified,
			},
			{
				Date:           "2026-11-13",
				ValuedAt:       cst(2026, 11, 13, 18, 0, 0),
				TotalAssetsCNY: ratStr("0"), // Full withdrawal at flat
				Quality:        QualityVerified,
			},
			{
				Date:           "2026-11-14",
				ValuedAt:       cst(2026, 11, 14, 18, 0, 0),
				TotalAssetsCNY: ratStr("0"), // Remains 0 -> MethodZeroBase on day
				Quality:        QualityVerified,
			},
		},
		CashFlows: []CashFlowInput{
			{
				ID:           "init-dep",
				At:           cst(2026, 11, 10, 10, 0, 0),
				NetAmountCNY: ratStr("10000"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("0"),
			},
			{
				ID:           "full-wd",
				At:           cst(2026, 11, 13, 10, 0, 0),
				NetAmountCNY: ratStr("-9900"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("9900"),
			},
		},
	})

	assertNear(t, "day0 periodRet", perf.Daily[0].PeriodReturnPct, 0, 0.001)
	assertNear(t, "day1 periodRet", perf.Daily[1].PeriodReturnPct, 10.0, 0.001)
	assertNear(t, "day2 periodRet", perf.Daily[2].PeriodReturnPct, -10.0, 0.001)
	assertNear(t, "day2 cumRet", perf.Daily[2].CumReturnPct, -1.0, 0.001)
	assertNear(t, "day2 cumPnL", perf.Daily[2].CumPnLCNY, -100.0, 0.01)

	// Day 4 has 0 principal throughout -> PeriodReturnPct == nil, PeriodMethod == MethodZeroBase
	if perf.Daily[4].PeriodReturnPct != nil || perf.Daily[4].PeriodMethod != MethodZeroBase {
		t.Fatalf("day4 should be MethodZeroBase with nil PeriodReturnPct: %+v", perf.Daily[4])
	}
	// Cumulative at Day 4 retains prior active sub-periods (-1.00%)
	assertNear(t, "day4 cumRet", perf.Daily[4].CumReturnPct, -1.0, 0.001)
}

func TestPerformancePureDepositWithdrawAndFees(t *testing.T) {
	now := cst(2026, 11, 12, 18, 0, 0)
	perf := ComputePerformance(PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{Date: "2026-11-10", TotalAssetsCNY: ratStr("50000"), Quality: QualityVerified, IsOriginAnchor: true},
			{Date: "2026-11-11", TotalAssetsCNY: ratStr("80000"), Quality: QualityVerified}, // +30k deposit, flat
			{Date: "2026-11-12", TotalAssetsCNY: ratStr("59950"), Quality: QualityVerified}, // -20k withdraw + 50 internal fee
		},
		CashFlows: []CashFlowInput{
			{ID: "d", At: cst(2026, 11, 11, 11, 0, 0), NetAmountCNY: ratStr("30000"), PreKnown: true, PreAssetsCNY: ratStr("50000")},
			{ID: "w", At: cst(2026, 11, 12, 11, 0, 0), NetAmountCNY: ratStr("-20000"), PreKnown: true, PreAssetsCNY: ratStr("80000")},
		},
	})
	assertNear(t, "pure deposit pnl", perf.Daily[1].PeriodPnLCNY, 0, 0.01)
	assertNear(t, "pure deposit ret", perf.Daily[1].PeriodReturnPct, 0, 0.001)
	// Fee (-50) happens in day 2 (on 60,000 post-withdraw -> 59,950 = -50 / 60000 = -0.08333...%)
	assertNear(t, "fee day pnl", perf.Daily[2].PeriodPnLCNY, -50, 0.01)
	assertNear(t, "fee cum pnl", perf.Weekly[0].PeriodPnLCNY, -50, 0.01)
	assertNear(t, "fee twr", perf.Weekly[0].PeriodReturnPct, -50.0/60000.0*100.0, 0.001)
}

func TestPerformanceModifiedDietzFallbackAndPendingGap(t *testing.T) {
	// Missing flow-time valuation triggers Modified Dietz fallback labeled 估算.
	now := cst(2026, 11, 13, 23, 59, 0)
	perf := ComputePerformance(PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{Date: "2026-11-10", TotalAssetsCNY: ratStr("100000"), Quality: QualityVerified, IsOriginAnchor: true},
			// 2026-11-11 missing boundary flow price: 100,000 -> +20,000 at 12:00 CST -> close 122,200
			// W = 12h / 24h = 0.5 -> AvgCap = 100,000 + 10,000 = 110,000 -> PnL = 2,200 -> Dietz = +2.00%.
			{Date: "2026-11-11", TotalAssetsCNY: ratStr("122200"), Quality: QualityVerified},
			// 2026-11-12 omitted intentionally -> pending gap!
			{Date: "2026-11-13", TotalAssetsCNY: ratStr("122200"), Quality: QualityVerified},
		},
		CashFlows: []CashFlowInput{
			{ID: "midday", At: cst(2026, 11, 11, 12, 0, 0), NetAmountCNY: ratStr("20000"), PreKnown: false},
		},
	})

	d1 := perf.Daily[1]
	if d1.PeriodMethod != MethodDietz || d1.Quality != QualityEstimate || d1.StatusBadge != "估算" {
		t.Fatalf("expected Dietz estimate on day1, got method=%s quality=%s badge=%q", d1.PeriodMethod, d1.Quality, d1.StatusBadge)
	}
	assertNear(t, "dietz day1 ret", d1.PeriodReturnPct, 2.0, 0.001)

	d2 := perf.Daily[2]
	if d2.Quality != QualityPending || d2.StatusBadge != "待补" || d2.ClosingAssetsCNY != nil || d2.PeriodPnLCNY != nil {
		t.Fatalf("expected pending gap on 2026-11-12, got %+v", d2)
	}
	if !perf.HasPendingGaps || !perf.Estimated {
		t.Fatalf("expected HasPendingGaps and Estimated flags set on portfolio performance")
	}

	// Day after pending gap refuses single-day PeriodPnL since prior day closing is missing,
	// while ClosingAssets and Cumulative metrics still compute cleanly.
	d3 := perf.Daily[3]
	if d3.PeriodPnLCNY != nil || d3.PeriodReturnPct != nil {
		t.Fatalf("day after pending gap should not fabricate single-day PnL/Return: %+v", d3)
	}
	assertNear(t, "day after gap closing", d3.ClosingAssetsCNY, 122200, 0.01)
	assertNear(t, "day after gap cumPnL", d3.CumPnLCNY, 2200, 0.01)
}

func TestPerformanceBeijingBoundariesCrossYearCrossMonthAndLeapYear(t *testing.T) {
	// US Eastern Friday 16:00 EST (UTC-5) on 2026-11-06 -> Sat 2026-11-07 05:00 +08:00.
	est := time.FixedZone("EST", -5*3600)
	usFriClose := time.Date(2026, 11, 6, 16, 0, 0, 0, est)
	if got := ToBeijingDate(usFriClose); got != "2026-11-07" {
		t.Fatalf("US Friday close mapped to %q, want 2026-11-07", got)
	}

	// Sunday 23:59:59 vs Monday 00:00:00 left-closed boundary
	sunKey, _, _, _, _, _ := WeekWindow(ToBeijingDate(cst(2026, 11, 8, 23, 59, 59)))
	monKey, _, _, _, _, _ := WeekWindow(ToBeijingDate(cst(2026, 11, 9, 0, 0, 0)))
	if sunKey != "2026-11-02" || monKey != "2026-11-09" {
		t.Fatalf("unexpected week keys: sun=%q mon=%q", sunKey, monKey)
	}

	// Leap year Feb 2024 vs common year Feb 2026
	_, leapStart, leapEnd, _, _, _ := MonthWindow("2024-02-15")
	_, commStart, commEnd, _, _, _ := MonthWindow("2026-02-15")
	if leapStart != "2024-02-01" || leapEnd != "2024-02-29" {
		t.Fatalf("2024-02 range = %s..%s", leapStart, leapEnd)
	}
	if commStart != "2026-02-01" || commEnd != "2026-02-28" {
		t.Fatalf("2026-02 range = %s..%s", commStart, commEnd)
	}

	// Cross-year week: 2025-12-29 (Mon) .. 2026-01-04 (Sun), with cross-month split.
	perf := ComputePerformance(PerformanceInput{
		Now: cst(2026, 1, 4, 20, 0, 0),
		Days: []DailyValuationInput{
			{Date: "2025-12-29", TotalAssetsCNY: ratStr("100000"), Quality: QualityVerified, IsOriginAnchor: true},
			{Date: "2025-12-30", TotalAssetsCNY: ratStr("101000"), Quality: QualityVerified}, // +1,000
			{Date: "2025-12-31", TotalAssetsCNY: ratStr("102000"), Quality: QualityVerified}, // +1,000 (Dec close)
			{Date: "2026-01-01", TotalAssetsCNY: ratStr("102000"), Quality: QualityClosed},   // Holiday
			{Date: "2026-01-02", TotalAssetsCNY: ratStr("104040"), Quality: QualityVerified}, // +2,040 (+2% on 102,000)
			{Date: "2026-01-03", TotalAssetsCNY: ratStr("104040"), Quality: QualityClosed},
			{Date: "2026-01-04", TotalAssetsCNY: ratStr("104040"), Quality: QualityClosed},
		},
	})
	if len(perf.Weekly) != 1 || perf.Weekly[0].Key != "2025-12-29" {
		t.Fatalf("expected 1 cross-year week key 2025-12-29, got %+v", perf.Weekly)
	}
	assertNear(t, "cross-year week pnl", perf.Weekly[0].PeriodPnLCNY, 4040, 0.01)
	assertNear(t, "cross-year week twr", perf.Weekly[0].PeriodReturnPct, 4.04, 0.001)

	if len(perf.Monthly) != 2 || perf.Monthly[0].Key != "2025-12" || perf.Monthly[1].Key != "2026-01" {
		t.Fatalf("expected 2025-12 and 2026-01 monthly split, got %+v", perf.Monthly)
	}
	// Dec: 100,000 -> 102,000 (+2,000, +2.00%)
	assertNear(t, "2025-12 pnl", perf.Monthly[0].PeriodPnLCNY, 2000, 0.01)
	assertNear(t, "2025-12 periodRet", perf.Monthly[0].PeriodReturnPct, 2.0, 0.001)
	// Jan: opens from Dec close 102,000 -> 104,040 (+2,040, period +2.00%, cumulative +4.04%)
	assertNear(t, "2026-01 opening", perf.Monthly[1].OpeningAssetsCNY, 102000, 0.01)
	assertNear(t, "2026-01 pnl", perf.Monthly[1].PeriodPnLCNY, 2040, 0.01)
	assertNear(t, "2026-01 periodRet", perf.Monthly[1].PeriodReturnPct, 2.0, 0.001)
	assertNear(t, "2026-01 cumRet", perf.Monthly[1].CumReturnPct, 4.04, 0.001)
	ytd := perf.Windows["ytd"]
	if ytd.RequestedStartDate != "2026-01-01" || len(ytd.Points) != 4 {
		t.Fatalf("YTD should exclude the preceding year: %+v", ytd)
	}
	assertNear(t, "YTD base", ytd.OpeningAssetsCNY, 102000, 0.01)
	assertNear(t, "YTD closing return", ytd.Points["2026-01-04"].ReturnPct, 2.0, 0.000001)
}

func TestPerformanceCumulativeOriginPreservedOver30PlusDays(t *testing.T) {
	// 45 days of data; day 44 cumulative still reflects origin day 0 even when UI crops to last 30 days.
	start := cst(2026, 10, 1, 16, 0, 0)
	days := make([]DailyValuationInput, 0, 45)
	val := 100000.0
	for i := 0; i < 45; i++ {
		tDay := start.AddDate(0, 0, i)
		dStr := tDay.Format("2006-01-02")
		if i > 0 {
			val += 100.0
		}
		days = append(days, DailyValuationInput{
			Date:           dStr,
			ValuedAt:       tDay,
			TotalAssetsCNY: ratStr(big.NewRat(int64(val), 1).FloatString(0)),
			Quality:        QualityVerified,
			IsOriginAnchor: i == 0,
		})
	}
	perf := ComputePerformance(PerformanceInput{Now: start.AddDate(0, 0, 44), Days: days})
	if perf.DefaultWindowDays != 30 || len(perf.Daily) != 45 {
		t.Fatalf("DefaultWindowDays=%d len(Daily)=%d", perf.DefaultWindowDays, len(perf.Daily))
	}
	last := perf.Daily[len(perf.Daily)-1]
	assertNear(t, "day44 cumPnL", last.CumPnLCNY, 4400, 0.01)
	assertNear(t, "day44 cumRet", last.CumReturnPct, 4.4, 0.001)
	month := perf.Windows["m1"]
	if len(month.Points) != 30 || month.RequestedStartDate != "2026-10-16" || month.OpeningSource != openingPrevious {
		t.Fatalf("wrong 30-day boundary: %+v", month)
	}
	monthClose := month.Points[last.Key]
	assertNear(t, "month opening", month.OpeningAssetsCNY, 101400, 0.01)
	assertNear(t, "month profit", monthClose.PnLCNY, 3000, 0.01)
	assertNear(t, "month return", monthClose.ReturnPct, 3000.0/101400*100, 0.000001)
	if !monthClose.Estimated || last.IsCarryForward || last.ValuationQuality != QualityVerified {
		t.Fatalf("opening estimate must remain separate from verified valuation: %+v / %+v", monthClose, last)
	}
	// Same final cumulative at the latest date for Weekly & Monthly.
	assertNear(t, "last week cumRet", perf.Weekly[len(perf.Weekly)-1].CumReturnPct, 4.4, 0.001)
	assertNear(t, "last month cumRet", perf.Monthly[len(perf.Monthly)-1].CumReturnPct, 4.4, 0.001)
}

func TestPerformanceSameSecondValuationAndFlows(t *testing.T) {
	now := cst(2026, 12, 1, 9, 15, 21)
	perf := ComputePerformance(PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{
				Date:             "2026-12-01",
				ValuedAt:         now,
				OpeningKnown:     true,
				OpeningAssetsCNY: ratStr("100000"),
				TotalAssetsCNY:   ratStr("110000"),
				Quality:          QualityVerified,
			},
		},
		CashFlows: []CashFlowInput{
			{
				ID:           "f1",
				At:           now,
				NetAmountCNY: ratStr("20000"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("100000"),
			},
			{
				ID:           "f2",
				At:           now,
				NetAmountCNY: ratStr("-10000"),
				PreKnown:     true,
				PreAssetsCNY: ratStr("120000"),
			},
		},
	})
	d := perf.Daily[0]
	w := perf.Weekly[0]
	m := perf.Monthly[0]
	for _, pt := range []PerformancePoint{d, w, m} {
		if math.Abs(pt.ExternalInflowCNY-10000) > 0.01 || math.Abs(pt.CumInflowCNY-10000) > 0.01 {
			t.Fatalf("%s inflow mismatch: %+v", pt.Key, pt)
		}
		assertNear(t, pt.Key+" periodPnL", pt.PeriodPnLCNY, 0, 0.01)
		assertNear(t, pt.Key+" cumPnL", pt.CumPnLCNY, 0, 0.01)
		assertNear(t, pt.Key+" periodRet", pt.PeriodReturnPct, 0, 0.001)
		assertNear(t, pt.Key+" cumRet", pt.CumReturnPct, 0, 0.001)
	}
}

func TestRollingWindowRemainsAtMissingMidnightAndPendingClose(t *testing.T) {
	now := cst(2024, 3, 6, 10, 30, 0)
	start, _, _ := DayWindow("2024-02-29") // Inclusive week ending March 6.
	input := PerformanceInput{
		Now: now,
		Days: []DailyValuationInput{
			{Date: "2024-02-28", ValuedAt: start.Add(-time.Hour), TotalAssetsCNY: ratStr("100"), Quality: QualityVerified},
			{Date: "2024-02-29", TotalAssetsCNY: ratStr("111"), Quality: QualityVerified,
				calendarOpening: &performanceOpening{at: start, source: openingMissing}},
			{Date: "2024-03-01", TotalAssetsCNY: ratStr("112"), Quality: QualityClosed, IsCarryForward: true},
			{Date: "2024-03-06", Quality: QualityPending},
		},
		CashFlows: []CashFlowInput{
			{At: start.Add(-time.Second), NetAmountCNY: ratStr("999")},
			{At: start, NetAmountCNY: ratStr("11")},
			{At: now, NetAmountCNY: ratStr("-1")},
			{At: now.Add(time.Second), NetAmountCNY: ratStr("999")},
		},
	}
	perf := ComputePerformance(input)
	week := perf.Windows["w1"]
	if week.RequestedStartDate != "2024-02-29" || week.OpeningSource != openingMissing || week.OpeningAssetsCNY != nil || len(week.Points) != 7 {
		t.Fatalf("must keep explicit missing opening: %+v", week)
	}
	close := week.Points["2024-03-06"]
	assertNear(t, "pending close known flows", close.NetFlowCNY, 10, 0.01)
	if first := week.Points["2024-02-29"]; first.PnLCNY != nil || first.ReturnPct != nil {
		t.Fatalf("missing opening must prevent return calculation: %+v", first)
	}
	if close.PnLCNY != nil || close.ReturnPct != nil || !perf.Daily[2].IsCarryForward {
		t.Fatalf("pending close or explicit carry-forward lost: %+v", perf.Daily)
	}
	input.Days[1].calendarOpening = &performanceOpening{at: start, source: openingMidnight, assets: ratStr("100")}
	input.CashFlows = append(input.CashFlows, CashFlowInput{At: now.Add(-time.Minute)})
	perf = ComputePerformance(input)
	week = perf.Windows["w1"]
	assertNear(t, "opening with missing close", week.OpeningAssetsCNY, 100, 0.01)
	if week.Points["2024-03-06"].NetFlowCNY != nil || !perf.Daily[len(perf.Daily)-1].PeriodFlowUnknown {
		t.Fatal("unpriced external cash flow was displayed as zero")
	}
}
