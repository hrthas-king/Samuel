package portfolio

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/localfile"
)

const DefaultAccountName = "默认账户"

func LedgerPath() string {
	return filepath.Join(filepath.Dir(config.Path()), "portfolio.json")
}

func EmptyLedger() Ledger {
	return Ledger{
		Version:      LedgerVersion,
		BaseCurrency: "CNY",
		Opening: OpeningState{
			NetInvestedKnown: true,
			NetInvestedCNY:   "0",
			Cash:             []OpeningCash{},
			Positions:        []OpeningPosition{},
		},
		Transactions: []Transaction{},
	}
}

func ParseTimeFlexible(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("时间不能为空")
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05 -07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04 -07:00",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if strings.Contains(layout, "-07:00") || layout == time.RFC3339 || layout == time.RFC3339Nano {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
		} else {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("无效的日期时间格式: %q", raw)
}

func FormatSortableTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05 -07:00")
}

func FormatSortableTimeStr(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	t, err := ParseTimeFlexible(raw)
	if err != nil {
		return raw
	}
	return FormatSortableTime(t)
}

func cloneLedger(src Ledger) Ledger {
	dst := src
	dst.Opening.Cash = append([]OpeningCash(nil), src.Opening.Cash...)
	dst.Opening.Positions = append([]OpeningPosition(nil), src.Opening.Positions...)
	dst.Transactions = append([]Transaction(nil), src.Transactions...)
	dst.Audits = append([]AuditRecord(nil), src.Audits...)
	dst.ImportBatches = append([]string(nil), src.ImportBatches...)
	return dst
}

func LoadLedgerFrom(path string) (Ledger, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return EmptyLedger(), nil
		}
		return EmptyLedger(), fmt.Errorf("读取持仓账本失败: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return EmptyLedger(), fmt.Errorf("持仓账本文件为空或已损坏 (%s)，已保留原文件", path)
	}
	var ledger Ledger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return EmptyLedger(), fmt.Errorf("持仓账本格式损坏 (%s)，已保留原文件: %w", path, err)
	}
	if ledger.Version <= 0 {
		ledger.Version = LedgerVersion
	}
	if ledger.BaseCurrency == "" {
		ledger.BaseCurrency = "CNY"
	}
	if _, err := Replay(ledger); err != nil {
		return EmptyLedger(), fmt.Errorf("持仓账本校验失败 (%s)，已保留原文件: %w", path, err)
	}
	return ledger, nil
}

func SaveLedgerTo(path string, ledger Ledger) error {
	if ledger.Version <= 0 {
		ledger.Version = LedgerVersion
	}
	if ledger.BaseCurrency == "" {
		ledger.BaseCurrency = "CNY"
	}
	if _, err := Replay(ledger); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return localfile.Write(path, "portfolio-*.tmp", data, 0700, 0600)
}

