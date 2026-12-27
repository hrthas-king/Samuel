package bookkeeping

import (
	"fmt"
	"sort"
	"time"
)

type Point struct {
	Date   string  `json:"date"`
	Totals *Totals `json:"totals"`
	Cash   *int64  `json:"cashFen"`
}

type Share struct {
	Category string  `json:"categoryId"`
	Amount   int64   `json:"amountFen"`
	Ratio    float64 `json:"ratio"`
}

type SubcategorySummary struct {
	CategoryID string  `json:"categoryId"`
	AmountFen  int64   `json:"amountFen"`
	Ratio      float64 `json:"ratio"`
}

type CategorySummary struct {
	CategoryID    string               `json:"categoryId"`
	AmountFen     int64                `json:"amountFen"`
	Ratio         float64              `json:"ratio"`
	Subcategories []SubcategorySummary `json:"subcategories,omitempty"`
}

type aggregates struct {
	first        string
	days, months map[string]Totals
	expenses     map[string]map[string]int64
	incomes      map[string]map[string]int64
	// Sorted dates and cumulative movement permit O(log n) historical balances.
	dates  []string
	prefix []int64
}

func (b Book) aggregate(today string) aggregates {
	a := aggregates{
		first:    b.Opening.Date,
		days:     map[string]Totals{},
		months:   map[string]Totals{},
		expenses: map[string]map[string]int64{},
		incomes:  map[string]map[string]int64{},
	}
	if a.first == "" {
		a.first = today
	}
	for _, e := range b.Entries {
		if e.Date > today {
			continue
		}
		if e.Date < a.first {
			a.first = e.Date
		}
		m := e.Date[:7]
		d := a.days[e.Date]
		d.add(e)
		a.days[e.Date] = d
		t := a.months[m]
		t.add(e)
		a.months[m] = t
		if e.Type == InvestmentTransfer {
			continue
		}
		target := a.expenses
		if e.Type == Income {
			target = a.incomes
		}
		if target[m] == nil {
			target[m] = map[string]int64{}
		}
		target[m][e.CategoryID] += e.Amount
	}
	for d := range a.days {
		a.dates = append(a.dates, d)
	}
	sort.Strings(a.dates)
	var sum int64
	for _, d := range a.dates {
		sum += a.days[d].Net
		a.prefix = append(a.prefix, sum)
	}
	return a
}

func (a aggregates) balance(b Book, date string) *int64 {
	if b.InvestmentIssue != "" || b.Opening.Amount == nil || date < b.Opening.Date {
		return nil
	}
	n := sort.Search(len(a.dates), func(i int) bool { return a.dates[i] > date })
	cash := *b.Opening.Amount
	if n > 0 {
		cash += a.prefix[n-1]
	}
	return &cash
}

func buildBreakdown(b Book, amounts map[string]int64, total int64) []CategorySummary {
	if total <= 0 || len(amounts) == 0 {
		return []CategorySummary{}
	}
	cats := make(map[string]Category, len(b.Categories))
	for _, c := range b.Categories {
		cats[c.ID] = c
	}
	rootTotals := map[string]int64{}
	directTotals := map[string]int64{}
	childrenByRoot := map[string]map[string]int64{}
	for catID, amt := range amounts {
		if amt <= 0 {
			continue
		}
		c := cats[catID]
		rootID := catID
		if c.ParentID != "" {
			rootID = c.ParentID
			if childrenByRoot[rootID] == nil {
				childrenByRoot[rootID] = map[string]int64{}
			}
			childrenByRoot[rootID][catID] += amt
		} else {
			directTotals[rootID] += amt
		}
		rootTotals[rootID] += amt
	}
	out := make([]CategorySummary, 0, len(rootTotals))
	for rootID, rootAmt := range rootTotals {
		var subs []SubcategorySummary
		if kids := childrenByRoot[rootID]; len(kids) > 0 {
			subs = make([]SubcategorySummary, 0, len(kids)+1)
			for subID, subAmt := range kids {
				subs = append(subs, SubcategorySummary{
					CategoryID: subID,
					AmountFen:  subAmt,
					Ratio:      float64(subAmt) / float64(total),
				})
			}
			if direct := directTotals[rootID]; direct > 0 {
				subs = append(subs, SubcategorySummary{
					CategoryID: rootID,
					AmountFen:  direct,
					Ratio:      float64(direct) / float64(total),
				})
			}
			sort.Slice(subs, func(i, j int) bool {
				if subs[i].AmountFen == subs[j].AmountFen {
					return subs[i].CategoryID < subs[j].CategoryID
				}
				return subs[i].AmountFen > subs[j].AmountFen
			})
		}
		out = append(out, CategorySummary{
			CategoryID:    rootID,
			AmountFen:     rootAmt,
			Ratio:         float64(rootAmt) / float64(total),
			Subcategories: subs,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AmountFen == out[j].AmountFen {
			return out[i].CategoryID < out[j].CategoryID
		}
		return out[i].AmountFen > out[j].AmountFen
	})
	return out
}

func (a aggregates) dailyReport(b Book, key string, start time.Time, today string) ([]Point, []Share) {
	days := []Point{}
	for d := start; d.Month() == start.Month(); d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		p := Point{Date: date}
		if date >= a.first && date <= today {
			t := a.days[date]
			p.Totals = &t
			p.Cash = a.balance(b, date)
		}
		days = append(days, p)
	}
	shares := []Share{}
	for id, amount := range a.expenses[key] {
		shares = append(shares, Share{id, amount, float64(amount) / float64(a.months[key].Expense)})
	}
	sort.Slice(shares, func(i, j int) bool {
		if shares[i].Amount == shares[j].Amount {
			return shares[i].Category < shares[j].Category
		}
		return shares[i].Amount > shares[j].Amount
	})
	return days, shares
}

func (a aggregates) yearReport(b Book, year int, today string) ([]Point, Totals, *int64) {
	months := make([]Point, 0, 12)
	var annual Totals
	var closing *int64
	for m := 1; m <= 12; m++ {
		key := fmt.Sprintf("%04d-%02d", year, m)
		p := Point{Date: key}
		if key >= a.first[:7] && key <= today[:7] {
			t := a.months[key]
			p.Totals = &t
			end := time.Date(year, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			p.Cash = a.balance(b, min(end, today))
			closing = p.Cash
			annual.Income += t.Income
			annual.Expense += t.Expense
			annual.Investment += t.Investment
			annual.Net += t.Net
		}
		months = append(months, p)
	}
	return months, annual, closing
}

func (a aggregates) yearCategoryTotals(year int, today string, byMonth map[string]map[string]int64) map[string]int64 {
	combined := map[string]int64{}
	for m := 1; m <= 12; m++ {
		key := fmt.Sprintf("%04d-%02d", year, m)
		if key < a.first[:7] || key > today[:7] {
			continue
		}
		for catID, amt := range byMonth[key] {
			combined[catID] += amt
		}
	}
	return combined
}
