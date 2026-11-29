package portfolio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	styleGeneral    = 0
	styleHeader     = 1
	styleTitle      = 2
	styleText       = 3
	styleAmount     = 4
	styleAmountSign = 5
	stylePrice3     = 6
	stylePrice2     = 7
	styleShares     = 8
	stylePercent    = 9
	stylePctSign    = 10
	styleFX         = 11
	styleTotalAmt   = 12
	styleTotalSign  = 13
	styleTotalPct   = 14
	styleTotalText  = 15
)

type xlsxCellKind int

const (
	cellEmpty xlsxCellKind = iota
	cellText
	cellNumber
)

type xlsxCell struct {
	kind  xlsxCellKind
	text  string
	num   float64
	style int
}

func textCell(s string, style int) xlsxCell {
	if s == "" {
		return xlsxCell{kind: cellEmpty, style: style}
	}
	return xlsxCell{kind: cellText, text: sanitizeXMLString(s), style: style}
}

func numCell(v float64, style int) xlsxCell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return xlsxCell{kind: cellEmpty, style: style}
	}
	return xlsxCell{kind: cellNumber, num: v, style: style}
}

func optNumCell(v *float64, style int) xlsxCell {
	if v == nil {
		return xlsxCell{kind: cellEmpty, style: style}
	}
	return numCell(*v, style)
}

func optPctCell(pct *float64, style int) xlsxCell {
	if pct == nil {
		return xlsxCell{kind: cellEmpty, style: style}
	}
	return numCell(*pct/100.0, style)
}

func emptyCell(style int) xlsxCell {
	return xlsxCell{kind: cellEmpty, style: style}
}

func sanitizeXMLString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(sanitizeXMLString(s)))
	return buf.String()
}

func colRef(col int) string {
	// 1-based column index -> A, B, ..., Z, AA, AB...
	var out []byte
	for col > 0 {
		col--
		out = append([]byte{byte('A' + col%26)}, out...)
		col /= 26
	}
	return string(out)
}

func cellRef(col, row int) string {
	return colRef(col) + strconv.Itoa(row)
}

type sharedStringPool struct {
	index map[string]int
	items []string
}

func newSharedStringPool() *sharedStringPool {
	return &sharedStringPool{index: make(map[string]int)}
}

func (p *sharedStringPool) intern(s string) int {
	if idx, ok := p.index[s]; ok {
		return idx
	}
	idx := len(p.items)
	p.index[s] = idx
	p.items = append(p.items, s)
	return idx
}

type xlsxSheet struct {
	name   string
	rows   [][]xlsxCell
	widths []float64
}

// ExportXLSX writes an atomic, standalone .xlsx workbook from an immutable ExportBundle.
func ExportXLSX(bundle ExportBundle, destPath string) error {
	if strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("导出路径不能为空")
	}
	var buf bytes.Buffer
	if err := WriteXLSX(bundle, &buf); err != nil {
		return err
	}
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".samuel-export-*.xlsx.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// WriteXLSX encodes the 3-sheet portfolio workbook directly into w using pure Go stdlib.
func WriteXLSX(bundle ExportBundle, w io.Writer) error {
	snap := bundle.Snapshot
	sheets := []xlsxSheet{
		buildOverviewSheet(snap),
		buildHoldingsSheet(snap),
		buildTransactionsSheet(snap),
	}

	pool := newSharedStringPool()
	for i := range sheets {
		for r := range sheets[i].rows {
			for c := range sheets[i].rows[r] {
				cell := &sheets[i].rows[r][c]
				if cell.kind == cellText {
					pool.intern(cell.text)
				}
			}
		}
	}

	zw := zip.NewWriter(w)
	writeFile := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}

	if err := writeFile("[Content_Types].xml", contentTypesXML(len(sheets))); err != nil {
		return err
	}
	if err := writeFile("_rels/.rels", rootRelsXML()); err != nil {
		return err
	}
	if err := writeFile("xl/workbook.xml", workbookXML(sheets)); err != nil {
		return err
	}
	if err := writeFile("xl/_rels/workbook.xml.rels", workbookRelsXML(len(sheets))); err != nil {
		return err
	}
	if err := writeFile("xl/styles.xml", stylesXML()); err != nil {
		return err
	}
	if err := writeFile("xl/sharedStrings.xml", sharedStringsXML(pool)); err != nil {
		return err
	}
	for i, s := range sheets {
		path := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		if err := writeFile(path, worksheetXML(s, pool)); err != nil {
			return err
		}
	}
	return zw.Close()
}

