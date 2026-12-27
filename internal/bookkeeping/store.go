package bookkeeping

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/localfile"
	"github.com/hrthas-king/Samuel/internal/portfolio"
)

// Path returns bookkeeping.json adjacent to config.Path(), honoring SAMUEL_CONFIG and PULSEBAR_CONFIG.
func Path() string { return filepath.Join(filepath.Dir(config.Path()), "bookkeeping.json") }

// Store manages atomic, serialized persistence for bookkeeping.json.
type Store struct {
	Path      string
	Portfolio *portfolio.Service
}

func (s Store) Read(zone string) (Book, error) {
	b, err := s.readHousehold(zone)
	if err != nil {
		return Book{}, err
	}
	return s.withInvestments(b), nil
}

func (s Store) readHousehold(zone string) (Book, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return New(zone)
	}
	if err != nil {
		return Book{}, err
	}
	var b Book
	if err = json.Unmarshal(data, &b); err == nil {
		err = b.Validate()
	}
	if err != nil {
		return Book{}, fmt.Errorf("无法读取记账文件，已保留原件 / Ledger preserved (%s): %w", s.Path, err)
	}
	for _, entry := range b.Entries {
		if entry.Type == InvestmentTransfer {
			return Book{}, errors.New("投资转入应保存在持仓账本，已保留原件 / Unexpected investment transfer in household file")
		}
	}
	b.ensureDefaultCategories()
	return b, nil
}

// Change validates an expected-revision mutation under an exclusive lock and atomically persists it.
// The first household save creates bookkeeping.json. Linked transfers are stored with their deposits.
func (s Store) Change(action, zone string, m Mutation, now time.Time) (Book, error) {
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Book{}, err
	}
	unlock, err := lockDirectory(dir)
	if err != nil {
		return Book{}, err
	}
	defer unlock()

	household, err := s.readHousehold(zone)
	if err != nil {
		return Book{}, err
	}
	b := s.withInvestments(household)
	previous := b.entry(m.ID)
	if action == "add" && previous.ID != "" && m.matches(previous) && m.matchesOpening(b.Opening) {
		return b, nil
	}
	if m.Expected == nil || *m.Expected != b.Revision {
		return Book{}, errors.New("账本已更新，请刷新后重试 / Ledger changed, refresh before saving")
	}
	if (action == "add" || action == "edit" || action == "delete") &&
		(previous.Type == InvestmentTransfer || m.Type == InvestmentTransfer) {
		return s.changeInvestment(household, b, action, m, previous, now)
	}
	if err = b.apply(action, m, now); err != nil {
		return Book{}, err
	}
	if err = b.Validate(); err != nil {
		return Book{}, err
	}
	b.Revision++
	stored := b
	stored.Entries = slices.DeleteFunc(slices.Clone(b.Entries), func(e Entry) bool { return e.Type == InvestmentTransfer })
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return Book{}, err
	}
	if err = localfile.Write(s.Path, "bookkeeping-*.tmp", append(data, '\n'), 0700, 0600); err != nil {
		return Book{}, err
	}
	if b.InvestmentIssue != "" {
		return s.withInvestments(stored), nil
	}
	return b, nil
}
