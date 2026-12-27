package portfolio

import (
	"fmt"
	"io"
	"strings"

	"github.com/hrthas-king/Samuel/internal/xlsx"
)

func portfolioSheets(bundle ExportBundle) []xlsx.Sheet {
	snap := bundle.Snapshot
	return []xlsx.Sheet{buildOverviewSheet(snap), buildHoldingsSheet(snap), buildTransactionsSheet(snap)}
}

func ExportXLSX(bundle ExportBundle, destPath string) error {
	return xlsx.Save(portfolioSheets(bundle), destPath)
}

func WriteXLSX(bundle ExportBundle, w io.Writer) error {
	return xlsx.Write(portfolioSheets(bundle), w)
}

func buildOverviewSheet(snap ValuationSnapshot) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "资产总览",
		Widths: []float64{28, 22, 18, 34, 18, 18, 18, 20, 14, 24},
	}
	add := func(cells ...xlsx.Cell) {
		s.Rows = append(s.Rows, cells)
	}

	add(xlsx.Text("Samuel 持仓资产总览", xlsx.StyleTitle))
	add(
		xlsx.Text("快照标识", xlsx.StyleHeader), xlsx.Text(snap.SnapshotID, xlsx.StyleText),
		xlsx.Text("账本修订号", xlsx.StyleHeader), xlsx.Number(float64(snap.Revision), xlsx.StyleGeneral),
		xlsx.Text("估值时点", xlsx.StyleHeader), xlsx.Text(snap.ValuedAt, xlsx.StyleText),
		xlsx.Text("汇总币种", xlsx.StyleHeader), xlsx.Text(snap.BaseCurrency, xlsx.StyleText),
	)

	fxRateCell := xlsx.Empty(xlsx.StyleFX)
	fxNote := "未使用或待获取"
	if snap.FX != nil && snap.FX.Rate > 0 {
		fxRateCell = xlsx.Number(snap.FX.Rate, xlsx.StyleFX)
		fxNote = snap.FX.Source
		if snap.FX.At != "" {
			fxNote += " · 源时间 " + snap.FX.At
		}
		if snap.FX.Cached {
			fxNote += " · 缓存估算"
		}
	} else if snap.FX != nil && snap.FX.Err != "" {
		fxNote = "缺失: " + snap.FX.Err
	}
	tagsText := strings.Join(snap.ValuationTags, "；")
	if tagsText == "" {
		tagsText = "正常市场估值"
	}
	missingText := strings.Join(snap.MissingReasons, "；")
	if missingText == "" {
		missingText = "无"
	}
	add(
		xlsx.Text("USD/CNY 汇率", xlsx.StyleHeader), fxRateCell,
		xlsx.Text("汇率来源与时间", xlsx.StyleHeader), xlsx.Text(fxNote, xlsx.StyleText),
		xlsx.Text("估值状态", xlsx.StyleHeader), xlsx.Text(tagsText, xlsx.StyleText),
		xlsx.Text("缺项说明", xlsx.StyleHeader), xlsx.Text(missingText, xlsx.StyleText),
	)
	add() // blank spacer

	add(xlsx.Text("核心资产指标", xlsx.StyleTitle))
	add(
		xlsx.Text("指标名称", xlsx.StyleHeader),
		xlsx.Text("金额 / 数值 (CNY)", xlsx.StyleHeader),
		xlsx.Text("状态", xlsx.StyleHeader),
		xlsx.Text("口径与缺项说明", xlsx.StyleHeader),
	)

	sum := snap.Summary
	netNote := "期初累计净投入 + 建账后外部入金 - 外部出金"
	if !sum.NetInvestedKnown {
		netNote = "期初净投入未知，金额留空待补录"
	}
	add(
		xlsx.Text("总投入资产（累计净投入）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.NetInvestedCNY, xlsx.StyleAmount),
		xlsx.Text(sum.NetInvestedStatus, xlsx.StyleText),
		xlsx.Text(netNote, xlsx.StyleText),
	)

	totalStatus := "正常"
	totalNote := "现金 + 全部持仓折人民币市值"
	if sum.TotalAssetsPending {
		totalStatus = "待估值"
		totalNote = fmt.Sprintf("存在无法估值持仓，完整总资产留空；已估值部分 = %.2f CNY；原因: %s", sum.ValuedTotalAssetsCNY, missingText)
	} else if sum.HasSnapshotOrManual || sum.HasBenchmarkEstimate || sum.HasCachedEstimate {
		totalStatus = tagsText
	}
	add(
		xlsx.Text("当前总资产（含现金）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.TotalAssetsCNY, xlsx.StyleAmount),
		xlsx.Text(totalStatus, xlsx.StyleText),
		xlsx.Text(totalNote, xlsx.StyleText),
	)
	if sum.TotalAssetsPending {
		add(
			xlsx.Text("已估值总资产部分（含现金）", xlsx.StyleText),
			xlsx.Number(sum.ValuedTotalAssetsCNY, xlsx.StyleAmount),
			xlsx.Text("部分估值", xlsx.StyleText),
			xlsx.Text("仅汇总当前已有可用市值的部分", xlsx.StyleText),
		)
	}

	cashStatus := "正常"
	if sum.CashTotalCNY == nil {
		cashStatus = "待估值"
	}
	add(
		xlsx.Text("现金合计（折合 CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.CashTotalCNY, xlsx.StyleAmount),
		xlsx.Text(cashStatus, xlsx.StyleText),
		xlsx.Text("各账户人民币与外币现金折算合计", xlsx.StyleText),
	)

	posMVStatus := "正常"
	if sum.PositionsMVPending {
		posMVStatus = "待估值"
	} else if sum.HasSnapshotOrManual || sum.HasBenchmarkEstimate || sum.HasCachedEstimate {
		posMVStatus = tagsText
	}
	add(
		xlsx.Text("持仓市值合计（折合 CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.PositionsMVCNY, xlsx.StyleAmount),
		xlsx.Text(posMVStatus, xlsx.StyleText),
		xlsx.Text("不含现金", xlsx.StyleText),
	)

	costStatus := "正常"
	costNote := "当前仍持有份额对应的剩余成本"
	if sum.HasInferredSnapshotCost {
		costNote = "含截图推算成本（市值 - 在手浮盈亏）"
	}
	if sum.PositionsCostPending {
		costStatus = "待补录"
		costNote = "部分美元持仓缺少历史成本汇率"
	}
	add(
		xlsx.Text("持仓成本合计（CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.PositionsCostCNY, xlsx.StyleAmount),
		xlsx.Text(costStatus, xlsx.StyleText),
		xlsx.Text(costNote, xlsx.StyleText),
	)
	add(
		xlsx.Text("含现金对账合计（成本+现金 CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.ReconcileCostCashCNY, xlsx.StyleAmount),
		xlsx.Text(costStatus, xlsx.StyleText),
		xlsx.Text("持仓推算/剩余成本 + 现金余额，用于账户余额对账", xlsx.StyleText),
	)

	pnlStatus := "正常"
	if sum.UnrealizedPending {
		pnlStatus = "待估值/待补录"
	}
	add(
		xlsx.Text("当前持仓浮盈亏（CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.UnrealizedPnLCNY, xlsx.StyleAmountSign),
		xlsx.Text(pnlStatus, xlsx.StyleText),
		xlsx.Text("各标的人民币浮盈亏之和（含汇率变动）", xlsx.StyleText),
	)
	add(
		xlsx.Text("持仓整体浮盈亏率", xlsx.StyleText),
		xlsx.OptionalPercent(sum.UnrealizedReturnPct, xlsx.StylePctSign),
		xlsx.Text(pnlStatus, xlsx.StyleText),
		xlsx.Text("持仓浮盈亏 / 持仓总成本", xlsx.StyleText),
	)

	closedStatus := "正常"
	if !sum.NetInvestedKnown {
		closedStatus = "待补录"
	} else if sum.ClosedLossPending {
		closedStatus = "待估值/待补录"
	}
	add(
		xlsx.Text("清仓亏损（CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.ClosedLossCNY, xlsx.StyleAmount),
		xlsx.Text(closedStatus, xlsx.StyleText),
		xlsx.Text("总投入资产 − 当前总资产 − 当前持仓亏损（正数为亏损）", xlsx.StyleText),
	)
	totalLossStatus := "正常"
	if !sum.NetInvestedKnown {
		totalLossStatus = "待补录"
	} else if sum.TotalLossPending {
		totalLossStatus = "待估值"
	}
	add(
		xlsx.Text("总亏损（CNY）", xlsx.StyleText),
		xlsx.OptionalNumber(sum.TotalLossCNY, xlsx.StyleAmount),
		xlsx.Text(totalLossStatus, xlsx.StyleText),
		xlsx.Text("总投入资产 − 当前总资产（正数为亏损）", xlsx.StyleText),
	)

	add()
	add(xlsx.Text("分账户与分币种汇总", xlsx.StyleTitle))
	add(
		xlsx.Text("账户", xlsx.StyleHeader),
		xlsx.Text("人民币现金 (CNY)", xlsx.StyleHeader),
		xlsx.Text("美元现金 (USD)", xlsx.StyleHeader),
		xlsx.Text("现金折合 (CNY)", xlsx.StyleHeader),
		xlsx.Text("持仓市值 (CNY)", xlsx.StyleHeader),
		xlsx.Text("持仓成本 (CNY)", xlsx.StyleHeader),
		xlsx.Text("持仓浮盈亏 (CNY)", xlsx.StyleHeader),
		xlsx.Text("账户总资产含现金 (CNY)", xlsx.StyleHeader),
		xlsx.Text("占总资产", xlsx.StyleHeader),
		xlsx.Text("状态", xlsx.StyleHeader),
	)
	for _, a := range snap.Accounts {
		add(
			xlsx.Text(a.Account, xlsx.StyleText),
			xlsx.Number(a.CashCNY, xlsx.StyleAmount),
			xlsx.Number(a.CashUSD, xlsx.StyleAmount),
			xlsx.OptionalNumber(a.CashTotalCNY, xlsx.StyleAmount),
			xlsx.OptionalNumber(a.PositionsMVCNY, xlsx.StyleAmount),
			xlsx.OptionalNumber(a.PositionsCostCNY, xlsx.StyleAmount),
			xlsx.OptionalNumber(a.UnrealizedPnLCNY, xlsx.StyleAmountSign),
			xlsx.OptionalNumber(a.TotalAssetsCNY, xlsx.StyleAmount),
			xlsx.OptionalPercent(a.WeightPct, xlsx.StylePercent),
			xlsx.Text(a.Status, xlsx.StyleText),
		)
	}
	var sumCNY, sumUSD float64
	for _, a := range snap.Accounts {
		sumCNY += a.CashCNY
		sumUSD += a.CashUSD
	}
	var totalWeight *float64
	if !sum.TotalAssetsPending && sum.TotalAssetsCNY != nil && *sum.TotalAssetsCNY > 0 {
		w := 100.0
		totalWeight = &w
	}
	add(
		xlsx.Text("合计", xlsx.StyleTotalText),
		xlsx.Number(sumCNY, xlsx.StyleTotalAmt),
		xlsx.Number(sumUSD, xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.CashTotalCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.PositionsMVCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.PositionsCostCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.UnrealizedPnLCNY, xlsx.StyleTotalSign),
		xlsx.OptionalNumber(sum.TotalAssetsCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalPercent(totalWeight, xlsx.StyleTotalPct),
		xlsx.Text(totalStatus, xlsx.StyleTotalText),
	)
	return s
}

func buildHoldingsSheet(snap ValuationSnapshot) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "持仓明细",
		Widths: []float64{12, 10, 18, 10, 12, 8, 12, 12, 12, 22, 16, 16, 16, 18, 18, 16, 16, 12, 16, 16, 12, 24, 20, 24, 24, 18, 28},
	}
	add := func(cells ...xlsx.Cell) {
		s.Rows = append(s.Rows, cells)
	}

	add(
		xlsx.Text("快照标识", xlsx.StyleHeader), xlsx.Text(snap.SnapshotID, xlsx.StyleText),
		xlsx.Text("账本修订号", xlsx.StyleHeader), xlsx.Number(float64(snap.Revision), xlsx.StyleGeneral),
		xlsx.Text("估值时点", xlsx.StyleHeader), xlsx.Text(snap.ValuedAt, xlsx.StyleText),
		xlsx.Text("汇总币种", xlsx.StyleHeader), xlsx.Text(snap.BaseCurrency, xlsx.StyleText),
	)
	add(
		xlsx.Text("账户", xlsx.StyleHeader),
		xlsx.Text("行类型", xlsx.StyleHeader),
		xlsx.Text("标的名称", xlsx.StyleHeader),
		xlsx.Text("市场", xlsx.StyleHeader),
		xlsx.Text("代码", xlsx.StyleHeader),
		xlsx.Text("原币", xlsx.StyleHeader),
		xlsx.Text("数量", xlsx.StyleHeader),
		xlsx.Text("最新价（原币）", xlsx.StyleHeader),
		xlsx.Text("行情涨跌幅", xlsx.StyleHeader),
		xlsx.Text("行情时段", xlsx.StyleHeader),
		xlsx.Text("剩余成本（原币）", xlsx.StyleHeader),
		xlsx.Text("剩余成本（CNY）", xlsx.StyleHeader),
		xlsx.Text("成本来源", xlsx.StyleHeader),
		xlsx.Text("建账后累计买入额（原币）", xlsx.StyleHeader),
		xlsx.Text("建账后累计买入额（CNY）", xlsx.StyleHeader),
		xlsx.Text("持仓市值（原币）", xlsx.StyleHeader),
		xlsx.Text("持仓市值（CNY）", xlsx.StyleHeader),
		xlsx.Text("占总资产", xlsx.StyleHeader),
		xlsx.Text("当前浮盈亏（原币）", xlsx.StyleHeader),
		xlsx.Text("当前浮盈亏（CNY）", xlsx.StyleHeader),
		xlsx.Text("持仓浮盈亏率", xlsx.StyleHeader),
		xlsx.Text("估值方式", xlsx.StyleHeader),
		xlsx.Text("报价来源", xlsx.StyleHeader),
		xlsx.Text("源报价时间", xlsx.StyleHeader),
		xlsx.Text("估值时间", xlsx.StyleHeader),
		xlsx.Text("状态", xlsx.StyleHeader),
		xlsx.Text("缺数/备注", xlsx.StyleHeader),
	)

	for _, p := range snap.Positions {
		priceStyle := xlsx.StylePrice2
		if p.Decimals == 3 {
			priceStyle = xlsx.StylePrice3
		}
		status := quoteStatusLabel(p.QuoteStatus, p.QuoteSession)
		if p.ValuationMode == ModeSnapshot || p.ValuationMode == ModeManual {
			if status == "" {
				status = p.ValuationLabel
			}
		} else if p.MissingReason != "" {
			status = "待估值"
		}
		add(
			xlsx.Text(p.Account, xlsx.StyleText),
			xlsx.Text("持仓", xlsx.StyleText),
			xlsx.Text(p.Name, xlsx.StyleText),
			xlsx.Text(p.Market, xlsx.StyleText),
			xlsx.Text(p.Code, xlsx.StyleText), // text cell preserves leading zeros (e.g. "000001") and empty stays blank
			xlsx.Text(p.Currency, xlsx.StyleText),
			xlsx.OptionalNumber(p.Shares, xlsx.StyleShares),
			xlsx.OptionalNumber(p.LatestPrice, priceStyle),
			xlsx.OptionalPercent(p.QuoteChangePct, xlsx.StylePctSign),
			xlsx.Text(p.QuoteSession, xlsx.StyleText),
			xlsx.OptionalNumber(p.CostOrig, xlsx.StyleAmount),
			xlsx.OptionalNumber(p.CostCNY, xlsx.StyleAmount),
			xlsx.Text(p.CostSourceLabel, xlsx.StyleText),
			xlsx.OptionalNumber(p.BuyCumOrig, xlsx.StyleAmount),
			xlsx.OptionalNumber(p.BuyCumCNY, xlsx.StyleAmount),
			xlsx.OptionalNumber(p.MarketValueOrig, xlsx.StyleAmount),
			xlsx.OptionalNumber(p.MarketValueCNY, xlsx.StyleAmount),
			xlsx.OptionalPercent(p.WeightPct, xlsx.StylePercent),
			xlsx.OptionalNumber(p.UnrealizedOrig, xlsx.StyleAmountSign),
			xlsx.OptionalNumber(p.UnrealizedCNY, xlsx.StyleAmountSign),
			xlsx.OptionalPercent(p.UnrealizedPct, xlsx.StylePctSign),
			xlsx.Text(p.ValuationLabel, xlsx.StyleText),
			xlsx.Text(p.QuoteSource, xlsx.StyleText),
			xlsx.Text(p.QuoteTime, xlsx.StyleText),
			xlsx.Text(p.ValuedAt, xlsx.StyleText),
			xlsx.Text(status, xlsx.StyleText),
			xlsx.Text(p.MissingReason, xlsx.StyleText),
		)
	}

	for _, c := range snap.CashRows {
		add(
			xlsx.Text(c.Account, xlsx.StyleText),
			xlsx.Text("现金", xlsx.StyleText),
			xlsx.Text(c.Name, xlsx.StyleText),
			xlsx.Text(MarketCash, xlsx.StyleText),
			xlsx.Empty(xlsx.StyleText), // no ticker code
			xlsx.Text(c.Currency, xlsx.StyleText),
			xlsx.Empty(xlsx.StyleShares),
			xlsx.Empty(xlsx.StylePrice2),
			xlsx.Empty(xlsx.StylePctSign),
			xlsx.Empty(xlsx.StyleText),
			xlsx.Empty(xlsx.StyleAmount),
			xlsx.Empty(xlsx.StyleAmount),
			xlsx.Empty(xlsx.StyleText),
			xlsx.Empty(xlsx.StyleAmount),
			xlsx.Empty(xlsx.StyleAmount),
			xlsx.Number(c.BalanceOrig, xlsx.StyleAmount),
			xlsx.OptionalNumber(c.BalanceCNY, xlsx.StyleAmount),
			xlsx.OptionalPercent(c.WeightPct, xlsx.StylePercent),
			xlsx.Empty(xlsx.StyleAmountSign),
			xlsx.Empty(xlsx.StyleAmountSign),
			xlsx.Empty(xlsx.StylePctSign),
			xlsx.Text("账户现金余额", xlsx.StyleText),
			xlsx.Empty(xlsx.StyleText),
			xlsx.Empty(xlsx.StyleText),
			xlsx.Text(snap.ValuedAt, xlsx.StyleText),
			xlsx.Text(c.Status, xlsx.StyleText),
			xlsx.Text(c.MissingReason, xlsx.StyleText),
		)
	}

	sum := snap.Summary
	var totalWeight *float64
	if !sum.TotalAssetsPending && sum.TotalAssetsCNY != nil && *sum.TotalAssetsCNY > 0 {
		w := 100.0
		totalWeight = &w
	}
	// Subtotal of positions only (counted once by row type "持仓")
	var posWeight *float64
	if !sum.TotalAssetsPending && sum.TotalAssetsCNY != nil && *sum.TotalAssetsCNY > 0 && sum.PositionsMVCNY != nil {
		w := (*sum.PositionsMVCNY / *sum.TotalAssetsCNY) * 100.0
		posWeight = &w
	}
	add(
		xlsx.Text("小计", xlsx.StyleTotalText),
		xlsx.Text("持仓小计", xlsx.StyleTotalText),
		xlsx.Text("全部持仓（不含现金）", xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Text("CNY", xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.PositionsCostCNY, xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.PositionsMVCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalPercent(posWeight, xlsx.StyleTotalPct),
		xlsx.Empty(xlsx.StyleTotalSign),
		xlsx.OptionalNumber(sum.UnrealizedPnLCNY, xlsx.StyleTotalSign),
		xlsx.OptionalPercent(sum.UnrealizedReturnPct, xlsx.StyleTotalPct),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Text(snap.ValuedAt, xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
	)
	add(
		xlsx.Text("合计", xlsx.StyleTotalText),
		xlsx.Text("总计", xlsx.StyleTotalText),
		xlsx.Text("当前总资产（含现金）", xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Text("CNY", xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.ReconcileCostCashCNY, xlsx.StyleTotalAmt),
		xlsx.Text("含现金成本对账", xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.Empty(xlsx.StyleTotalAmt),
		xlsx.OptionalNumber(sum.TotalAssetsCNY, xlsx.StyleTotalAmt),
		xlsx.OptionalPercent(totalWeight, xlsx.StyleTotalPct),
		xlsx.Empty(xlsx.StyleTotalSign),
		xlsx.OptionalNumber(sum.UnrealizedPnLCNY, xlsx.StyleTotalSign),
		xlsx.OptionalPercent(sum.UnrealizedReturnPct, xlsx.StyleTotalPct),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Text(snap.ValuedAt, xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
		xlsx.Empty(xlsx.StyleTotalText),
	)
	return s
}

func buildTransactionsSheet(snap ValuationSnapshot) xlsx.Sheet {
	s := xlsx.Sheet{
		Name:   "交易流水",
		Widths: []float64{24, 8, 12, 14, 24, 24, 10, 18, 12, 12, 12, 12, 8, 16, 18, 16, 16, 16, 16, 14, 34},
	}
	add := func(cells ...xlsx.Cell) {
		s.Rows = append(s.Rows, cells)
	}

	add(
		xlsx.Text("快照标识", xlsx.StyleHeader), xlsx.Text(snap.SnapshotID, xlsx.StyleText),
		xlsx.Text("账本修订号", xlsx.StyleHeader), xlsx.Number(float64(snap.Revision), xlsx.StyleGeneral),
		xlsx.Text("导出时点", xlsx.StyleHeader), xlsx.Text(snap.ValuedAt, xlsx.StyleText),
	)
	add(
		xlsx.Text("记录 ID", xlsx.StyleHeader),
		xlsx.Text("序号", xlsx.StyleHeader),
		xlsx.Text("账户", xlsx.StyleHeader),
		xlsx.Text("类型", xlsx.StyleHeader),
		xlsx.Text("实际已知时间", xlsx.StyleHeader),
		xlsx.Text("录入时间", xlsx.StyleHeader),
		xlsx.Text("市场", xlsx.StyleHeader),
		xlsx.Text("标的名称", xlsx.StyleHeader),
		xlsx.Text("代码", xlsx.StyleHeader),
		xlsx.Text("数量", xlsx.StyleHeader),
		xlsx.Text("成交单价", xlsx.StyleHeader),
		xlsx.Text("费用", xlsx.StyleHeader),
		xlsx.Text("币种", xlsx.StyleHeader),
		xlsx.Text("历史汇率 (1 USD = X CNY)", xlsx.StyleHeader),
		xlsx.Text("汇率来源", xlsx.StyleHeader),
		xlsx.Text("现金变动（原币）", xlsx.StyleHeader),
		xlsx.Text("现金变动（CNY）", xlsx.StyleHeader),
		xlsx.Text("已实现盈亏（原币）", xlsx.StyleHeader),
		xlsx.Text("已实现盈亏（CNY）", xlsx.StyleHeader),
		xlsx.Text("状态", xlsx.StyleHeader),
		xlsx.Text("备注", xlsx.StyleHeader),
	)
	for _, tx := range snap.Transactions {
		priceStyle := xlsx.StylePrice2
		if tx.Symbol != "" && (strings.HasSuffix(tx.Symbol, ".SZ") || strings.HasSuffix(tx.Symbol, ".SS")) {
			if len(tx.Code) == 6 && (tx.Code[0] == '1' || tx.Code[0] == '5') {
				priceStyle = xlsx.StylePrice3
			}
		}
		add(
			xlsx.Text(tx.ID, xlsx.StyleText),
			xlsx.Number(float64(tx.Seq), xlsx.StyleGeneral),
			xlsx.Text(tx.Account, xlsx.StyleText),
			xlsx.Text(tx.TypeLabel, xlsx.StyleText),
			xlsx.Text(tx.OccurredAt, xlsx.StyleText),
			xlsx.Text(tx.RecordedAt, xlsx.StyleText),
			xlsx.Text(tx.Market, xlsx.StyleText),
			xlsx.Text(tx.Name, xlsx.StyleText),
			xlsx.Text(tx.Code, xlsx.StyleText), // text cell preserves leading zeros!
			xlsx.OptionalNumber(tx.Quantity, xlsx.StyleShares),
			xlsx.OptionalNumber(tx.Price, priceStyle),
			xlsx.OptionalNumber(tx.Fee, xlsx.StyleAmount),
			xlsx.Text(tx.Currency, xlsx.StyleText),
			xlsx.OptionalNumber(tx.FXRate, xlsx.StyleFX),
			xlsx.Text(tx.FXSource, xlsx.StyleText),
			xlsx.OptionalNumber(tx.CashDeltaOrig, xlsx.StyleAmountSign),
			xlsx.OptionalNumber(tx.CashDeltaCNY, xlsx.StyleAmountSign),
			xlsx.OptionalNumber(tx.RealizedPnLOrig, xlsx.StyleAmountSign),
			xlsx.OptionalNumber(tx.RealizedPnLCNY, xlsx.StyleAmountSign),
			xlsx.Text(tx.Status, xlsx.StyleText),
			xlsx.Text(tx.Note, xlsx.StyleText),
		)
	}
	return s
}
