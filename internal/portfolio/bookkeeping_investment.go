package portfolio

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const bookkeepingDepositPrefix = "bookkeeping-investment:"

var errManagedByBookkeeping = errors.New("请在记账中修改或撤销投资转入 / Manage this transfer in Bookkeeping")

func BookkeepingDepositID(entryID string) string { return bookkeepingDepositPrefix + entryID }

func BookkeepingEntryID(transactionID string) string {
	id, ok := strings.CutPrefix(transactionID, bookkeepingDepositPrefix)
	if !ok {
		return ""
	}
	return id
}

type BookkeepingInvestments struct {
	Revision int64
	Accounts []string
	Deposits []Transaction
}

// BookkeepingInvestments reads the accounts and linked deposits at one revision.
func (s *Service) BookkeepingInvestments() (BookkeepingInvestments, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return BookkeepingInvestments{}, errors.New(s.loadErr)
	}
	state, err := Replay(s.ledger)
	if err != nil {
		return BookkeepingInvestments{}, err
	}
	out := BookkeepingInvestments{Revision: s.ledger.Revision, Accounts: state.Accounts}
	if len(out.Accounts) == 0 {
		out.Accounts = []string{DefaultAccountName}
	}
	for _, tx := range s.ledger.Transactions {
		if BookkeepingEntryID(tx.ID) != "" {
			out.Deposits = append(out.Deposits, tx)
		}
	}
	return out, nil
}

// ChangeBookkeepingInvestment uses the normal transaction replay and history
// update. The portfolio deposit is also the durable bookkeeping transfer.
func (s *Service) ChangeBookkeepingInvestment(action string, tx Transaction, expected int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	if expected != s.ledger.Revision {
		return errors.New("持仓账本已更新，请刷新后重试 / Portfolio changed, refresh before saving")
	}
	if BookkeepingEntryID(tx.ID) == "" {
		return errors.New("投资转入标识无效 / Invalid investment transfer ID")
	}
	if action == "delete" {
		return s.deleteTransactionLocked(tx.ID)
	}
	if tx.Type != TxDeposit || tx.Currency != "CNY" {
		return errors.New("投资转入需要人民币入金 / Investment transfers require a CNY deposit")
	}
	state, err := Replay(s.ledger)
	if err != nil {
		return err
	}
	if !slices.Contains(state.Accounts, tx.Account) && !(len(state.Accounts) == 0 && tx.Account == DefaultAccountName) {
		return errors.New("请选择有效的持仓账户 / Select a valid portfolio account")
	}
	switch action {
	case "add":
		_, err = s.applyTransactionLocked(tx)
	case "edit":
		_, err = s.editTransactionLocked(tx)
	default:
		return fmt.Errorf("未知投资转入操作 / Unknown investment transfer action: %s", action)
	}
	return err
}