func buildOverviewSheet(snap ValuationSnapshot) xlsxSheet {
	s := xlsxSheet{
		name:   "资产总览",
		widths: []float64{28, 22, 18, 34, 18, 18, 18, 20, 14, 24},
	}
	add := func(cells ...xlsxCell) {
		s.rows = append(s.rows, cells)
	}

	add(textCell("Samuel 持仓资产总览", styleTitle))
	add(
		textCell("快照标识", styleHeader), textCell(snap.SnapshotID, styleText),
		textCell("账本修订号", styleHeader), numCell(float64(snap.Revision), styleGeneral),
		textCell("估值时点", styleHeader), textCell(snap.ValuedAt, styleText),
		textCell("汇总币种", styleHeader), textCell(snap.BaseCurrency, styleText),
	)

	fxRateCell := emptyCell(styleFX)
	fxNote := "未使用或待获取"
	if snap.FX != nil && snap.FX.Rate > 0 {
		fxRateCell = numCell(snap.FX.Rate, styleFX)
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
		textCell("USD/CNY 汇率", styleHeader), fxRateCell,
		textCell("汇率来源与时间", styleHeader), textCell(fxNote, styleText),
		textCell("估值状态", styleHeader), textCell(tagsText, styleText),
		textCell("缺项说明", styleHeader), textCell(missingText, styleText),
	)
	add() // blank spacer

	add(textCell("核心资产指标", styleTitle))
	add(
		textCell("指标名称", styleHeader),
		textCell("金额 / 数值 (CNY)", styleHeader),
		textCell("状态", styleHeader),
		textCell("口径与缺项说明", styleHeader),
	)

	sum := snap.Summary
	netNote := "期初累计净投入 + 建账后外部入金 - 外部出金"
	if !sum.NetInvestedKnown {
		netNote = "期初净投入未知，金额留空待补录"
	}
	add(
		textCell("总投入资产（累计净投入）", styleText),
		optNumCell(sum.NetInvestedCNY, styleAmount),
		textCell(sum.NetInvestedStatus, styleText),
		textCell(netNote, styleText),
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
		textCell("当前总资产（含现金）", styleText),
		optNumCell(sum.TotalAssetsCNY, styleAmount),
		textCell(totalStatus, styleText),
		textCell(totalNote, styleText),
	)
	if sum.TotalAssetsPending {
		add(
			textCell("已估值总资产部分（含现金）", styleText),
			numCell(sum.ValuedTotalAssetsCNY, styleAmount),
			textCell("部分估值", styleText),
			textCell("仅汇总当前已有可用市值的部分", styleText),
		)
	}

	cashStatus := "正常"
	if sum.CashTotalCNY == nil {
		cashStatus = "待估值"
	}
	add(
		textCell("现金合计（折合 CNY）", styleText),
		optNumCell(sum.CashTotalCNY, styleAmount),
		textCell(cashStatus, styleText),
		textCell("各账户人民币与外币现金折算合计", styleText),
	)

	posMVStatus := "正常"
	if sum.PositionsMVPending {
		posMVStatus = "待估值"
	} else if sum.HasSnapshotOrManual || sum.HasBenchmarkEstimate || sum.HasCachedEstimate {
		posMVStatus = tagsText
	}
	add(
		textCell("持仓市值合计（折合 CNY）", styleText),
		optNumCell(sum.PositionsMVCNY, styleAmount),
		textCell(posMVStatus, styleText),
		textCell("不含现金", styleText),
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
		textCell("持仓成本合计（CNY）", styleText),
		optNumCell(sum.PositionsCostCNY, styleAmount),
		textCell(costStatus, styleText),
		textCell(costNote, styleText),
	)
	add(
		textCell("含现金对账合计（成本+现金 CNY）", styleText),
		optNumCell(sum.ReconcileCostCashCNY, styleAmount),
		textCell(costStatus, styleText),
		textCell("持仓推算/剩余成本 + 现金余额，用于账户余额对账", styleText),
	)

	pnlStatus := "正常"
	if sum.UnrealizedPending {
		pnlStatus = "待估值/待补录"
	}
	add(
		textCell("当前持仓浮盈亏（CNY）", styleText),
		optNumCell(sum.UnrealizedPnLCNY, styleAmountSign),
		textCell(pnlStatus, styleText),
		textCell("各标的人民币浮盈亏之和（含汇率变动）", styleText),
	)
	add(
		textCell("持仓整体浮盈亏率", styleText),
		optPctCell(sum.UnrealizedReturnPct, stylePctSign),
		textCell(pnlStatus, styleText),
		textCell("持仓浮盈亏 / 持仓总成本", styleText),
	)

	closedStatus := "正常"
	if !sum.NetInvestedKnown {
		closedStatus = "待补录"
	} else if sum.ClosedLossPending {
		closedStatus = "待估值/待补录"
	}
	add(
		textCell("清仓亏损（CNY）", styleText),
		optNumCell(sum.ClosedLossCNY, styleAmount),
		textCell(closedStatus, styleText),
		textCell("总投入资产 − 当前总资产 − 当前持仓亏损（正数为亏损）", styleText),
	)
	totalLossStatus := "正常"
	if !sum.NetInvestedKnown {
		totalLossStatus = "待补录"
	} else if sum.TotalLossPending {
		totalLossStatus = "待估值"
	}
	add(
		textCell("总亏损（CNY）", styleText),
		optNumCell(sum.TotalLossCNY, styleAmount),
		textCell(totalLossStatus, styleText),
		textCell("总投入资产 − 当前总资产（正数为亏损）", styleText),
	)

	add()
	add(textCell("分账户与分币种汇总", styleTitle))
	add(
		textCell("账户", styleHeader),
		textCell("人民币现金 (CNY)", styleHeader),
		textCell("美元现金 (USD)", styleHeader),
		textCell("现金折合 (CNY)", styleHeader),
		textCell("持仓市值 (CNY)", styleHeader),
		textCell("持仓成本 (CNY)", styleHeader),
		textCell("持仓浮盈亏 (CNY)", styleHeader),
		textCell("账户总资产含现金 (CNY)", styleHeader),
		textCell("占总资产", styleHeader),
		textCell("状态", styleHeader),
	)
	for _, a := range snap.Accounts {
		add(
			textCell(a.Account, styleText),
			numCell(a.CashCNY, styleAmount),
			numCell(a.CashUSD, styleAmount),
			optNumCell(a.CashTotalCNY, styleAmount),
			optNumCell(a.PositionsMVCNY, styleAmount),
			optNumCell(a.PositionsCostCNY, styleAmount),
			optNumCell(a.UnrealizedPnLCNY, styleAmountSign),
			optNumCell(a.TotalAssetsCNY, styleAmount),
			optPctCell(a.WeightPct, stylePercent),
			textCell(a.Status, styleText),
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
		textCell("合计", styleTotalText),
		numCell(sumCNY, styleTotalAmt),
		numCell(sumUSD, styleTotalAmt),
		optNumCell(sum.CashTotalCNY, styleTotalAmt),
		optNumCell(sum.PositionsMVCNY, styleTotalAmt),
		optNumCell(sum.PositionsCostCNY, styleTotalAmt),
		optNumCell(sum.UnrealizedPnLCNY, styleTotalSign),
		optNumCell(sum.TotalAssetsCNY, styleTotalAmt),
		optPctCell(totalWeight, styleTotalPct),
		textCell(totalStatus, styleTotalText),
	)
	return s
}

func buildHoldingsSheet(snap ValuationSnapshot) xlsxSheet {
	s := xlsxSheet{
		name:   "持仓明细",
		widths: []float64{12, 10, 18, 10, 12, 8, 12, 12, 12, 22, 16, 16, 16, 18, 18, 16, 16, 12, 16, 16, 12, 24, 20, 24, 24, 18, 28},
	}
	add := func(cells ...xlsxCell) {
		s.rows = append(s.rows, cells)
	}

	add(
		textCell("快照标识", styleHeader), textCell(snap.SnapshotID, styleText),
		textCell("账本修订号", styleHeader), numCell(float64(snap.Revision), styleGeneral),
		textCell("估值时点", styleHeader), textCell(snap.ValuedAt, styleText),
		textCell("汇总币种", styleHeader), textCell(snap.BaseCurrency, styleText),
	)
	add(
		textCell("账户", styleHeader),
		textCell("行类型", styleHeader),
		textCell("标的名称", styleHeader),
		textCell("市场", styleHeader),
		textCell("代码", styleHeader),
		textCell("原币", styleHeader),
		textCell("数量", styleHeader),
		textCell("最新价（原币）", styleHeader),
		textCell("行情涨跌幅", styleHeader),
		textCell("行情时段", styleHeader),
		textCell("剩余成本（原币）", styleHeader),
		textCell("剩余成本（CNY）", styleHeader),
		textCell("成本来源", styleHeader),
		textCell("建账后累计买入额（原币）", styleHeader),
		textCell("建账后累计买入额（CNY）", styleHeader),
		textCell("持仓市值（原币）", styleHeader),
		textCell("持仓市值（CNY）", styleHeader),
		textCell("占总资产", styleHeader),
		textCell("当前浮盈亏（原币）", styleHeader),
		textCell("当前浮盈亏（CNY）", styleHeader),
		textCell("持仓浮盈亏率", styleHeader),
		textCell("估值方式", styleHeader),
		textCell("报价来源", styleHeader),
		textCell("源报价时间", styleHeader),
		textCell("估值时间", styleHeader),
		textCell("状态", styleHeader),
		textCell("缺数/备注", styleHeader),
	)

	for _, p := range snap.Positions {
		priceStyle := stylePrice2
		if p.Decimals == 3 {
			priceStyle = stylePrice3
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
			textCell(p.Account, styleText),
			textCell("持仓", styleText),
			textCell(p.Name, styleText),
			textCell(p.Market, styleText),
			textCell(p.Code, styleText), // text cell preserves leading zeros (e.g. "000001") and empty stays blank
			textCell(p.Currency, styleText),
			optNumCell(p.Shares, styleShares),
			optNumCell(p.LatestPrice, priceStyle),
			optPctCell(p.QuoteChangePct, stylePctSign),
			textCell(p.QuoteSession, styleText),
			optNumCell(p.CostOrig, styleAmount),
			optNumCell(p.CostCNY, styleAmount),
			textCell(p.CostSourceLabel, styleText),
			optNumCell(p.BuyCumOrig, styleAmount),
			optNumCell(p.BuyCumCNY, styleAmount),
			optNumCell(p.MarketValueOrig, styleAmount),
			optNumCell(p.MarketValueCNY, styleAmount),
			optPctCell(p.WeightPct, stylePercent),
			optNumCell(p.UnrealizedOrig, styleAmountSign),
			optNumCell(p.UnrealizedCNY, styleAmountSign),
			optPctCell(p.UnrealizedPct, stylePctSign),
			textCell(p.ValuationLabel, styleText),
			textCell(p.QuoteSource, styleText),
			textCell(p.QuoteTime, styleText),
			textCell(p.ValuedAt, styleText),
			textCell(status, styleText),
			textCell(p.MissingReason, styleText),
		)
	}

	for _, c := range snap.CashRows {
		add(
			textCell(c.Account, styleText),
			textCell("现金", styleText),
			textCell(c.Name, styleText),
			textCell(MarketCash, styleText),
			emptyCell(styleText), // no ticker code
			textCell(c.Currency, styleText),
			emptyCell(styleShares),
			emptyCell(stylePrice2),
			emptyCell(stylePctSign),
			emptyCell(styleText),
			emptyCell(styleAmount),
			emptyCell(styleAmount),
			emptyCell(styleText),
			emptyCell(styleAmount),
			emptyCell(styleAmount),
			numCell(c.BalanceOrig, styleAmount),
			optNumCell(c.BalanceCNY, styleAmount),
			optPctCell(c.WeightPct, stylePercent),
			emptyCell(styleAmountSign),
			emptyCell(styleAmountSign),
			emptyCell(stylePctSign),
			textCell("账户现金余额", styleText),
			emptyCell(styleText),
			emptyCell(styleText),
			textCell(snap.ValuedAt, styleText),
			textCell(c.Status, styleText),
			textCell(c.MissingReason, styleText),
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
		textCell("小计", styleTotalText),
		textCell("持仓小计", styleTotalText),
		textCell("全部持仓（不含现金）", styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		textCell("CNY", styleTotalText),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalText),
		emptyCell(styleTotalAmt),
		optNumCell(sum.PositionsCostCNY, styleTotalAmt),
		emptyCell(styleTotalText),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		optNumCell(sum.PositionsMVCNY, styleTotalAmt),
		optPctCell(posWeight, styleTotalPct),
		emptyCell(styleTotalSign),
		optNumCell(sum.UnrealizedPnLCNY, styleTotalSign),
		optPctCell(sum.UnrealizedReturnPct, styleTotalPct),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		textCell(snap.ValuedAt, styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
	)
	add(
		textCell("合计", styleTotalText),
		textCell("总计", styleTotalText),
		textCell("当前总资产（含现金）", styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		textCell("CNY", styleTotalText),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalText),
		emptyCell(styleTotalAmt),
		optNumCell(sum.ReconcileCostCashCNY, styleTotalAmt),
		textCell("含现金成本对账", styleTotalText),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		emptyCell(styleTotalAmt),
		optNumCell(sum.TotalAssetsCNY, styleTotalAmt),
		optPctCell(totalWeight, styleTotalPct),
		emptyCell(styleTotalSign),
		optNumCell(sum.UnrealizedPnLCNY, styleTotalSign),
		optPctCell(sum.UnrealizedReturnPct, styleTotalPct),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
		textCell(snap.ValuedAt, styleTotalText),
		emptyCell(styleTotalText),
		emptyCell(styleTotalText),
	)
	return s
}

func buildTransactionsSheet(snap ValuationSnapshot) xlsxSheet {
	s := xlsxSheet{
		name:   "交易流水",
		widths: []float64{24, 8, 12, 14, 24, 24, 10, 18, 12, 12, 12, 12, 8, 16, 18, 16, 16, 16, 16, 14, 34},
	}
	add := func(cells ...xlsxCell) {
		s.rows = append(s.rows, cells)
	}

	add(
		textCell("快照标识", styleHeader), textCell(snap.SnapshotID, styleText),
		textCell("账本修订号", styleHeader), numCell(float64(snap.Revision), styleGeneral),
		textCell("导出时点", styleHeader), textCell(snap.ValuedAt, styleText),
	)
	add(
		textCell("记录 ID", styleHeader),
		textCell("序号", styleHeader),
		textCell("账户", styleHeader),
		textCell("类型", styleHeader),
		textCell("实际已知时间", styleHeader),
		textCell("录入时间", styleHeader),
		textCell("市场", styleHeader),
		textCell("标的名称", styleHeader),
		textCell("代码", styleHeader),
		textCell("数量", styleHeader),
		textCell("成交单价", styleHeader),
		textCell("费用", styleHeader),
		textCell("币种", styleHeader),
		textCell("历史汇率 (1 USD = X CNY)", styleHeader),
		textCell("汇率来源", styleHeader),
		textCell("现金变动（原币）", styleHeader),
		textCell("现金变动（CNY）", styleHeader),
		textCell("已实现盈亏（原币）", styleHeader),
		textCell("已实现盈亏（CNY）", styleHeader),
		textCell("状态", styleHeader),
		textCell("备注", styleHeader),
	)
	for _, tx := range snap.Transactions {
		priceStyle := stylePrice2
		if tx.Symbol != "" && (strings.HasSuffix(tx.Symbol, ".SZ") || strings.HasSuffix(tx.Symbol, ".SS")) {
			if len(tx.Code) == 6 && (tx.Code[0] == '1' || tx.Code[0] == '5') {
				priceStyle = stylePrice3
			}
		}
		add(
			textCell(tx.ID, styleText),
			numCell(float64(tx.Seq), styleGeneral),
			textCell(tx.Account, styleText),
			textCell(tx.TypeLabel, styleText),
			textCell(tx.OccurredAt, styleText),
			textCell(tx.RecordedAt, styleText),
			textCell(tx.Market, styleText),
			textCell(tx.Name, styleText),
			textCell(tx.Code, styleText), // text cell preserves leading zeros!
			optNumCell(tx.Quantity, styleShares),
			optNumCell(tx.Price, priceStyle),
			optNumCell(tx.Fee, styleAmount),
			textCell(tx.Currency, styleText),
			optNumCell(tx.FXRate, styleFX),
			textCell(tx.FXSource, styleText),
			optNumCell(tx.CashDeltaOrig, styleAmountSign),
			optNumCell(tx.CashDeltaCNY, styleAmountSign),
			optNumCell(tx.RealizedPnLOrig, styleAmountSign),
			optNumCell(tx.RealizedPnLCNY, styleAmountSign),
			textCell(tx.Status, styleText),
			textCell(tx.Note, styleText),
		)
	}
	return s
}

func contentTypesXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	b.WriteString(`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

func rootRelsXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`)
}

func workbookXML(sheets []xlsxSheet) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	b.WriteString(`<sheets>`)
	for i, s := range sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(s.name), i+1, i+1)
	}
	b.WriteString(`</sheets></workbook>`)
	return []byte(b.String())
}

func workbookRelsXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, sheetCount+1)
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, sheetCount+2)
	b.WriteString(`</Relationships>`)
	return []byte(b.String())
}

func stylesXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<numFmts count="8">` +
		`<numFmt numFmtId="164" formatCode="#,##0.00"/>` +
		`<numFmt numFmtId="165" formatCode="+#,##0.00;-#,##0.00;0.00"/>` +
		`<numFmt numFmtId="166" formatCode="#,##0.000"/>` +
		`<numFmt numFmtId="167" formatCode="#,##0.####"/>` +
		`<numFmt numFmtId="168" formatCode="0.00%"/>` +
		`<numFmt numFmtId="169" formatCode="+0.00%;-0.00%;0.00%"/>` +
		`<numFmt numFmtId="170" formatCode="0.0000"/>` +
		`<numFmt numFmtId="171" formatCode="0"/>` +
		`</numFmts>` +
		`<fonts count="3">` +
		`<font><sz val="11"/><name val="PingFang SC"/></font>` +
		`<font><b/><sz val="11"/><name val="PingFang SC"/></font>` +
		`<font><b/><sz val="13"/><name val="PingFang SC"/></font>` +
		`</fonts>` +
		`<fills count="3">` +
		`<fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FFEAF2F1"/></patternFill></fill>` +
		`</fills>` +
		`<borders count="3">` +
		`<border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left/><right/><top/><bottom style="thin"><color rgb="FFB8C9C7"/></bottom><diagonal/></border>` +
		`<border><left/><right/><top style="thin"><color rgb="FF7D9492"/></top><bottom/><diagonal/></border>` +
		`</borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="16">` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` + // 0: General
		`<xf numFmtId="49" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyNumberFormat="1"/>` + // 1: Header
		`<xf numFmtId="49" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1" applyNumberFormat="1"/>` + // 2: Title
		`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 3: Text (@)
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 4: Amount
		`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 5: Signed Amount
		`<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 6: Price3
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 7: Price2
		`<xf numFmtId="167" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 8: Shares
		`<xf numFmtId="168" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 9: Percent
		`<xf numFmtId="169" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 10: Signed Percent
		`<xf numFmtId="170" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` + // 11: FX 4dp
		`<xf numFmtId="164" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 12: Total Amount
		`<xf numFmtId="165" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 13: Total Signed Amount
		`<xf numFmtId="168" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 14: Total Percent
		`<xf numFmtId="49" fontId="1" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyNumberFormat="1"/>` + // 15: Total Text
		`</cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
		`</styleSheet>`)
}

