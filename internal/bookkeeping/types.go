// Package bookkeeping implements Samuel's independent, single-currency household ledger.
package bookkeeping

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hrthas-king/Samuel/internal/bjtime"
)

const (
	SchemaVersion = 1
	// Bound all displayed totals to 15 significant cents so spreadsheets can round-trip them.
	MaxFen             int64 = 999_999_999_999_999
	Income                   = "income"
	Expense                  = "expense"
	InvestmentTransfer       = "investment_transfer"
)

type Opening struct {
	Date   string `json:"date"`
	Amount *int64 `json:"amountFen"`
}
type Category struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	English  string `json:"english,omitempty"`
	ParentID string `json:"parentId,omitempty"`
	BuiltIn  bool   `json:"builtIn"`
	Archived bool   `json:"archived"`
}
type Entry struct {
	ID               string `json:"id"`
	Date             string `json:"date"`
	Type             string `json:"type"`
	Amount           int64  `json:"amountFen"`
	CategoryID       string `json:"categoryId"`
	Note             string `json:"note"`
	PortfolioAccount string `json:"portfolioAccount,omitempty"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}
type Book struct {
	Version           int              `json:"schemaVersion"`
	Revision          int64            `json:"revision"`
	Currency          string           `json:"currency"`
	Zone              string           `json:"timeZone"`
	Opening           Opening          `json:"opening"`
	Categories        []Category       `json:"categories"`
	Entries           []Entry          `json:"entries"`
	Budgets           map[string]int64 `json:"budgets"`
	PortfolioRevision *int64           `json:"-"`
	PortfolioAccounts []string         `json:"-"`
	InvestmentIssue   string           `json:"-"`
}

func defaultCategories() []Category {
	return []Category{
		// Primary income categories
		{ID: "salary", Type: Income, Name: "工资", English: "Salary", BuiltIn: true},
		{ID: "other-income", Type: Income, Name: "其他收入", English: "Other income", BuiltIn: true},
		// Secondary income categories
		{ID: "salary-base", Type: Income, ParentID: "salary", Name: "基本工资", English: "Base salary", BuiltIn: true},
		{ID: "salary-bonus", Type: Income, ParentID: "salary", Name: "奖金绩效", English: "Bonus", BuiltIn: true},
		{ID: "salary-side", Type: Income, ParentID: "salary", Name: "兼职副业", English: "Side gig", BuiltIn: true},
		{ID: "income-invest", Type: Income, ParentID: "other-income", Name: "理财分红", English: "Investment / Dividend", BuiltIn: true},
		{ID: "income-refund", Type: Income, ParentID: "other-income", Name: "退款报销", English: "Refund / Reimbursement", BuiltIn: true},
		{ID: "income-gift", Type: Income, ParentID: "other-income", Name: "红包礼金", English: "Gift / Transfer", BuiltIn: true},

		// Primary expense categories
		{ID: "food", Type: Expense, Name: "餐饮", English: "Food", BuiltIn: true},
		{ID: "transport", Type: Expense, Name: "交通", English: "Transport", BuiltIn: true},
		{ID: "housing", Type: Expense, Name: "住房", English: "Housing", BuiltIn: true},
		{ID: "shopping", Type: Expense, Name: "购物", English: "Shopping", BuiltIn: true},
		{ID: "health", Type: Expense, Name: "医疗", English: "Health", BuiltIn: true},
		{ID: "other-expense", Type: Expense, Name: "其他支出", English: "Other expense", BuiltIn: true},
		// Secondary expense categories
		{ID: "food-meals", Type: Expense, ParentID: "food", Name: "正餐外卖", English: "Meals & takeout", BuiltIn: true},
		{ID: "food-drinks", Type: Expense, ParentID: "food", Name: "咖啡饮品", English: "Coffee & drinks", BuiltIn: true},
		{ID: "food-grocery", Type: Expense, ParentID: "food", Name: "生鲜买菜", English: "Groceries", BuiltIn: true},
		{ID: "food-snacks", Type: Expense, ParentID: "food", Name: "零食水果", English: "Snacks & fruit", BuiltIn: true},
		{ID: "transport-transit", Type: Expense, ParentID: "transport", Name: "公交地铁", English: "Public transit", BuiltIn: true},
		{ID: "transport-taxi", Type: Expense, ParentID: "transport", Name: "打车网约", English: "Taxi / Rideshare", BuiltIn: true},
		{ID: "transport-fuel", Type: Expense, ParentID: "transport", Name: "油费充电", English: "Fuel & charging", BuiltIn: true},
		{ID: "transport-travel", Type: Expense, ParentID: "transport", Name: "机票高铁", English: "Flights & rail", BuiltIn: true},
		{ID: "housing-rent", Type: Expense, ParentID: "housing", Name: "房租房贷", English: "Rent & mortgage", BuiltIn: true},
		{ID: "housing-utils", Type: Expense, ParentID: "housing", Name: "水电燃气", English: "Utilities", BuiltIn: true},
		{ID: "housing-property", Type: Expense, ParentID: "housing", Name: "物业宽带", English: "Property & internet", BuiltIn: true},
		{ID: "shopping-daily", Type: Expense, ParentID: "shopping", Name: "日用百货", English: "Daily essentials", BuiltIn: true},
		{ID: "shopping-apparel", Type: Expense, ParentID: "shopping", Name: "服饰鞋包", English: "Apparel", BuiltIn: true},
		{ID: "shopping-digital", Type: Expense, ParentID: "shopping", Name: "数码家电", English: "Electronics", BuiltIn: true},
		{ID: "health-clinic", Type: Expense, ParentID: "health", Name: "看病挂号", English: "Clinic & visit", BuiltIn: true},
		{ID: "health-medicine", Type: Expense, ParentID: "health", Name: "买药保健", English: "Medicine & care", BuiltIn: true},
		{ID: "other-entertainment", Type: Expense, ParentID: "other-expense", Name: "娱乐影音", English: "Entertainment", BuiltIn: true},
		{ID: "other-social", Type: Expense, ParentID: "other-expense", Name: "人情社交", English: "Social & gifts", BuiltIn: true},
		{ID: "other-edu", Type: Expense, ParentID: "other-expense", Name: "学习订阅", English: "Learning & subscriptions", BuiltIn: true},
	}
}

func (b *Book) ensureDefaultCategories() {
	haveID := make(map[string]bool, len(b.Categories))
	haveKey := make(map[string]bool, len(b.Categories))
	for _, c := range b.Categories {
		haveID[c.ID] = true
		haveKey[c.Type+"|"+c.ParentID+"|"+strings.ToLower(strings.TrimSpace(c.Name))] = true
	}
	for _, def := range defaultCategories() {
		key := def.Type + "|" + def.ParentID + "|" + strings.ToLower(strings.TrimSpace(def.Name))
		if haveID[def.ID] || haveKey[key] {
			continue
		}
		if def.ParentID != "" && !haveID[def.ParentID] {
			continue
		}
		b.Categories = append(b.Categories, def)
		haveID[def.ID] = true
		haveKey[key] = true
	}
}

func New(zone string) (Book, error) {
	if zone == "" {
		zone = bjtime.ZoneName
	}
	if _, err := bjtime.LoadLocation(zone); err != nil {
		return Book{}, err
	}
	return Book{Version: SchemaVersion, Currency: "CNY", Zone: zone, Categories: defaultCategories(), Entries: []Entry{}, Budgets: map[string]int64{}}, nil
}

func validPeriod(value, layout string) bool {
	t, err := time.Parse(layout, value)
	return err == nil && t.Year() >= 1 && t.Format(layout) == value
}
func validType(t string) bool { return t == Income || t == Expense }
func validID(id string) bool  { return id != "" && id == strings.TrimSpace(id) && len(id) <= 96 }
func (b Book) Today(now time.Time) string {
	loc, err := bjtime.LoadLocation(b.Zone)
	if err != nil || loc == nil {
		loc = bjtime.Location()
	}
	return now.In(loc).Format(time.DateOnly)
}
func (b Book) Validate() error {
	if b.Version != SchemaVersion {
		return fmt.Errorf("不支持的记账文件版本 / Unsupported ledger version: %d", b.Version)
	}
	if b.Currency != "CNY" || b.Zone == "" || b.Revision < 0 || b.Entries == nil || b.Categories == nil || b.Budgets == nil {
		return errors.New("账本结构不完整 / Incomplete bookkeeping file")
	}
	if _, err := bjtime.LoadLocation(b.Zone); err != nil {
		return err
	}
	if b.Opening.Date != "" && !validPeriod(b.Opening.Date, time.DateOnly) {
		return errors.New("期初日期无效 / Invalid opening date")
	}
	var opening int64
	if b.Opening.Amount != nil {
		opening = *b.Opening.Amount
		if b.Opening.Date == "" || opening < -MaxFen || opening > MaxFen {
			return errors.New("期初金额或日期无效 / Invalid opening balance or date")
		}
	}
	cats := make(map[string]Category, len(b.Categories))
	names := make(map[string]bool, len(b.Categories))
	for _, c := range b.Categories {
		key := c.Type + "|" + c.ParentID + "|" + strings.ToLower(strings.TrimSpace(c.Name))
		_, exists := cats[c.ID]
		if exists || !validID(c.ID) || !validType(c.Type) || strings.TrimSpace(c.Name) == "" || utf8.RuneCountInString(c.Name) > 60 || names[key] {
			return errors.New("分类名称或标识重复或无效 / Invalid or duplicate category")
		}
		if c.ParentID != "" && !validID(c.ParentID) {
			return errors.New("上级分类无效 / Invalid parent category")
		}
		cats[c.ID] = c
		names[key] = true
	}
	for _, c := range b.Categories {
		if c.ParentID == "" {
			continue
		}
		parent, ok := cats[c.ParentID]
		if !ok || parent.Type != c.Type || parent.ParentID != "" {
			return errors.New("二级分类须归属于同类型的一级分类 / Secondary category requires a same-type primary parent")
		}
	}
	var income, expense int64
	ids := make(map[string]bool, len(b.Entries))
	for _, e := range b.Entries {
		c, ok := cats[e.CategoryID]
		validCategory := ok && c.Type == e.Type && e.PortfolioAccount == ""
		if e.Type == InvestmentTransfer {
			validCategory = e.CategoryID == "" && strings.TrimSpace(e.PortfolioAccount) != ""
		}
		if !validCategory || !validID(e.ID) || ids[e.ID] || !validPeriod(e.Date, time.DateOnly) ||
			e.Amount <= 0 || e.Amount > MaxFen || utf8.RuneCountInString(e.Note) > 500 {
			return errors.New("日期、金额或分类无效 / Invalid entry date, amount or category")
		}
		if b.Opening.Amount != nil && e.Date < b.Opening.Date {
			return errors.New("请先前移期初日期并核对期初余额 / Move the opening date back and confirm its balance first")
		}
		if _, err := time.Parse(time.RFC3339Nano, e.CreatedAt); err != nil {
			return err
		}
		if _, err := time.Parse(time.RFC3339Nano, e.UpdatedAt); err != nil {
			return err
		}
		ids[e.ID] = true
		if e.Type == Income {
			income += e.Amount
		} else {
			expense += e.Amount
		}
		if income > MaxFen || expense > MaxFen {
			return errors.New("累计金额超出精确范围 / Total exceeds the supported range")
		}
	}
	if opening+income > MaxFen || opening-expense < -MaxFen {
		return errors.New("现金超出精确范围 / Cash exceeds the supported range")
	}
	for month, limit := range b.Budgets {
		if !validPeriod(month, "2006-01") || limit < 0 || limit > MaxFen {
			return errors.New("预算无效 / Invalid monthly budget")
		}
	}
	return nil
}