// Replay deterministically computes balances, holdings, and realized P&L from
// the opening state and chronologically sorted transactions.
func Replay(ledger Ledger) (*ComputedState, error) {
	state := &ComputedState{
		NetInvestedKnown:   ledger.Opening.NetInvestedKnown,
		OpeningNetCNY:      zeroRat(),
		PostNetInvestedCNY: zeroRat(),
		Cash:               make(map[string]*big.Rat),
		CashNames:          make(map[string]string),
		Positions:          make(map[string]*ComputedPosition),
	}
	accountSeen := make(map[string]bool)
	addAccount := func(acc string) {
		acc = strings.TrimSpace(acc)
		if acc == "" || accountSeen[acc] {
			return
		}
		accountSeen[acc] = true
		state.Accounts = append(state.Accounts, acc)
	}
	ensureCash := func(acc, cur, name string) *big.Rat {
		addAccount(acc)
		cur = strings.ToUpper(strings.TrimSpace(cur))
		key := CashKey(acc, cur)
		bal, ok := state.Cash[key]
		if !ok {
			bal = zeroRat()
			state.Cash[key] = bal
			state.CashOrder = append(state.CashOrder, key)
		}
		if name != "" && state.CashNames[key] == "" {
			state.CashNames[key] = name
		}
		return bal
	}

	if ledger.Opening.NetInvestedKnown {
		if strings.TrimSpace(ledger.Opening.NetInvestedCNY) == "" {
			state.OpeningNetCNY = zeroRat()
		} else {
			r, err := ParseDecimal(ledger.Opening.NetInvestedCNY)
			if err != nil {
				return nil, fmt.Errorf("期初净投入无效: %w", err)
			}
			state.OpeningNetCNY = r
		}
	}

	for _, c := range ledger.Opening.Cash {
		acc := strings.TrimSpace(c.Account)
		if acc == "" {
			return nil, fmt.Errorf("期初现金账户不能为空")
		}
		cur := strings.ToUpper(strings.TrimSpace(c.Currency))
		if cur != "CNY" && cur != "USD" {
			return nil, fmt.Errorf("不支持的现金币种: %s", c.Currency)
		}
		amt, err := ParseDecimal(c.Amount)
		if err != nil {
			return nil, fmt.Errorf("期初现金金额无效 (%s %s): %w", acc, cur, err)
		}
		if amt.Sign() < 0 {
			return nil, fmt.Errorf("期初现金余额不能为负 (%s %s)", acc, cur)
		}
		bal := ensureCash(acc, cur, c.Name)
		bal.Add(bal, amt)
	}

	benchAuditSeq := make(map[string]int64)
	for _, a := range ledger.Audits {
		if a.Type == TxOpeningAdjust && strings.Contains(a.Note, "基准估算") {
			k := a.Account + "\x00" + a.Symbol + "\x00" + a.Name
			if a.Seq > benchAuditSeq[k] {
				benchAuditSeq[k] = a.Seq
			}
		}
	}

	for _, p := range ledger.Opening.Positions {
		acc := strings.TrimSpace(p.Account)
		if acc == "" {
			return nil, fmt.Errorf("期初持仓账户不能为空")
		}
		addAccount(acc)
		cur := strings.ToUpper(strings.TrimSpace(p.Currency))
		if cur == "" {
			cur = CurrencyForMarket(p.Market)
		}
		if cur != "CNY" && cur != "USD" {
			return nil, fmt.Errorf("不支持的持仓币种: %s", p.Currency)
		}
		sKey := strings.TrimSpace(p.SymbolKey)
		if sKey == "" {
			sKey = SymbolKeyFor(acc, p.Symbol, p.Name)
		}
		pKey := PositionKey(acc, sKey)
		if _, dup := state.Positions[pKey]; dup {
			return nil, fmt.Errorf("期初持仓重复 (%s / %s)", acc, sKey)
		}
		cp := &ComputedPosition{
			OpeningPosition: p,
			CostOrigRat:     zeroRat(),
			CostCNYRat:      zeroRat(),
			BuyCumOrigRat:   zeroRat(),
			BuyCumCNYRat:    zeroRat(),
		}
		cp.SymbolKey = sKey
		cp.Currency = cur
		if cp.Market == "" {
			cp.Market = MarketForSymbol(cp.Symbol)
		}
		if cp.Code == "" && cp.Symbol != "" {
			cp.Code = CodeFromSymbol(cp.Symbol)
		}
		if strings.TrimSpace(p.Shares) != "" {
			sh, err := ParseDecimal(p.Shares)
			if err != nil || sh.Sign() < 0 {
				return nil, fmt.Errorf("期初持仓数量无效 (%s)", p.Name)
			}
			cp.SharesRat = sh
			cp.SharesKnown = true
		}
		if strings.TrimSpace(p.CostOrig) != "" {
			cost, err := ParseDecimal(p.CostOrig)
			if err != nil {
				return nil, fmt.Errorf("期初成本无效 (%s): %w", p.Name, err)
			}
			cp.CostOrigRat = cost
		}
		if cur == "CNY" {
			if strings.TrimSpace(p.CostCNY) != "" {
				cny, err := ParseDecimal(p.CostCNY)
				if err != nil {
					return nil, fmt.Errorf("期初人民币成本无效 (%s): %w", p.Name, err)
				}
				cp.CostCNYRat = cny
				cp.CostCNYKnown = true
			} else if strings.TrimSpace(p.CostOrig) != "" {
				cp.CostCNYRat = cloneRat(cp.CostOrigRat)
				cp.CostCNYKnown = true
			}
		} else { // USD
			if strings.TrimSpace(p.CostCNY) != "" {
				cny, err := ParseDecimal(p.CostCNY)
				if err != nil {
					return nil, fmt.Errorf("期初人民币历史成本无效 (%s): %w", p.Name, err)
				}
				cp.CostCNYRat = cny
				cp.CostCNYKnown = true
			} else if strings.TrimSpace(p.CostFXRate) != "" && strings.TrimSpace(p.CostOrig) != "" {
				fx, err := ParseDecimal(p.CostFXRate)
				if err != nil || fx.Sign() <= 0 {
					return nil, fmt.Errorf("期初历史成本汇率无效 (%s)", p.Name)
				}
				cp.CostCNYRat = new(big.Rat).Mul(cp.CostOrigRat, fx)
				cp.CostCNYKnown = true
			}
		}
		if strings.TrimSpace(p.SnapshotMarketValue) != "" {
			mv, err := ParseDecimal(p.SnapshotMarketValue)
			if err != nil || mv.Sign() < 0 {
				return nil, fmt.Errorf("期初快照市值无效 (%s)", p.Name)
			}
			cp.SnapshotMVRat = mv
		}
		if strings.TrimSpace(p.SnapshotUnrealizedPnL) != "" {
			pnl, err := ParseDecimal(p.SnapshotUnrealizedPnL)
			if err != nil {
				return nil, fmt.Errorf("期初快照浮盈亏无效 (%s)", p.Name)
			}
			cp.SnapshotPnLRat = pnl
		}
		if strings.TrimSpace(p.ManualMarketValue) != "" {
			mv, err := ParseDecimal(p.ManualMarketValue)
			if err != nil || mv.Sign() < 0 {
				return nil, fmt.Errorf("手工估值市值无效 (%s)", p.Name)
			}
			cp.ManualMVRat = mv
		}
		if strings.TrimSpace(p.BenchmarkMarketValue) != "" {
			bmv, err := ParseDecimal(p.BenchmarkMarketValue)
			bp, err2 := ParseDecimal(p.BenchmarkPrice)
			if err != nil || err2 != nil || bmv.Sign() <= 0 || bp.Sign() <= 0 || !p.BenchmarkSharesUnchanged || firstNonEmpty(p.BenchmarkSymbol, p.Symbol) == "" {
				return nil, fmt.Errorf("基准价估算参数无效 (%s)", p.Name)
			}
			cp.BenchmarkMVRat = bmv
			cp.BenchmarkPriceRat = bp
			cp.BenchmarkSeq = p.BenchmarkSeq
			if cp.BenchmarkSeq == 0 && p.ValuationMode == ModeBenchmark {
				cp.BenchmarkSeq = benchAuditSeq[p.Account+"\x00"+p.Symbol+"\x00"+p.Name]
			}
		}
		if cp.ValuationMode == "" {
			switch {
			case cp.SharesKnown:
				cp.ValuationMode = ModeLive
			case cp.ManualMVRat != nil:
				cp.ValuationMode = ModeManual
			case cp.BenchmarkMVRat != nil:
				cp.ValuationMode = ModeBenchmark
			default:
				cp.ValuationMode = ModeSnapshot
			}
		}
		state.Positions[pKey] = cp
		state.PositionOrder = append(state.PositionOrder, pKey)
	}

	// Sort transactions stably by (OccurredAt, Seq)
	type indexedTx struct {
		tx  Transaction
		at  time.Time
		idx int
	}
	sortedTxs := make([]indexedTx, 0, len(ledger.Transactions))
	seenTxID := make(map[string]bool, len(ledger.Transactions))
	for i, tx := range ledger.Transactions {
		if strings.TrimSpace(tx.ID) == "" {
			return nil, fmt.Errorf("交易缺少唯一 ID")
		}
		if seenTxID[tx.ID] {
			return nil, fmt.Errorf("重复的交易记录 ID: %s", tx.ID)
		}
		seenTxID[tx.ID] = true
		t, err := ParseTimeFlexible(tx.OccurredAt)
		if err != nil {
			return nil, fmt.Errorf("交易 %s 时间无效: %w", tx.ID, err)
		}
		sortedTxs = append(sortedTxs, indexedTx{tx: tx, at: t, idx: i})
	}
	sort.SliceStable(sortedTxs, func(i, j int) bool {
		if !sortedTxs[i].at.Equal(sortedTxs[j].at) {
			return sortedTxs[i].at.Before(sortedTxs[j].at)
		}
		if sortedTxs[i].tx.Seq != sortedTxs[j].tx.Seq {
			return sortedTxs[i].tx.Seq < sortedTxs[j].tx.Seq
		}
		return sortedTxs[i].idx < sortedTxs[j].idx
	})

	var views []TransactionView
	// Add recorded audit items (e.g., opening import/entry, adjustments, split_replace, corrections)
	for _, a := range ledger.Audits {
		tv := auditToView(a)
		views = append(views, tv)
	}

	for _, item := range sortedTxs {
		tx := item.tx
		acc := strings.TrimSpace(tx.Account)
		if acc == "" {
			return nil, fmt.Errorf("交易 %s 缺少账户", tx.ID)
		}
		addAccount(acc)
		cur := strings.ToUpper(strings.TrimSpace(tx.Currency))
		if cur == "" {
			cur = "CNY"
		}
		var fxRat *big.Rat
		if strings.TrimSpace(tx.FXRate) != "" {
			var err error
			fxRat, err = ParseDecimal(tx.FXRate)
			if err != nil || fxRat.Sign() <= 0 {
				return nil, fmt.Errorf("交易 %s 汇率无效", tx.ID)
			}
		}

		tv := TransactionView{
			ID:          tx.ID,
			Seq:         tx.Seq,
			Type:        tx.Type,
			TypeLabel:   txTypeLabel(tx.Type),
			Account:     acc,
			OccurredAt:  FormatSortableTime(item.at),
			RecordedAt:  FormatSortableTimeStr(tx.RecordedAt),
			Market:      tx.Market,
			Symbol:      tx.Symbol,
			Code:        tx.Code,
			Name:        tx.Name,
			Currency:    cur,
			FXSource:    tx.FXSource,
			FXTime:      FormatSortableTimeStr(tx.FXTime),
			ToCurrency:  tx.ToCurrency,
			Status:      "已入账",
			Note:        tx.Note,
			Editable:    tx.Type == TxDeposit || tx.Type == TxWithdraw || tx.Type == TxBuy || tx.Type == TxSell || tx.Type == TxFXTransfer || tx.Type == TxManualValuation,
			CorrectedAt: FormatSortableTimeStr(tx.CorrectedAt),
		}
		tv.BookkeepingEntryID = BookkeepingEntryID(tx.ID)
		if tv.BookkeepingEntryID != "" {
			tv.TypeLabel = "投资转入"
			tv.Editable = false
		}
		if tv.CorrectedAt != "" {
			tv.Status = "已纠错重算"
		}
		if fxRat != nil {
			f := RatFloat(fxRat)
			tv.FXRate = &f
		}

		switch tx.Type {
		case TxDeposit:
			amt, err := ParseDecimal(tx.Amount)
			if err != nil || amt.Sign() <= 0 {
				return nil, fmt.Errorf("入金金额必须大于 0")
			}
			bal := ensureCash(acc, cur, "")
			bal.Add(bal, amt)
			cnyDelta := amt
			if cur == "USD" {
				if fxRat == nil {
					return nil, fmt.Errorf("美元入金须填写当时汇率 (1 USD = X CNY)")
				}
				cnyDelta = new(big.Rat).Mul(amt, fxRat)
			} else if cur != "CNY" {
				return nil, fmt.Errorf("不支持的入金币种: %s", cur)
			}
			state.PostNetInvestedCNY.Add(state.PostNetInvestedCNY, cnyDelta)
			aF := RatFloatRounded(amt, 2)
			dCNY := RatFloatRounded(cnyDelta, 2)
			tv.Amount = &aF
			tv.CashDeltaOrig = &aF
			tv.CashDeltaCNY = &dCNY

		case TxWithdraw:
			amt, err := ParseDecimal(tx.Amount)
			if err != nil || amt.Sign() <= 0 {
				return nil, fmt.Errorf("出金金额必须大于 0")
			}
			bal := ensureCash(acc, cur, "")
			if bal.Cmp(amt) < 0 {
				return nil, fmt.Errorf("现金不足：账户 %s %s 当前余额 %s，不足以出金 %s", acc, cur, FormatFixed(bal, 2), FormatFixed(amt, 2))
			}
			bal.Sub(bal, amt)
			cnyDelta := amt
			if cur == "USD" {
				if fxRat == nil {
					return nil, fmt.Errorf("美元出金须填写当时汇率 (1 USD = X CNY)")
				}
				cnyDelta = new(big.Rat).Mul(amt, fxRat)
			} else if cur != "CNY" {
				return nil, fmt.Errorf("不支持的出金币种: %s", cur)
			}
			state.PostNetInvestedCNY.Sub(state.PostNetInvestedCNY, cnyDelta)
			aF := RatFloatRounded(amt, 2)
			negOrig := RatFloatRounded(new(big.Rat).Neg(amt), 2)
			negCNY := RatFloatRounded(new(big.Rat).Neg(cnyDelta), 2)
			tv.Amount = &aF
			tv.CashDeltaOrig = &negOrig
			tv.CashDeltaCNY = &negCNY

		case TxBuy:
			info, err := NormalizeSymbol(tx.Market, firstNonEmpty(tx.Symbol, tx.Code))
			if err != nil {
				return nil, fmt.Errorf("买入代码无效: %w", err)
			}
			if info.Market == MarketManual {
				return nil, fmt.Errorf("无代码手工持仓不支持市场买入交易")
			}
			if cur != info.Currency {
				return nil, fmt.Errorf("买入币种 %s 与标的 %s 币种 %s 不一致", cur, info.Symbol, info.Currency)
			}
			qty, err := ParseDecimal(tx.Quantity)
			if err != nil || qty.Sign() <= 0 {
				return nil, fmt.Errorf("买入数量必须大于 0")
			}
			price, err := ParseDecimal(tx.Price)
			if err != nil || price.Sign() <= 0 {
				return nil, fmt.Errorf("买入成交单价必须大于 0")
			}
			fee := zeroRat()
			if strings.TrimSpace(tx.Fee) != "" {
				fee, err = ParseDecimal(tx.Fee)
				if err != nil || fee.Sign() < 0 {
					return nil, fmt.Errorf("买入手续费不能为负数")
				}
			}
			gross := new(big.Rat).Mul(qty, price)
			totalSpend := new(big.Rat).Add(gross, fee)
			var spendCNY *big.Rat
			if cur == "USD" {
				if fxRat == nil {
					return nil, fmt.Errorf("美元买入须填写成交汇率 (1 USD = X CNY)")
				}
				spendCNY = new(big.Rat).Mul(totalSpend, fxRat)
			} else {
				spendCNY = cloneRat(totalSpend)
			}
			bal := ensureCash(acc, cur, "")
			if bal.Cmp(totalSpend) < 0 {
				return nil, fmt.Errorf("现金不足：账户 %s %s 可用 %s，买入 %s 需 %s", acc, cur, FormatFixed(bal, 2), info.Symbol, FormatFixed(totalSpend, 2))
			}

			sKey := SymbolKeyFor(acc, info.Symbol, tx.Name)
			pKey := PositionKey(acc, sKey)
			cp, exists := state.Positions[pKey]
			if exists && !cp.SharesKnown {
				return nil, fmt.Errorf("请先为 %s (%s) 补录期初实际份额，再录入后续买入", cp.Name, cp.Symbol)
			}
			bal.Sub(bal, totalSpend)
			if !exists {
				name := strings.TrimSpace(tx.Name)
				if name == "" {
					name = info.Symbol
				}
				cp = &ComputedPosition{
					OpeningPosition: OpeningPosition{
						ID:            "pos-" + tx.ID,
						Account:       acc,
						Name:          name,
						Market:        info.Market,
						Code:          info.Code,
						Symbol:        info.Symbol,
						SymbolKey:     sKey,
						Currency:      cur,
						CostSource:    CostTxWeighted,
						ValuationMode: ModeLive,
					},
					SharesRat:     zeroRat(),
					SharesKnown:   true,
					CostOrigRat:   zeroRat(),
					CostCNYRat:    zeroRat(),
					CostCNYKnown:  true,
					BuyCumOrigRat: zeroRat(),
					BuyCumCNYRat:  zeroRat(),
				}
				state.Positions[pKey] = cp
				state.PositionOrder = append(state.PositionOrder, pKey)
			} else {
				if cp.Name == "" || cp.Name == cp.Symbol {
					if strings.TrimSpace(tx.Name) != "" {
						cp.Name = strings.TrimSpace(tx.Name)
					}
				}
				if cp.CostSource == CostInferredSnapshot {
					cp.CostSource = CostMixedSnapshotTx
				} else if cp.CostSource == "" {
					cp.CostSource = CostTxWeighted
				}
				cp.ValuationMode = ModeLive
				cp.BenchmarkMVRat = nil
				cp.BenchmarkPriceRat = nil
				cp.BenchmarkSymbol = ""
				cp.BenchmarkMarketValue = ""
				cp.BenchmarkPrice = ""
				cp.BenchmarkTime = ""
				cp.BenchmarkSharesUnchanged = false
			}
			cp.SharesRat.Add(cp.SharesRat, qty)
			cp.CostOrigRat.Add(cp.CostOrigRat, totalSpend)
			cp.BuyCumOrigRat.Add(cp.BuyCumOrigRat, totalSpend)
			cp.HasPostOpeningBuy = true
			if cp.CostCNYKnown {
				cp.CostCNYRat.Add(cp.CostCNYRat, spendCNY)
			}
			cp.BuyCumCNYRat.Add(cp.BuyCumCNYRat, spendCNY)

			qF, pF, fF := RatFloat(qty), RatFloat(price), RatFloatRounded(fee, 2)
			negOrig := RatFloatRounded(new(big.Rat).Neg(totalSpend), 2)
			negCNY := RatFloatRounded(new(big.Rat).Neg(spendCNY), 2)
			tv.Market, tv.Symbol, tv.Code = info.Market, info.Symbol, info.Code
			if tv.Name == "" {
				tv.Name = cp.Name
			}
			tv.Quantity, tv.Price, tv.Fee = &qF, &pF, &fF
			tv.CashDeltaOrig, tv.CashDeltaCNY = &negOrig, &negCNY

		case TxSell:
			info, err := NormalizeSymbol(tx.Market, firstNonEmpty(tx.Symbol, tx.Code))
			if err != nil {
				return nil, fmt.Errorf("卖出代码无效: %w", err)
			}
			if info.Market == MarketManual {
				return nil, fmt.Errorf("无代码手工持仓不支持市场卖出交易")
			}
			if cur != info.Currency {
				return nil, fmt.Errorf("卖出币种 %s 与标的 %s 币种 %s 不一致", cur, info.Symbol, info.Currency)
			}
			qty, err := ParseDecimal(tx.Quantity)
			if err != nil || qty.Sign() <= 0 {
				return nil, fmt.Errorf("卖出数量必须大于 0")
			}
			price, err := ParseDecimal(tx.Price)
			if err != nil || price.Sign() <= 0 {
				return nil, fmt.Errorf("卖出成交单价必须大于 0")
			}
			fee := zeroRat()
			if strings.TrimSpace(tx.Fee) != "" {
				fee, err = ParseDecimal(tx.Fee)
				if err != nil || fee.Sign() < 0 {
					return nil, fmt.Errorf("卖出手续费不能为负数")
				}
			}
			sKey := SymbolKeyFor(acc, info.Symbol, tx.Name)
			pKey := PositionKey(acc, sKey)
			cp, exists := state.Positions[pKey]
			if !exists {
				return nil, fmt.Errorf("超额卖出：账户 %s 未持有 %s", acc, info.Symbol)
			}
			if !cp.SharesKnown {
				return nil, fmt.Errorf("请先为 %s (%s) 补录期初实际份额，再录入卖出交易", cp.Name, cp.Symbol)
			}
			if qty.Cmp(cp.SharesRat) > 0 {
				return nil, fmt.Errorf("超额卖出：账户 %s %s 当前持有 %s，无法卖出 %s", acc, info.Symbol, FormatPlain(cp.SharesRat, 6), FormatPlain(qty, 6))
			}

			gross := new(big.Rat).Mul(qty, price)
			proceeds := new(big.Rat).Sub(gross, fee)
			bal := ensureCash(acc, cur, "")
			if new(big.Rat).Add(bal, proceeds).Sign() < 0 {
				return nil, fmt.Errorf("卖出手续费过大导致现金为负")
			}
			if cur == "USD" && fxRat == nil {
				return nil, fmt.Errorf("美元卖出须填写成交汇率 (1 USD = X CNY)")
			}

			prevShares := cloneRat(cp.SharesRat)
			isFullSell := qty.Cmp(prevShares) == 0
			var releasedOrig *big.Rat
			if isFullSell {
				releasedOrig = cloneRat(cp.CostOrigRat)
				cp.SharesRat = zeroRat()
				cp.CostOrigRat = zeroRat()
			} else {
				ratio := new(big.Rat).Quo(qty, prevShares)
				releasedOrig = RoundHalfUp(new(big.Rat).Mul(cp.CostOrigRat, ratio), 6)
				cp.SharesRat.Sub(cp.SharesRat, qty)
				cp.CostOrigRat.Sub(cp.CostOrigRat, releasedOrig)
			}
			realizedOrig := new(big.Rat).Sub(proceeds, releasedOrig)

			var cashDeltaCNY *big.Rat
			var realizedCNY *big.Rat
			if cur == "CNY" {
				cashDeltaCNY = cloneRat(proceeds)
			} else {
				cashDeltaCNY = new(big.Rat).Mul(proceeds, fxRat)
			}
			if cp.CostCNYKnown {
				var releasedCNY *big.Rat
				if isFullSell {
					releasedCNY = cloneRat(cp.CostCNYRat)
					cp.CostCNYRat = zeroRat()
				} else {
					ratio := new(big.Rat).Quo(qty, prevShares)
					releasedCNY = RoundHalfUp(new(big.Rat).Mul(cp.CostCNYRat, ratio), 6)
					cp.CostCNYRat.Sub(cp.CostCNYRat, releasedCNY)
				}
				if cur == "CNY" {
					realizedCNY = new(big.Rat).Sub(proceeds, releasedCNY)
				} else if fxRat != nil {
					realizedCNY = new(big.Rat).Sub(new(big.Rat).Mul(proceeds, fxRat), releasedCNY)
				}
			}
			bal.Add(bal, proceeds)

			qF, pF, fF := RatFloat(qty), RatFloat(price), RatFloatRounded(fee, 2)
			posOrig := RatFloatRounded(proceeds, 2)
			posCNY := RatFloatRounded(cashDeltaCNY, 2)
			rOrig := RatFloatRounded(realizedOrig, 2)
			tv.Market, tv.Symbol, tv.Code = info.Market, info.Symbol, info.Code
			if tv.Name == "" {
				tv.Name = cp.Name
			}
			tv.Quantity, tv.Price, tv.Fee = &qF, &pF, &fF
			tv.CashDeltaOrig, tv.CashDeltaCNY = &posOrig, &posCNY
			tv.RealizedPnLOrig = &rOrig
			if realizedCNY != nil {
				rCNY := RatFloatRounded(realizedCNY, 2)
				tv.RealizedPnLCNY = &rCNY
			}

		case TxFXTransfer:
			toCur := strings.ToUpper(strings.TrimSpace(tx.ToCurrency))
			if (cur != "CNY" && cur != "USD") || (toCur != "CNY" && toCur != "USD") || cur == toCur {
				return nil, fmt.Errorf("内部换汇币种无效 (%s -> %s)", cur, toCur)
			}
			fromAmt, err := ParseDecimal(tx.Amount)
			if err != nil || fromAmt.Sign() <= 0 {
				return nil, fmt.Errorf("换汇卖出金额必须大于 0")
			}
			toAmt, err := ParseDecimal(tx.ToAmount)
			if err != nil || toAmt.Sign() <= 0 {
				return nil, fmt.Errorf("换汇买入金额必须大于 0")
			}
			fee := zeroRat()
			if strings.TrimSpace(tx.Fee) != "" {
				fee, err = ParseDecimal(tx.Fee)
				if err != nil || fee.Sign() < 0 {
					return nil, fmt.Errorf("换汇手续费不能为负数")
				}
			}
			spend := new(big.Rat).Add(fromAmt, fee)
			fromBal := ensureCash(acc, cur, "")
			if fromBal.Cmp(spend) < 0 {
				return nil, fmt.Errorf("现金不足：账户 %s %s 可用 %s，换汇需 %s", acc, cur, FormatFixed(fromBal, 2), FormatFixed(spend, 2))
			}
			fromBal.Sub(fromBal, spend)
			toBal := ensureCash(acc, toCur, "")
			toBal.Add(toBal, toAmt)

			aF := RatFloatRounded(fromAmt, 2)
			tF := RatFloatRounded(toAmt, 2)
			fF := RatFloatRounded(fee, 2)
			negSpend := RatFloatRounded(new(big.Rat).Neg(spend), 2)
			tv.Amount, tv.ToAmount, tv.Fee = &aF, &tF, &fF
			tv.CashDeltaOrig = &negSpend
			if tv.Note == "" {
				tv.Note = fmt.Sprintf("内部换汇 %s %s -> %s %s（不影响外部净投入）", FormatFixed(fromAmt, 2), cur, FormatFixed(toAmt, 2), toCur)
			}

		case TxManualValuation:
			mv, err := ParseDecimal(tx.Amount)
			if err != nil || mv.Sign() < 0 {
				return nil, fmt.Errorf("手工估值市值不能为负数")
			}
			sKey := strings.TrimSpace(tx.SymbolKey)
			if sKey == "" {
				sKey = SymbolKeyFor(acc, tx.Symbol, tx.Name)
			}
			pKey := PositionKey(acc, sKey)
			cp, exists := state.Positions[pKey]
			if !exists {
				return nil, fmt.Errorf("未找到手工估值标的 (%s / %s)", acc, sKey)
			}
			if cp.SharesKnown {
				return nil, fmt.Errorf("已录入份额的标的 (%s) 按份额与市场行情估值，无需手工市值", cp.Name)
			}
			cp.ManualMVRat = mv
			cp.ManualMarketValue = FormatFixed(mv, 2)
			cp.ManualValuedAt = FormatSortableTime(item.at)
			// Only historical manual valuations from before the latest benchmark enablement
			// yield to ModeBenchmark; any newer manual valuation intentionally switches back.
			if !(cp.ValuationMode == ModeBenchmark && cp.BenchmarkSeq > 0 && tx.Seq <= cp.BenchmarkSeq) {
				cp.ValuationMode = ModeManual
			}
			aF := RatFloatRounded(mv, 2)
			tv.Amount = &aF
			if tv.Name == "" {
				tv.Name = cp.Name
			}

		default:
			return nil, fmt.Errorf("不支持的交易类型: %s", tx.Type)
		}

		views = append(views, tv)
	}

	sort.SliceStable(views, func(i, j int) bool {
		if views[i].OccurredAt != views[j].OccurredAt {
			if views[i].OccurredAt == "" {
				return true
			}
			if views[j].OccurredAt == "" {
				return false
			}
			return views[i].OccurredAt < views[j].OccurredAt
		}
		if views[i].Seq != views[j].Seq {
			return views[i].Seq < views[j].Seq
		}
		return views[i].ID < views[j].ID
	})
	state.TxViews = views
	return state, nil
}

