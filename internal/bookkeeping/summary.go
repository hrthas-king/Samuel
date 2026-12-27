package bookkeeping

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type Totals struct {
	Income     int64 `json:"incomeFen"`
	Expense    int64 `json:"expenseFen"`
	Investment int64 `json:"investmentFen"`
	Net        int64 `json:"netFen"`
}

func (t *Totals) add(e Entry) {
	switch e.Type {
	case Income:
		t.Income += e.Amount
	case InvestmentTransfer:
		t.Investment += e.Amount
	case Expense:
		t.Expense += e.Amount
	}
	t.Net = t.Income - t.Expense - t.Investment
}

type Budget struct {
	Limit     *int64   `json:"limitFen"`
	Used      int64    `json:"usedFen"`
	Remaining *int64   `json:"remainingFen"`
	Ratio     *float64 `json:"ratio"`
	State     string   `json:"state"`
}

func (b Book) Budget(month string, used int64) Budget {
	v := Budget{Used: used, State: "unset"}
	limit, ok := b.Budgets[month]
	if !ok {
		return v
	}
	remaining := limit - used
	v.Limit = &limit
	v.Remaining = &remaining
	switch {
	case used > limit:
		v.State = "over"
	case limit == 0:
		v.State = "zero"
	case used == limit:
		v.State = "full"
	case used*100 >= limit*80:
		v.State = "warning"
	default:
		v.State = "normal"
	}
	if limit > 0 {
		r := float64(used) / float64(limit)
		v.Ratio = &r
	}
	return v
}

type Query struct {
	Zone     string `json:"timeZone"`
	Month    string `json:"month"`
	Year     int    `json:"year"`
	Type     string `json:"type"`
	Category string `json:"categoryId"`
	Search   string `json:"search"`
	Offset   int    `json:"offset"`
}

const PageSize = 75

type Snapshot struct {
	Revision               int64             `json:"revision"`
	Zone                   string            `json:"timeZone"`
	Today                  string            `json:"today"`
	Month                  string            `json:"month"`
	Year                   int               `json:"year"`
	Opening                Opening           `json:"opening"`
	Cash                   *int64            `json:"cashFen"`
	Categories             []Category        `json:"categories"`
	Monthly                Totals            `json:"monthly"`
	Budget                 Budget            `json:"budget"`
	HasPreviousBudget      bool              `json:"hasPreviousBudget"`
	Entries                []Entry           `json:"entries"`
	DayTotals              map[string]Totals `json:"dayTotals"`
	Count                  int               `json:"count"`
	Offset                 int               `json:"offset"`
	PageSize               int               `json:"pageSize"`
	Days                   []Point           `json:"days"`
	Shares                 []Share           `json:"shares"`
	ExpenseBreakdown       []CategorySummary `json:"expenseBreakdown"`
	IncomeBreakdown        []CategorySummary `json:"incomeBreakdown"`
	Months                 []Point           `json:"months"`
	Annual                 Totals            `json:"annual"`
	AnnualExpenseBreakdown []CategorySummary `json:"annualExpenseBreakdown"`
	AnnualIncomeBreakdown  []CategorySummary `json:"annualIncomeBreakdown"`
	YearCash               *int64            `json:"yearCashFen"`
	PortfolioRevision      *int64            `json:"portfolioRevision,omitempty"`
	PortfolioAccounts      []string          `json:"portfolioAccounts,omitempty"`
	InvestmentIssue        string            `json:"investmentIssue,omitempty"`
}

func sortEntries(rows []Entry) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt > b.CreatedAt
		}
		return a.ID > b.ID
	})
}
func (b Book) Snapshot(q Query, now time.Time) (Snapshot, error) {
	today := b.Today(now)
	if q.Month == "" {
		q.Month = today[:7]
	}
	month, err := time.Parse("2006-01", q.Month)
	if err != nil || !validPeriod(q.Month, "2006-01") {
		return Snapshot{}, errors.New("月份无效 / Invalid month")
	}
	if q.Year == 0 {
		q.Year = month.Year()
	}
	if q.Year < 1 || q.Year > 9999 || (q.Type != "" && q.Type != InvestmentTransfer && !validType(q.Type)) {
		return Snapshot{}, errors.New("查询条件无效 / Invalid query")
	}
	x := Snapshot{Revision: b.Revision, Zone: b.Zone, Today: today, Month: q.Month, Year: q.Year, Opening: b.Opening, Categories: b.Categories,
		DayTotals: map[string]Totals{}, PageSize: PageSize, PortfolioRevision: b.PortfolioRevision,
		PortfolioAccounts: b.PortfolioAccounts, InvestmentIssue: b.InvestmentIssue}
	stats := b.aggregate(today)
	x.Monthly = stats.months[q.Month]
	x.Budget = b.Budget(q.Month, x.Monthly.Expense)
	_, x.HasPreviousBudget = b.Budgets[month.AddDate(0, -1, 0).Format("2006-01")]
	x.Days, x.Shares = stats.dailyReport(b, q.Month, month, today)
	x.ExpenseBreakdown = buildBreakdown(b, stats.expenses[q.Month], x.Monthly.Expense)
	x.IncomeBreakdown = buildBreakdown(b, stats.incomes[q.Month], x.Monthly.Income)
	x.Months, x.Annual, x.YearCash = stats.yearReport(b, q.Year, today)
	x.AnnualExpenseBreakdown = buildBreakdown(b, stats.yearCategoryTotals(q.Year, today, stats.expenses), x.Annual.Expense)
	x.AnnualIncomeBreakdown = buildBreakdown(b, stats.yearCategoryTotals(q.Year, today, stats.incomes), x.Annual.Income)
	x.Cash = stats.balance(b, today)

	catsByID := make(map[string]Category, len(b.Categories))
	for _, c := range b.Categories {
		catsByID[c.ID] = c
	}
	names := map[string]string{}
	for _, c := range b.Categories {
		text := c.Name + " " + c.English
		if c.ParentID != "" {
			if p, ok := catsByID[c.ParentID]; ok {
				text += " " + p.Name + " " + p.English
			}
		}
		names[c.ID] = strings.ToLower(text)
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	rows := []Entry{}
	for _, e := range b.Entries {
		catOK := q.Category == "" || e.CategoryID == q.Category || catsByID[e.CategoryID].ParentID == q.Category
		if e.Date[:7] != q.Month || e.Date > today || (q.Type != "" && e.Type != q.Type) || !catOK {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(e.Note+" "+e.PortfolioAccount)+" "+names[e.CategoryID], search) {
			continue
		}
		t := x.DayTotals[e.Date]
		t.add(e)
		x.DayTotals[e.Date] = t
		rows = append(rows, e)
	}
	sortEntries(rows)
	x.Count = len(rows)
	offset := max(0, q.Offset) / PageSize * PageSize
	if offset >= len(rows) {
		offset = max(0, len(rows)-1) / PageSize * PageSize
	}
	x.Offset = offset
	x.Entries = rows[offset:min(offset+PageSize, len(rows))]
	return x, nil
}
