//go:build darwin || windows

package sentinel

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
	"github.com/hrthas-king/Samuel/internal/portfolio"
)

func TestBuildRatesInflationSummaryAndPortfolioAIValidation(t *testing.T) {
	// Verify CPI YoY and 10Y nominal / breakeven inflation computation from FRED series
	data := Dataset{
		"DFF":      {"2026-11-27": number(4.50)},
		"DGS2":     {"2026-11-27": number(4.20)},
		"DGS10":    {"2026-10-30": number(4.10), "2026-11-27": number(4.30)},
		"T10YIE":   {"2026-10-30": number(2.25), "2026-11-27": number(2.35)},
		"CPIAUCSL": {},
	}
	// 13 monthly CPI points: Nov 2025 = 310.0 -> Nov 2026 = 319.3 => +3.00% YoY
	base := time.Date(2025, 11, 1, 0, 0, 0, 0, ny)
	for m := 0; m < 13; m++ {
		d := base.AddDate(0, m, 0).Format(dayFormat)
		val := 310.0
		if m == 12 {
			val = 319.3
		}
		data["CPIAUCSL"][d] = number(val)
	}
	ri := buildRatesInflationSummary(data, "2026-11-27", macroIndicators(data, "2026-11-27"))
	if ri.DFFLevel == nil || *ri.DFFLevel != 4.50 || ri.DGS10Level == nil || *ri.DGS10Level != 4.30 {
		t.Fatalf("unexpected rate levels: %+v", ri)
	}
	if ri.CPIYoYPct == nil || *ri.CPIYoYPct != 3.00 || ri.CPIDate != "2026-11-01" {
		t.Fatalf("unexpected CPI YoY calculation: %+v", ri)
	}
	if ri.Breakeven10YPct == nil || *ri.Breakeven10YPct != 2.35 {
		t.Fatalf("unexpected T10YIE: %+v", ri)
	}

	// Verify decodePortfolioAIReport rejects invalid schema and accepts well-formed wrapped JSON
	bad := []byte(`{"executive_summary":"too short"}`)
	if _, err := decodePortfolioAIReport(bad); err == nil {
		t.Fatal("expected error for incomplete JSON")
	}

	valid := PortfolioAIReport{
		AsOf:                "2026-11-30 00:16",
		OverallHealthRating: "集中偏重",
		Confidence:          "medium",
		ExecutiveSummary:    "组合以科技成长资产为主，当前在手浮亏叠加前期已实现清仓亏损导致整体回撤较深，但宏观恐慌回落后赔率正在改善。",
		TodayAnalysis:       "当日主要拖累来自宽基 ETF，场外代理估值带来一定正向贡献。",
		PortfolioDiagnosis: PortfolioDiagnosisSection{
			AllocationSummary:    "股票与QDII仓位占主体，现金留存约15%。",
			PnLAndCostAnalysis:   "总投入33.5万，总资产27.7万，清仓亏损与浮亏各占一半。",
			ConcentrationAndRisk: []string{"纳斯达克科技风格高度集中", "场外代理估值未含人民币汇率波动"},
		},
		MacroEnvironment: MacroEnvironmentSection{
			MarketTrendSummary:      "标普与纳指均位于200日均线上方，上证维持震荡修复。",
			FearAndSentimentSummary: "VIX处中低分位，CNN情绪从恐惧向中性修复。",
			RatesInflationSummary:   "10年期美债与实际利率高位震荡，CPI同比3.0%限制降息节奏。",
			MacroCatalysts:          []string{"关注本周五非农就业报告", "下月FOMC议息表态"},
		},
		HoldingAnalyses: []HoldingAIAnalysis{{
			Name:                "场外纳指基金",
			SymbolOrTrack:       "跟踪 QQQ",
			WeightPct:           25.0,
			RiskLevel:           "high",
			MarketAndTrend:      "跟踪美股纳指100 ETF（QQQ），短期站上50日均线。",
			FundamentalsAndNews: "成分龙头估值处近年中上分位，近期受AI资本开支新闻支撑。",
			KeyRisks:            []string{"美债利率反弹压制高估值科技股", "人民币汇率波动与QDII限购误差"},
			OutlookAndAction:    "避免一次性重仓追高，逢回调分批平衡仓位。",
		}},
		FutureOutlook: FutureOutlookSection{
			ShortTerm:  "短期受非农与利率预期扰动维持高波。",
			MediumTerm: "盈利兑现支撑科技龙头估值消化，但需防范经济降温过度风险。",
			ActionPlan: []string{"补录待补持仓的准确份额", "单赛道总敞口控制在60%以内"},
		},
		MissingDataWarnings: []string{},
	}
	raw, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := append([]byte("```json\n"), raw...)
	wrapped = append(wrapped, []byte("\n```")...)
	decoded, err := decodePortfolioAIReport(wrapped)
	if err != nil || decoded.OverallHealthRating != "集中偏重" || len(decoded.HoldingAnalyses) != 1 {
		t.Fatalf("decodePortfolioAIReport failed: %v (%+v)", err, decoded)
	}

	// Verify analyzePortfolioAI fallback preserves quantitative metrics cleanly when model == nil
	in := PortfolioAIInput{
		AsOf: "2026-11-30 00:16",
		Portfolio: PortfolioDossierSummary{
			NetInvestedKnown: true,
			Holdings: []PortfolioHoldingSummary{
				{Account: "支付宝", Name: "场外纳指基金", BenchmarkSymbol: "QQQ", ValuationMode: "benchmark", ValuationLabel: "基准跟踪 QQQ"},
			},
		},
		RatesInflation: ri,
		Holdings: []market.HoldingResearch{
			{
				Symbol: "QQQ", Name: "QQQ",
				News: []market.ResearchHeadline{{Title: "Tech rally", Source: "Reuters", Category: "市场", URL: "https://example.org/news", PublishedAt: "2026-11-29 20:00"}},
			},
		},
	}
	fallbackRes := analyzePortfolioAI(context.Background(), in, nil, "", nil)
	if fallbackRes.AnalysisMode != "quant_only" || !strings.Contains(fallbackRes.ExecutiveSummary, "纯量化数据摘要模式") {
		t.Fatalf("unexpected fallback result: %+v", fallbackRes)
	}
	if len(fallbackRes.VerifiedNews) != 1 || fallbackRes.VerifiedNews[0].URL != "https://example.org/news" {
		t.Fatalf("expected verified HTTPS news reference, got %+v", fallbackRes.VerifiedNews)
	}
}