func auditToView(a AuditRecord) TransactionView {
	tv := TransactionView{
		ID:         a.ID,
		Seq:        a.Seq,
		Type:       a.Type,
		TypeLabel:  txTypeLabel(a.Type),
		Account:    a.Account,
		OccurredAt: FormatSortableTimeStr(a.OccurredAt),
		RecordedAt: FormatSortableTimeStr(a.RecordedAt),
		Market:     a.Market,
		Symbol:     a.Symbol,
		Code:       a.Code,
		Name:       a.Name,
		Currency:   a.Currency,
		FXSource:   a.FXSource,
		Status:     a.Status,
		Note:       a.Note,
		Editable:   false,
	}
	if tv.Status == "" {
		tv.Status = "已记录"
	}
	if r, err := ParseDecimal(a.Quantity); err == nil {
		v := RatFloat(r)
		tv.Quantity = &v
	}
	if r, err := ParseDecimal(a.Price); err == nil {
		v := RatFloat(r)
		tv.Price = &v
	}
	if r, err := ParseDecimal(a.Fee); err == nil {
		v := RatFloatRounded(r, 2)
		tv.Fee = &v
	}
	if r, err := ParseDecimal(a.FXRate); err == nil {
		v := RatFloat(r)
		tv.FXRate = &v
	}
	if r, err := ParseDecimal(a.CashDeltaOrig); err == nil {
		v := RatFloatRounded(r, 2)
		tv.CashDeltaOrig = &v
	}
	if r, err := ParseDecimal(a.CashDeltaCNY); err == nil {
		v := RatFloatRounded(r, 2)
		tv.CashDeltaCNY = &v
	}
	if r, err := ParseDecimal(a.RealizedPnLOrig); err == nil {
		v := RatFloatRounded(r, 2)
		tv.RealizedPnLOrig = &v
	}
	if r, err := ParseDecimal(a.RealizedPnLCNY); err == nil {
		v := RatFloatRounded(r, 2)
		tv.RealizedPnLCNY = &v
	}
	return tv
}

