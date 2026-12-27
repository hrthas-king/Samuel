package bookkeeping

import (
	"errors"
	"math/big"
	"slices"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/portfolio"
)

func (b Book) entry(id string) Entry {
	for _, e := range b.Entries {
		if e.ID == id {
			return e
		}
	}
	return Entry{}
}

func (s Store) withInvestments(household Book) Book {
	if s.Portfolio == nil {
		return household
	}
	household.PortfolioRevision = nil
	household.PortfolioAccounts = nil
	household.InvestmentIssue = ""
	state, err := s.Portfolio.BookkeepingInvestments()
	if err != nil {
		household.InvestmentIssue = err.Error()
		return household
	}
	b := household
	b.Entries = slices.Clone(household.Entries)
	for _, tx := range state.Deposits {
		e, err := projectInvestment(tx)
		if err != nil {
			household.InvestmentIssue = err.Error()
			return household
		}
		b.Entries = append(b.Entries, e)
	}
	if err := b.Validate(); err != nil {
		household.InvestmentIssue = err.Error()
		return household
	}
	b.PortfolioRevision = &state.Revision
	b.PortfolioAccounts = state.Accounts
	return b
}

func projectInvestment(tx portfolio.Transaction) (Entry, error) {
	occurred, dateErr := portfolio.ParseTimeFlexible(tx.OccurredAt)
	created, createErr := portfolio.ParseTimeFlexible(tx.RecordedAt)
	updated := created
	var updateErr error
	if tx.CorrectedAt != "" {
		updated, updateErr = portfolio.ParseTimeFlexible(tx.CorrectedAt)
	}
	amount, amountErr := portfolio.ParseDecimal(tx.Amount)
	if dateErr != nil || createErr != nil || updateErr != nil || amountErr != nil || tx.Type != portfolio.TxDeposit || tx.Currency != "CNY" {
		return Entry{}, errors.New("持仓中的投资转入记录无效 / Invalid linked deposit")
	}
	fen := new(big.Rat).Mul(amount, big.NewRat(100, 1))
	if !fen.IsInt() || !fen.Num().IsInt64() || fen.Sign() <= 0 || fen.Num().Int64() > MaxFen {
		return Entry{}, errors.New("投资转入金额必须精确到分 / Investment transfers require exact CNY cents")
	}
	return Entry{
		ID: portfolio.BookkeepingEntryID(tx.ID), Date: occurred.Format(time.DateOnly), Type: InvestmentTransfer,
		Amount: fen.Num().Int64(), Note: tx.Note, PortfolioAccount: tx.Account,
		CreatedAt: created.UTC().Format(time.RFC3339Nano), UpdatedAt: updated.UTC().Format(time.RFC3339Nano),
	}, nil
}

func (s Store) changeInvestment(household, view Book, action string, mutation Mutation, previous Entry, now time.Time) (Book, error) {
	if s.Portfolio == nil || view.PortfolioRevision == nil {
		return Book{}, errors.New("持仓账本不可用，请先恢复后再记投资转入 / Restore the portfolio ledger before recording transfers")
	}
	if mutation.ExpectedPortfolio == nil || *mutation.ExpectedPortfolio != *view.PortfolioRevision {
		return Book{}, errors.New("持仓账本已更新，请刷新后重试 / Portfolio changed, refresh before saving")
	}
	if action == "edit" && (previous.Type != InvestmentTransfer || mutation.Type != InvestmentTransfer) {
		return Book{}, errors.New("投资转入与普通流水的类型分别保存 / Investment transfers keep their entry type")
	}
	if mutation.OpeningDate != "" || mutation.OpeningAmount != nil {
		return Book{}, errors.New("请先在记账设置中调整期初，再保存早于期初的投资转入 / Update the opening balance separately before saving this transfer")
	}
	if err := view.apply(action, mutation, now); err != nil {
		return Book{}, err
	}
	if err := view.Validate(); err != nil {
		return Book{}, err
	}
	tx := portfolio.Transaction{ID: portfolio.BookkeepingDepositID(mutation.ID), Type: portfolio.TxDeposit, Currency: "CNY"}
	if action != "delete" {
		entry := view.entry(mutation.ID)
		tx.Account = entry.PortfolioAccount
		tx.Note = entry.Note
		tx.Amount = portfolio.FormatFixed(big.NewRat(entry.Amount, 100), 2)
		if entry.Date != previous.Date {
			loc, err := bjtime.LoadLocation(view.Zone)
			if err != nil || loc == nil {
				loc = bjtime.Location()
			}
			at, _ := time.ParseInLocation(time.DateOnly, entry.Date, loc)
			if entry.Date == view.Today(now) {
				at = now
			}
			tx.OccurredAt = at.In(loc).Format(time.RFC3339)
		}
	}
	if err := s.Portfolio.ChangeBookkeepingInvestment(action, tx, *view.PortfolioRevision); err != nil {
		return Book{}, err
	}
	return s.withInvestments(household), nil
}