func TestPortfolioAITodayUsesCalendarReturnAndPreservesMissingData(t *testing.T) {
	snap := portfolio.ValuationSnapshot{
		ValuedAt: "2026-12-01 14:41:54 +00:00",
		Performance: &portfolio.PortfolioPerformance{Daily: []portfolio.PerformancePoint{{
			EndDate: "2026-12-01", ValuedAt: "2026-12-01 22:41:54 +08:00",
			PeriodStartAt: "2026-12-01 00:00:00 +08:00", PeriodOpeningSource: "midnight",
			OpeningAssetsCNY: number(100000), ClosingAssetsCNY: number(103000),
			ExternalInflowCNY: 3500, PeriodPnLCNY: number(-500), PeriodReturnPct: number(-0.5),
			PeriodMethod: portfolio.MethodDietz, CumPnLCNY: number(900), Quality: portfolio.QualityEstimate,
		}}},
	}
	attribution := &portfolio.DailyAttribution{Positions: []portfolio.DailyPositionContribution{
		{Name: "ETF A", PnLCNY: -600},
		{Name: "基金 B", PnLCNY: 100, Estimated: true},
	}}
	today := summarizeToday(snap, attribution)
	if today.Date != "2026-12-01" || *today.PnLCNY != -500 || *today.ReturnPct != -0.5 ||
		*today.NetInflowCNY != 3500 || today.ReturnMethod != portfolio.MethodDietz || today.Attribution == nil {
		t.Fatalf("wrong daily scope: %+v", today)
	}
	result := analyzePortfolioAI(context.Background(), PortfolioAIInput{Today: today}, nil, "", nil)
	if result.Today != today || !strings.Contains(result.TodayAnalysis, "ETF A") || !strings.Contains(result.TodayAnalysis, "估算") {
		t.Fatalf("daily data was lost in the fallback: %+v", result)
	}
	msgs, err := portfolioAIMessages(PortfolioAIInput{Today: today}, "")
	if err != nil || !strings.Contains(msgs[2].Content, `"pnl_cny":-500`) {
		t.Fatalf("today's measured P&L was not sent to the model: %v", err)
	}

	snap.Performance.Daily[0].PeriodStartAt = "2026-12-01 09:59:00 +08:00"
	if got := summarizeToday(snap, attribution); got.PnLCNY != nil || got.ReturnPct != nil ||
		got.Attribution != nil || got.Quality != portfolio.QualityPending {
		t.Fatalf("a tracking anchor must not be reported as calendar-day data: %+v", got)
	}
}

func TestParseAgyStreamJSONExtractsResponseErrorsAndUsage(t *testing.T) {
	stream := strings.Join([]string{
		`{"event":"init","init":{"model":"claude-opus-5-5-high"}}`,
		`{"event":"step_update","step_update":{"step_type":"agent_response","text_delta":"{\"ok\":true}"}}`,
		"{\"event\":\"result\",\"result\":{\"status\":\"SUCCESS\",\"response\":\"说明文字\\n```json\\n{\\\"ok\\\":true}\\n```\",\"duration_seconds\":12.3,\"usage\":{\"input_tokens\":1000,\"output_tokens\":200,\"thinking_tokens\":50,\"total_tokens\":1250}}}",
	}, "\n")
	var logBuf strings.Builder
	body, err := parseAgyStreamJSON(strings.NewReader(stream), &cliProgress{output: &logBuf})
	if err != nil {
		t.Fatalf("parseAgyStreamJSON failed: %v", err)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("unexpected extracted JSON: %q", string(body))
	}
	if !strings.Contains(logBuf.String(), "claude-opus-5-5-high") || !strings.Contains(logBuf.String(), "in=1000 out=200 think=50") {
		t.Fatalf("missing progress details: %q", logBuf.String())
	}

	errStream := `{"event":"result","result":{"status":"ERROR","error":"quota exceeded"}}` + "\n"
	if _, err := parseAgyStreamJSON(strings.NewReader(errStream), nil); err == nil || !strings.Contains(err.Error(), "quota exceeded") {
		t.Fatalf("expected error detail from agy result, got %v", err)
	}
}