func txTypeLabel(t TxType) string {
	switch t {
	case TxOpeningImport:
		return "期初导入"
	case TxOpeningEntry:
		return "期初建账"
	case TxOpeningAdjust:
		return "期初补录/校正"
	case TxDeposit:
		return "入金"
	case TxWithdraw:
		return "出金"
	case TxBuy:
		return "买入"
	case TxSell:
		return "卖出"
	case TxFXTransfer:
		return "内部换汇"
	case TxManualValuation:
		return "手工估值调整"
	case TxSplitReplace:
		return "拆分明细"
	case TxCorrection:
		return "更正记录"
	default:
		return string(t)
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// Service serializes all mutations and atomic disk writes for a portfolio ledger.
type Service struct {
	mu                   sync.Mutex
	path                 string
	ledger               Ledger
	loadErr              string
	saveFn               func(string, Ledger) error
	historyPath          string
	history              *HistoryFile
	historyErr           string
	historySaveFn        func(string, *HistoryFile) error
	historyDirty         bool
	lastDiskHistoryWrite time.Time
	lastQuotes           map[string]QuoteInput
	lastFX               FXInput
	hasLastMarket        bool
	nowFn                func() time.Time
	seqBase              int64
}

func NewService(path string) *Service {
	if path == "" {
		path = LedgerPath()
	}
	hPath := HistoryPathForLedger(path)
	s := &Service{
		path:          path,
		saveFn:        SaveLedgerTo,
		historyPath:   hPath,
		historySaveFn: SaveHistoryTo,
		nowFn:         bjtime.Now,
	}
	l, err := LoadLedgerFrom(path)
	if err != nil {
		s.ledger = EmptyLedger()
		s.loadErr = err.Error()
	} else {
		s.ledger = l
	}
	if h, hErr := LoadHistoryFrom(hPath); hErr != nil {
		s.historyErr = hErr.Error()
	} else {
		s.history = h
		if h != nil {
			s.historyDirty = h.restoreOriginFromIntraday()
		}
	}
	return s
}

func (s *Service) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.path
}

func (s *Service) LoadError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadErr
}

