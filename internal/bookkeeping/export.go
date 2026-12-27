package bookkeeping

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/xlsx"
)

// Workbook renders the full selected period from a pinned ledger and valuation date.
func (b Book) Workbook(scope, key string, now time.Time) ([]xlsx.Sheet, error) {
	if b.InvestmentIssue != "" {
		return nil, errors.New("请恢复持仓账本后再导出收支与现金 / Restore portfolio linkage before exporting")
	}
	if scope != "month" && scope != "year" {
		return nil, errors.New("无效的导出范围 / Invalid export period")
	}
	layout := "2006-01"
	if scope == "year" {
		layout = "2006"
	}
	if !validPeriod(key, layout) {
		return nil, errors.New("无效的导出日期 / Invalid export date")
	}
	today := b.Today(now)
	stats := b.aggregate(today)
	entries := xlsx.Sheet{Name: "流水", Widths: []float64{14, 14, 18, 18, 18, 52, 24}}
	budgets := xlsx.Sheet{Name: "月度预算", Widths: []float64{16, 20, 20, 20, 16, 22}}
	summary := xlsx.Sheet{Name: "收支与现金汇总", Widths: []float64{22, 22, 22, 22, 22, 22, 22}}
	header := func(names ...string) []xlsx.Cell {
		row := make([]xlsx.Cell, len(names))
		for i, n := range names {
			row[i] = xlsx.Text(n, xlsx.StyleHeader)
		}
		return row
	}
	amount := func(v int64) xlsx.Cell { return xlsx.Number(float64(v)/100, xlsx.StyleAmount) }
	optional := func(v *int64) xlsx.Cell {
		if v == nil {
			return xlsx.Empty(xlsx.StyleAmount)
		}
		return amount(*v)
	}
	label := func(v string) xlsx.Cell { return xlsx.Text(v, xlsx.StyleText) }
	entries.Rows = append(entries.Rows, header("日期", "收支", "一级分类", "二级分类", "金额（元）", "备注", "转入持仓账户"))
	budgets.Rows = append(budgets.Rows, header("月份", "预算（元）", "已用（元）", "剩余（元）", "使用比例", "预算状态"))
	catsByID := map[string]Category{}
	for _, c := range b.Categories {
		catsByID[c.ID] = c
	}
	catPair := func(catID string) (string, string) {
		c, ok := catsByID[catID]
		if !ok {
			return catID, ""
		}
		if c.ParentID != "" {
			if p, ok := catsByID[c.ParentID]; ok {
				return p.Name, c.Name
			}
		}
		return c.Name, ""
	}
	rows := []Entry{}
	for _, e := range b.Entries {
		if e.Date <= today && strings.HasPrefix(e.Date, key) {
			rows = append(rows, e)
		}
	}
	sortEntries(rows)
	for _, e := range rows {
		kind := "支出"
		switch e.Type {
		case Income:
			kind = "收入"
		case InvestmentTransfer:
			kind = "投资转入"
		}
		primary, secondary := catPair(e.CategoryID)
		entries.Rows = append(entries.Rows, []xlsx.Cell{label(e.Date), label(kind), label(primary), label(secondary),
			amount(e.Amount), label(e.Note), label(e.PortfolioAccount)})
	}
	summary.Rows = append(summary.Rows,
		[]xlsx.Cell{xlsx.Text("期间", xlsx.StyleHeader), label(key), xlsx.Text("截至", xlsx.StyleHeader), label(today)},
		header("日期或月份", "收入（元）", "花销（元）", "净现金流（元）", "期末现金（元）", "投资转入（元）", "现金流出（元）"))
	stateLabel := func(state string) string {
		switch state {
		case "warning":
			return "接近上限（≥80%）"
		case "full":
			return "已用完（100%）"
		case "over":
			return "已超预算"
		case "zero":
			return "零预算"
		case "normal":
			return "正常"
		default:
			return "未设置"
		}
	}
	addBudget := func(month string) {
		v := b.Budget(month, stats.months[month].Expense)
		budgets.Rows = append(budgets.Rows, []xlsx.Cell{label(month), optional(v.Limit), amount(v.Used), optional(v.Remaining), xlsx.OptionalNumber(v.Ratio, xlsx.StylePercent), label(stateLabel(v.State))})
	}
	addTotals := func(key string, t *Totals, cash *int64, isTotal bool) {
		amtStyle, textStyle := xlsx.StyleAmount, xlsx.StyleText
		if isTotal {
			amtStyle, textStyle = xlsx.StyleTotalAmt, xlsx.StyleTotalText
		}
		opt := func(v *int64) xlsx.Cell {
			if v == nil {
				return xlsx.Empty(amtStyle)
			}
			return xlsx.Number(float64(*v)/100, amtStyle)
		}
		row := []xlsx.Cell{xlsx.Text(key, textStyle), xlsx.Empty(amtStyle), xlsx.Empty(amtStyle), xlsx.Empty(amtStyle), opt(cash), xlsx.Empty(amtStyle), xlsx.Empty(amtStyle)}
		if t != nil {
			row[1] = xlsx.Number(float64(t.Income)/100, amtStyle)
			row[2] = xlsx.Number(float64(t.Expense)/100, amtStyle)
			row[3] = xlsx.Number(float64(t.Net)/100, amtStyle)
			row[5] = xlsx.Number(float64(t.Investment)/100, amtStyle)
			row[6] = xlsx.Number(float64(t.Expense+t.Investment)/100, amtStyle)
		}
		summary.Rows = append(summary.Rows, row)
	}
	var points []Point
	var total Totals
	var closing *int64
	var expBreakdown, incBreakdown []CategorySummary
	if scope == "month" {
		date, _ := time.Parse(layout, key)
		points, _ = stats.dailyReport(b, key, date, today)
		total = stats.months[key]
		addBudget(key)
		for _, p := range points {
			if p.Totals != nil {
				closing = p.Cash
			}
		}
		expBreakdown = buildBreakdown(b, stats.expenses[key], total.Expense)
		incBreakdown = buildBreakdown(b, stats.incomes[key], total.Income)
	} else {
		year, _ := strconv.Atoi(key)
		points, total, closing = stats.yearReport(b, year, today)
		for _, p := range points {
			addBudget(p.Date)
		}
		expBreakdown = buildBreakdown(b, stats.yearCategoryTotals(year, today, stats.expenses), total.Expense)
		incBreakdown = buildBreakdown(b, stats.yearCategoryTotals(year, today, stats.incomes), total.Income)
	}
	for _, p := range points {
		addTotals(p.Date, p.Totals, p.Cash, false)
	}
	addTotals("期间合计", &total, closing, true)

	addBreakdownSection := func(title string, groups []CategorySummary) {
		summary.Rows = append(summary.Rows, []xlsx.Cell{}, []xlsx.Cell{xlsx.Text(title, xlsx.StyleTitle)},
			header("一级分类", "二级分类", "类型", "金额（元）", "占比"))
		if len(groups) == 0 {
			summary.Rows = append(summary.Rows, []xlsx.Cell{label("暂无数据")})
			return
		}
		kindLabel := "支出"
		if strings.Contains(title, "收入") {
			kindLabel = "收入"
		}
		for _, g := range groups {
			rootName, _ := catPair(g.CategoryID)
			summary.Rows = append(summary.Rows, []xlsx.Cell{
				xlsx.Text(rootName, xlsx.StyleTotalText), label("（一级汇总）"), label(kindLabel),
				xlsx.Number(float64(g.AmountFen)/100, xlsx.StyleTotalAmt),
				xlsx.Number(g.Ratio, xlsx.StylePercent),
			})
			for _, sub := range g.Subcategories {
				subLabel := "不细分（仅一级）"
				if sub.CategoryID != g.CategoryID {
					_, subLabel = catPair(sub.CategoryID)
				}
				summary.Rows = append(summary.Rows, []xlsx.Cell{
					label(rootName), label(subLabel), label(kindLabel),
					amount(sub.AmountFen),
					xlsx.Number(sub.Ratio, xlsx.StylePercent),
				})
			}
		}
	}
	addBreakdownSection("支出分类汇总（一级 / 二级）", expBreakdown)
	addBreakdownSection("收入分类汇总（一级 / 二级）", incBreakdown)
	return []xlsx.Sheet{entries, budgets, summary}, nil
}