func sharedStringsXML(pool *sharedStringPool) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&b, `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(pool.items), len(pool.items))
	for _, s := range pool.items {
		b.WriteString(`<si><t xml:space="preserve">`)
		b.WriteString(xmlEscape(s))
		b.WriteString(`</t></si>`)
	}
	b.WriteString(`</sst>`)
	return []byte(b.String())
}

func worksheetXML(s xlsxSheet, pool *sharedStringPool) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if len(s.widths) > 0 {
		b.WriteString(`<cols>`)
		for i, w := range s.widths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.1f" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	for rIdx, row := range s.rows {
		rowNum := rIdx + 1
		if len(row) == 0 {
			fmt.Fprintf(&b, `<row r="%d"/>`, rowNum)
			continue
		}
		fmt.Fprintf(&b, `<row r="%d">`, rowNum)
		for cIdx, c := range row {
			ref := cellRef(cIdx+1, rowNum)
			switch c.kind {
			case cellEmpty:
				if c.style != 0 {
					fmt.Fprintf(&b, `<c r="%s" s="%d"/>`, ref, c.style)
				}
			case cellText:
				id := pool.intern(c.text)
				fmt.Fprintf(&b, `<c r="%s" t="s" s="%d"><v>%d</v></c>`, ref, c.style, id)
			case cellNumber:
				fmt.Fprintf(&b, `<c r="%s" t="n" s="%d"><v>%s</v></c>`, ref, c.style, strconv.FormatFloat(c.num, 'f', -1, 64))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return []byte(b.String())
}