func (s *Service) SetSaveHookForTest(fn func(string, Ledger) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.saveFn = SaveLedgerTo
	} else {
		s.saveFn = fn
	}
}

func (s *Service) SetClockForTest(fn func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fn == nil {
		s.nowFn = bjtime.Now
	} else {
		s.nowFn = fn
	}
}

func (s *Service) LedgerCopy() Ledger {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneLedger(s.ledger)
}

func (s *Service) ActiveSymbols() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return nil
	}
	state, err := Replay(s.ledger)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var syms []string
	for _, key := range state.PositionOrder {
		cp := state.Positions[key]
		sym := cp.Symbol
		if cp.ValuationMode == ModeBenchmark {
			sym = firstNonEmpty(cp.BenchmarkSymbol, cp.Symbol)
		}
		if sym == "" {
			continue
		}
		// Keep subscribing for live quotes on any active coded holding (including snapshot ETFs
		// and proxy-tracked benchmark holdings) while shares are pending or > 0.
		active := !cp.SharesKnown || cp.SharesRat.Sign() > 0
		if active && !seen[sym] {
			seen[sym] = true
			syms = append(syms, sym)
		}
	}
	return syms
}

func (s *Service) NeedsFX() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return false
	}
	state, err := Replay(s.ledger)
	if err != nil {
		return false
	}
	for _, key := range state.CashOrder {
		if strings.HasSuffix(key, "\x00USD") && state.Cash[key].Sign() > 0 {
			return true
		}
	}
	for _, key := range state.PositionOrder {
		cp := state.Positions[key]
		if cp.Currency == "USD" && (!cp.SharesKnown || cp.SharesRat.Sign() > 0) {
			return true
		}
	}
	return false
}

