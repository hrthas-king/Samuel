//go:build (windows || darwin) && (amd64 || arm64)

package market

import (
	"fmt"
	"math"
	"testing"
)

func TestPortfolioResearchParsersAndTrendStats(t *testing.T) {
	yahooBody := []byte(`{"chart":{"result":[{"meta":{"symbol":"QQQ"},"indicators":{"quote":[{"close":[100,101,102,103,104,105],"high":[101,102,103,104,105,110],"low":[99,100,101,102,103,104]}]}}]}}`)
	closes, lo, hi, ok := parseYahooYearCloses("QQQ", yahooBody)
	if !ok || len(closes) != 6 || lo != 99 || hi != 110 {
		t.Fatalf("parseYahooYearCloses mismatch: ok=%v len=%d lo=%v hi=%v", ok, len(closes), lo, hi)
	}

	tencentBody := []byte(`{"code":0,"data":{"sz159632":{"day":[["2026-11-20","1.90","2.00","2.05","1.88"],["2026-11-21","2.00","2.10","2.15","1.95"]]}}}`)
	tCloses, tLo, tHi, tOk := parseTencentYearCloses("sz159632", tencentBody)
	if !tOk || len(tCloses) != 2 || tLo != 1.88 || tHi != 2.15 {
		t.Fatalf("parseTencentYearCloses mismatch: ok=%v len=%d lo=%v hi=%v", tOk, len(tCloses), tLo, tHi)
	}

	// Build 210 closes linearly from 100..309 and check 5d/20d/60d and 50/200MA distance + 52w position
	series := make([]float64, 210)
	for i := range series {
		series[i] = float64(100 + i)
	}
	yl, yh := 100.0, 320.0
	res := HoldingResearch{YearLow: &yl, YearHigh: &yh}
	applyTrendStats(&res, series, 309)
	if res.Return5DPct == nil || math.Abs(*res.Return5DPct-(5.0/304.0*100.0)) > 0.05 {
		t.Fatalf("unexpected 5D return: %v", res.Return5DPct)
	}
	if res.Dist50MAPct == nil || res.Dist200MAPct == nil || *res.Dist200MAPct <= 0 {
		t.Fatalf("expected positive MA distances, got 50=%v 200=%v", res.Dist50MAPct, res.Dist200MAPct)
	}
	wantPos := fmt.Sprintf("%.1f", (309.0-100.0)/(320.0-100.0)*100.0)
	if res.PosIn52WPct == nil || fmt.Sprintf("%.1f", *res.PosIn52WPct) != wantPos {
		t.Fatalf("PosIn52WPct = %v, want %s", res.PosIn52WPct, wantPos)
	}
}
