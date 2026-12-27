package bookkeeping

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Mutation struct {
	Expected          *int64 `json:"expectedRevision"`
	ExpectedPortfolio *int64 `json:"expectedPortfolioRevision,omitempty"`
	PortfolioAccount  string `json:"portfolioAccount,omitempty"`
	ID                string `json:"id"`
	Date              string `json:"date"`
	Type              string `json:"type"`
	Amount            *int64 `json:"amountFen"`
	Category          string `json:"categoryId"`
	Note              string `json:"note"`
	Name              string `json:"name"`
	ParentID          string `json:"parentId,omitempty"`
	Month             string `json:"month"`
	OpeningDate       string `json:"openingDate,omitempty"`
	OpeningAmount     *int64 `json:"openingAmountFen,omitempty"`
}

func (m Mutation) matches(e Entry) bool {
	return m.Date == e.Date && m.Type == e.Type && m.Amount != nil && *m.Amount == e.Amount &&
		m.Category == e.CategoryID && strings.TrimSpace(m.Note) == e.Note &&
		strings.TrimSpace(m.PortfolioAccount) == e.PortfolioAccount
}

func (m Mutation) matchesOpening(open Opening) bool {
	if m.OpeningDate == "" && m.OpeningAmount == nil {
		return true
	}
	if open.Amount == nil || m.OpeningAmount == nil {
		return false
	}
	return m.OpeningDate == open.Date && *m.OpeningAmount == *open.Amount
}

func (b *Book) apply(action string, m Mutation, now time.Time) error {
	today := b.Today(now)
	switch action {
	case "add", "edit", "delete":
		if (action == "add" || action == "edit") && (m.OpeningDate != "" || m.OpeningAmount != nil) {
			if !validPeriod(m.OpeningDate, time.DateOnly) || m.OpeningDate > today || m.OpeningAmount == nil {
				return errors.New("前移期初时须同时提供有效基准日与期初余额 / Shifting opening date requires valid date and balance")
			}
			if m.Date != "" && m.OpeningDate > m.Date {
				return errors.New("前移后的期初日期不能晚于流水日期 / Shifted opening date must not be after entry date")
			}
			b.Opening = Opening{Date: m.OpeningDate, Amount: m.OpeningAmount}
		}
		return b.changeEntry(action, m, now, today)
	case "opening":
		if !validPeriod(m.Date, time.DateOnly) || m.Date > today {
			return errors.New("期初日期必须有效且不晚于今天 / Invalid or future opening date")
		}
		b.Opening = Opening{Date: m.Date, Amount: m.Amount}
	case "budget", "copy_budget":
		if !validPeriod(m.Month, "2006-01") {
			return errors.New("预算月份无效 / Invalid budget month")
		}
		if action == "copy_budget" {
			t, _ := time.Parse("2006-01", m.Month)
			limit, ok := b.Budgets[t.AddDate(0, -1, 0).Format("2006-01")]
			if !ok {
				return errors.New("上月未设置预算 / No budget for the previous month")
			}
			b.Budgets[m.Month] = limit
		} else if m.Amount == nil {
			delete(b.Budgets, m.Month)
		} else {
			b.Budgets[m.Month] = *m.Amount
		}
	case "add_category":
		if m.ParentID != "" {
			var found *Category
			for i := range b.Categories {
				if b.Categories[i].ID == m.ParentID {
					found = &b.Categories[i]
					break
				}
			}
			if found == nil || found.Archived || found.Type != m.Type || found.ParentID != "" {
				return errors.New("所选上级分类不可用 / Selected parent category is unavailable")
			}
		}
		b.Categories = append(b.Categories, Category{ID: m.ID, Type: m.Type, ParentID: m.ParentID, Name: strings.TrimSpace(m.Name)})
	case "rename_category", "archive_category":
		for i := range b.Categories {
			c := &b.Categories[i]
			if c.ID != m.ID {
				continue
			}
			if c.BuiltIn {
				return errors.New("内置分类仅供使用 / Built-in categories are fixed")
			}
			if action == "archive_category" {
				c.Archived = true
				for j := range b.Categories {
					if b.Categories[j].ParentID == c.ID && !b.Categories[j].BuiltIn {
						b.Categories[j].Archived = true
					}
				}
			} else {
				c.Name = strings.TrimSpace(m.Name)
			}
			return nil
		}
		return errors.New("分类不存在 / Category not found")
	default:
		return fmt.Errorf("未知记账操作 / Unknown booking action: %s", action)
	}
	return nil
}
func (b *Book) changeEntry(action string, m Mutation, now time.Time, today string) error {
	index := -1
	for i := range b.Entries {
		if b.Entries[i].ID == m.ID {
			index = i
			break
		}
	}
	if action == "add" && index >= 0 {
		return errors.New("流水编号已存在 / Entry ID already exists")
	}
	if action != "add" && index < 0 {
		return errors.New("流水不存在 / Entry no longer exists")
	}
	if action == "delete" {
		b.Entries = append(b.Entries[:index], b.Entries[index+1:]...)
		return nil
	}
	if m.Amount == nil || !validPeriod(m.Date, time.DateOnly) || m.Date > today {
		return errors.New("请填写有效金额及实际发生日期 / Enter an amount and a valid date through today")
	}
	cats := make(map[string]Category, len(b.Categories))
	for _, c := range b.Categories {
		cats[c.ID] = c
	}
	if c, ok := cats[m.Category]; ok {
		archived := c.Archived || (c.ParentID != "" && cats[c.ParentID].Archived)
		if archived && (index < 0 || b.Entries[index].CategoryID != c.ID) {
			return errors.New("该分类已归档 / Category has been archived")
		}
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	e := Entry{ID: m.ID, Date: m.Date, Type: m.Type, Amount: *m.Amount, CategoryID: m.Category, Note: strings.TrimSpace(m.Note), PortfolioAccount: strings.TrimSpace(m.PortfolioAccount), CreatedAt: stamp, UpdatedAt: stamp}
	if index < 0 {
		b.Entries = append(b.Entries, e)
	} else {
		e.CreatedAt = b.Entries[index].CreatedAt
		b.Entries[index] = e
	}
	return nil
}