func (s *Service) Snapshot(quotes map[string]QuoteInput, fx FXInput, quoteErr string) ValuationSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked(s.nowFn(), quotes, fx, quoteErr)
}

func (s *Service) snapshotLocked(now time.Time, quotes map[string]QuoteInput, fx FXInput, quoteErr string) ValuationSnapshot {
	s.seqBase++
	if s.loadErr != "" {
		return ValuationSnapshot{
			SnapshotID:   fmt.Sprintf("snap-err-%d", s.seqBase),
			Revision:     s.ledger.Revision,
			ValuedAt:     FormatSortableTime(now),
			BaseCurrency: "CNY",
			IsEmpty:      true,
			LoadError:    s.loadErr,
			QuoteError:   quoteErr,
		}
	}
	snap := EvaluateLedger(s.ledger, now, quotes, fx, quoteErr, s.seqBase)
	if s.historyErr != "" {
		snap.HistoryError = s.historyErr
	}
	s.observeValuationLocked(now, quotes, fx, snap)
	if s.historyErr == "" && (!snap.IsEmpty || (s.history != nil && len(s.history.Days) > 0)) {
		perf := s.buildPerformanceLocked(now)
		perf.applyCurrentAccountSummary(snap.Summary, now)
		snap.Performance = &perf
	}
	return snap
}

func (s *Service) nextSeq(l *Ledger) int64 {
	l.NextSeq++
	return l.NextSeq
}

func (s *Service) nextAuditID(prefix string, seq int64) string {
	return fmt.Sprintf("%s-%d-%d", prefix, s.nowFn().UnixNano(), seq)
}

func (s *Service) commitLocked(candidate Ledger) error {
	if s.loadErr != "" {
		return fmt.Errorf("%s", s.loadErr)
	}
	if _, err := Replay(candidate); err != nil {
		return err
	}
	candidate.Revision++
	if err := s.saveFn(s.path, candidate); err != nil {
		return fmt.Errorf("保存持仓账本失败: %w", err)
	}
	s.ledger = candidate
	return nil
}

// ResetCorruptFile backs up an unreadable portfolio.json to a timestamped .corrupt file
// and initializes a clean empty ledger.
func (s *Service) ResetCorruptFile() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, tx := range s.ledger.Transactions {
		if BookkeepingEntryID(tx.ID) != "" {
			return "", errManagedByBookkeeping
		}
	}
	backup := ""
	if _, err := os.Stat(s.path); err == nil {
		backup = fmt.Sprintf("%s.corrupt-%s", s.path, s.nowFn().Format("20060102-150405"))
		raw, rErr := os.ReadFile(s.path)
		if rErr != nil {
			return "", rErr
		}
		if wErr := os.WriteFile(backup, raw, 0600); wErr != nil {
			return "", wErr
		}
	}
	fresh := EmptyLedger()
	fresh.Revision = 1
	if err := s.saveFn(s.path, fresh); err != nil {
		return "", err
	}
	s.ledger = fresh
	s.loadErr = ""
	return backup, nil
}
