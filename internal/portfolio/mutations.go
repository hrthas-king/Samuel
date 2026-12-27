package portfolio

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

var ErrDuplicateTransaction = errors.New("重复提交：交易记录已存在，未重复入账")

type SupplementRequest struct {
	PositionID               string     `json:"positionId"`
	Name                     string     `json:"name,omitempty"`
	Market                   string     `json:"market,omitempty"`
	Code                     string     `json:"code,omitempty"`
	Shares                   string     `json:"shares,omitempty"`
	OverrideCost             bool       `json:"overrideCost,omitempty"`
	CostOrig                 string     `json:"costOrig,omitempty"`
	AvgCostOrig              string     `json:"avgCostOrig,omitempty"`
	CostSource               CostSource `json:"costSource,omitempty"`
	CostCNY                  string     `json:"costCny,omitempty"`
	CostFXRate               string     `json:"costFxRate,omitempty"`
	CostFXSource             string     `json:"costFxSource,omitempty"`
	CostFXTime               string     `json:"costFxTime,omitempty"`
	SetBenchmark             bool       `json:"setBenchmark,omitempty"`
	ClearBenchmark           bool       `json:"clearBenchmark,omitempty"`
	BenchmarkSymbol          string     `json:"benchmarkSymbol,omitempty"`
	BenchmarkMarketValue     string     `json:"benchmarkMarketValue,omitempty"`
	BenchmarkPrice           string     `json:"benchmarkPrice,omitempty"`
	BenchmarkTime            string     `json:"benchmarkTime,omitempty"`
	BenchmarkSharesUnchanged bool       `json:"benchmarkSharesUnchanged,omitempty"`
	Note                     string     `json:"note,omitempty"`
}

type SplitDetailItem struct {
	Name         string `json:"name"`
	Market       string `json:"market"`
	Code         string `json:"code"`
	Shares       string `json:"shares,omitempty"`
	CostOrig     string `json:"costOrig,omitempty"`
	AvgCostOrig  string `json:"avgCostOrig,omitempty"`
	CostCNY      string `json:"costCny,omitempty"`
	CostFXRate   string `json:"costFxRate,omitempty"`
	ManualMV     string `json:"manualMarketValue,omitempty"`
	ManualValued string `json:"manualValuedAt,omitempty"`
}

type SplitManualRequest struct {
	PositionID string            `json:"positionId"`
	Items      []SplitDetailItem `json:"items"`
	Note       string            `json:"note,omitempty"`
}

type DeletePositionRequest struct {
	PositionID   string `json:"positionId"`
	Account      string `json:"account,omitempty"`
	SymbolKey    string `json:"symbolKey,omitempty"`
	DeleteTrades bool   `json:"deleteTrades,omitempty"`
	Note         string `json:"note,omitempty"`
}

type AddOpeningRequest struct {
	Account               string `json:"account"`
	SetNetInvested        bool   `json:"setNetInvested,omitempty"`
	NetInvestedKnown      bool   `json:"netInvestedKnown,omitempty"`
	NetInvestedCNY        string `json:"netInvestedCny,omitempty"`
	NetInvestedNote       string `json:"netInvestedNote,omitempty"`
	CashCurrency          string `json:"cashCurrency,omitempty"`
	CashAmount            string `json:"cashAmount,omitempty"`
	CashName              string `json:"cashName,omitempty"`
	AddPosition           bool   `json:"addPosition,omitempty"`
	Name                  string `json:"name,omitempty"`
	Market                string `json:"market,omitempty"`
	Code                  string `json:"code,omitempty"`
	Shares                string `json:"shares,omitempty"`
	CostOrig              string `json:"costOrig,omitempty"`
	AvgCostOrig           string `json:"avgCostOrig,omitempty"`
	CostCNY               string `json:"costCny,omitempty"`
	CostFXRate            string `json:"costFxRate,omitempty"`
	CostFXSource          string `json:"costFxSource,omitempty"`
	CostFXTime            string `json:"costFxTime,omitempty"`
	SnapshotMarketValue   string `json:"snapshotMarketValue,omitempty"`
	SnapshotUnrealizedPnL string `json:"snapshotUnrealizedPnl,omitempty"`
	SnapshotTime          string `json:"snapshotTime,omitempty"`
	Note                  string `json:"note,omitempty"`
}

func parseAndNormalizeImport(raw []byte) (ImportSnapshotFile, error) {
	var imp ImportSnapshotFile
	if err := json.Unmarshal(raw, &imp); err != nil {
		return ImportSnapshotFile{}, fmt.Errorf("解析期初导入文件失败: %w", err)
	}
	if len(imp.Positions) == 0 && len(imp.Cash) == 0 {
		return ImportSnapshotFile{}, fmt.Errorf("导入文件中不包含任何持仓或现金记录")
	}
	seenCash := make(map[string]bool)
	var cashTotal = zeroRat()
	for i := range imp.Cash {
		c := &imp.Cash[i]
		c.Account = strings.TrimSpace(c.Account)
		c.Currency = strings.ToUpper(strings.TrimSpace(c.Currency))
		if c.Currency == "" {
			c.Currency = "CNY"
		}
		if c.Account == "" {
			return ImportSnapshotFile{}, fmt.Errorf("第 %d 笔现金记录缺少账户名称", i+1)
		}
		amt, err := ParseDecimal(c.Amount)
		if err != nil || amt.Sign() < 0 {
			return ImportSnapshotFile{}, fmt.Errorf("账户 %s %s 期初现金无效: %q", c.Account, c.Currency, c.Amount)
		}
		c.Amount = FormatPlain(amt, 6)
		ck := CashKey(c.Account, c.Currency)
		if seenCash[ck] {
			return ImportSnapshotFile{}, fmt.Errorf("导入文件存在重复现金行 (%s %s)", c.Account, c.Currency)
		}
		seenCash[ck] = true
		if c.Currency == "CNY" {
			cashTotal.Add(cashTotal, amt)
		}
	}

	seenPos := make(map[string]bool)
	posMVTotal := zeroRat()
	posPnLTotal := zeroRat()
	posCostTotal := zeroRat()
	for i := range imp.Positions {
		p := &imp.Positions[i]
		p.Account = strings.TrimSpace(p.Account)
		p.Name = strings.TrimSpace(p.Name)
		if p.Account == "" || p.Name == "" {
			return ImportSnapshotFile{}, fmt.Errorf("第 %d 笔持仓缺少账户或标的名称", i+1)
		}
		if strings.TrimSpace(p.Code) != "" || strings.TrimSpace(p.Symbol) != "" || NormalizeMarketHint(p.Market) != MarketManual {
			if strings.TrimSpace(p.Code) == "" && strings.TrimSpace(p.Symbol) == "" && p.Market == "" {
				p.Market = MarketManual
			} else if strings.TrimSpace(p.Code) != "" || strings.TrimSpace(p.Symbol) != "" {
				info, err := NormalizeSymbol(p.Market, firstNonEmpty(p.Symbol, p.Code))
				if err != nil {
					return ImportSnapshotFile{}, fmt.Errorf("标的名称 %s 代码无效: %w", p.Name, err)
				}
				p.Market = info.Market
				p.Code = info.Code
				p.Symbol = info.Symbol
				if p.Currency == "" {
					p.Currency = info.Currency
				}
			}
		} else {
			p.Market = MarketManual
			p.Code = ""
			p.Symbol = ""
		}
		if p.Currency == "" {
			p.Currency = CurrencyForMarket(p.Market)
		}
		p.SymbolKey = SymbolKeyFor(p.Account, p.Symbol, p.Name)
		pk := PositionKey(p.Account, p.SymbolKey)
		if seenPos[pk] {
			return ImportSnapshotFile{}, fmt.Errorf("导入文件存在重复持仓 (%s / %s)", p.Account, p.Name)
		}
		seenPos[pk] = true
		if p.ID == "" {
			p.ID = fmt.Sprintf("open-%d-%s", i+1, strings.ReplaceAll(p.SymbolKey, ":", "_"))
		}

		var mvRat, pnlRat, costRat *big.Rat
		if strings.TrimSpace(p.SnapshotMarketValue) != "" {
			r, err := ParseDecimal(p.SnapshotMarketValue)
			if err != nil || r.Sign() < 0 {
				return ImportSnapshotFile{}, fmt.Errorf("持仓 %s 快照市值无效", p.Name)
			}
			mvRat = r
			p.SnapshotMarketValue = FormatPlain(r, 6)
		}
		if strings.TrimSpace(p.SnapshotUnrealizedPnL) != "" {
			r, err := ParseDecimal(p.SnapshotUnrealizedPnL)
			if err != nil {
				return ImportSnapshotFile{}, fmt.Errorf("持仓 %s 快照浮盈亏无效", p.Name)
			}
			pnlRat = r
			p.SnapshotUnrealizedPnL = FormatPlain(r, 6)
		}
		if strings.TrimSpace(p.CostOrig) != "" {
			r, err := ParseDecimal(p.CostOrig)
			if err != nil {
				return ImportSnapshotFile{}, fmt.Errorf("持仓 %s 成本无效", p.Name)
			}
			costRat = r
			p.CostOrig = FormatPlain(r, 6)
		} else if mvRat != nil && pnlRat != nil {
			costRat = new(big.Rat).Sub(mvRat, pnlRat)
			p.CostOrig = FormatPlain(costRat, 6)
			if p.CostSource == "" {
				p.CostSource = CostInferredSnapshot
			}
		}
		if mvRat != nil && pnlRat != nil && costRat != nil {
			diff := new(big.Rat).Sub(mvRat, pnlRat)
			if diff.Cmp(costRat) != 0 {
				return ImportSnapshotFile{}, fmt.Errorf("持仓 %s 推算成本核对不一致: 市值−浮盈亏=%s, 成本=%s", p.Name, FormatFixed(diff, 2), FormatFixed(costRat, 2))
			}
		}
		if p.Currency == "CNY" && strings.TrimSpace(p.CostCNY) == "" && costRat != nil {
			p.CostCNY = FormatPlain(costRat, 6)
		}
		if p.ValuationMode == "" {
			if strings.TrimSpace(p.Shares) != "" {
				p.ValuationMode = ModeLive
			} else {
				p.ValuationMode = ModeSnapshot
			}
		}
		if p.CostSource == "" && p.ValuationMode == ModeSnapshot {
			p.CostSource = CostInferredSnapshot
		}
		if mvRat != nil {
			posMVTotal.Add(posMVTotal, mvRat)
		}
		if pnlRat != nil {
			posPnLTotal.Add(posPnLTotal, pnlRat)
		}
		if costRat != nil {
			posCostTotal.Add(posCostTotal, costRat)
		}
	}

	if exp := imp.ExpectedTotals; exp != nil {
		check := func(label, expectedStr string, got *big.Rat) error {
			if strings.TrimSpace(expectedStr) == "" {
				return nil
			}
			want, err := ParseDecimal(expectedStr)
			if err != nil {
				return fmt.Errorf("校验合计 %s 无效: %w", label, err)
			}
			if RoundHalfUp(got, 2).Cmp(RoundHalfUp(want, 2)) != 0 {
				return fmt.Errorf("导入对账失败 (%s): 合计=%s, 期望=%s", label, FormatFixed(got, 2), FormatFixed(want, 2))
			}
			return nil
		}
		if err := check("持仓市值", exp.PositionsMarketValue, posMVTotal); err != nil {
			return ImportSnapshotFile{}, err
		}
		if err := check("现金", exp.CashTotal, cashTotal); err != nil {
			return ImportSnapshotFile{}, err
		}
		if err := check("当前总资产", exp.TotalAssets, new(big.Rat).Add(posMVTotal, cashTotal)); err != nil {
			return ImportSnapshotFile{}, err
		}
		if err := check("当前浮盈亏", exp.UnrealizedPnL, posPnLTotal); err != nil {
			return ImportSnapshotFile{}, err
		}
		if err := check("持仓推算成本", exp.InferredPositionCost, posCostTotal); err != nil {
			return ImportSnapshotFile{}, err
		}
		if err := check("含现金推算对账", exp.ReconcileCostCash, new(big.Rat).Add(posCostTotal, cashTotal)); err != nil {
			return ImportSnapshotFile{}, err
		}
	}
	return imp, nil
}

func (s *Service) ImportOpeningPreview(raw []byte) (ImportPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return ImportPreview{Valid: false, Error: s.loadErr}, errors.New(s.loadErr)
	}
	imp, err := parseAndNormalizeImport(raw)
	if err != nil {
		return ImportPreview{Valid: false, Error: err.Error()}, err
	}
	return s.buildImportPreviewLocked(imp), nil
}

func (s *Service) buildImportPreviewLocked(imp ImportSnapshotFile) ImportPreview {
	sameBatch := false
	if imp.BatchID != "" {
		for _, id := range s.ledger.ImportBatches {
			if id == imp.BatchID {
				sameBatch = true
				break
			}
		}
	}
	existingPos := make(map[string]OpeningPosition)
	for _, p := range s.ledger.Opening.Positions {
		existingPos[PositionKey(p.Account, p.SymbolKey)] = p
	}
	existingCash := make(map[string]OpeningCash)
	for _, c := range s.ledger.Opening.Cash {
		existingCash[CashKey(c.Account, c.Currency)] = c
	}

	var diffs []ImportDiffRow
	posMVTotal := zeroRat()
	posPnLTotal := zeroRat()
	posCostTotal := zeroRat()
	cashTotal := zeroRat()

	for _, p := range imp.Positions {
		if r, err := ParseDecimal(p.SnapshotMarketValue); err == nil {
			posMVTotal.Add(posMVTotal, r)
		}
		if r, err := ParseDecimal(p.SnapshotUnrealizedPnL); err == nil {
			posPnLTotal.Add(posPnLTotal, r)
		}
		if r, err := ParseDecimal(p.CostOrig); err == nil {
			posCostTotal.Add(posCostTotal, r)
		}
		pk := PositionKey(p.Account, p.SymbolKey)
		incomingText := fmt.Sprintf("市值 %s / 成本 %s", p.SnapshotMarketValue, p.CostOrig)
		if prev, ok := existingPos[pk]; ok {
			prevText := fmt.Sprintf("市值 %s / 成本 %s", firstNonEmpty(prev.SnapshotMarketValue, prev.ManualMarketValue), prev.CostOrig)
			status := "updated"
			if prev.SnapshotMarketValue == p.SnapshotMarketValue && prev.CostOrig == p.CostOrig && prev.Name == p.Name {
				status = "unchanged"
			}
			diffs = append(diffs, ImportDiffRow{
				Account: p.Account, RowType: "持仓", Name: p.Name, Code: p.Code, Symbol: p.Symbol,
				Currency: p.Currency, Status: status, Current: prevText, Incoming: incomingText,
			})
		} else {
			diffs = append(diffs, ImportDiffRow{
				Account: p.Account, RowType: "持仓", Name: p.Name, Code: p.Code, Symbol: p.Symbol,
				Currency: p.Currency, Status: "added", Incoming: incomingText,
			})
		}
	}

	for _, c := range imp.Cash {
		if r, err := ParseDecimal(c.Amount); err == nil && c.Currency == "CNY" {
			cashTotal.Add(cashTotal, r)
		}
		ck := CashKey(c.Account, c.Currency)
		incomingText := fmt.Sprintf("现金 %s %s", c.Amount, c.Currency)
		if prev, ok := existingCash[ck]; ok {
			prevText := fmt.Sprintf("现金 %s %s", prev.Amount, prev.Currency)
			status := "updated"
			if prev.Amount == c.Amount {
				status = "unchanged"
			}
			diffs = append(diffs, ImportDiffRow{
				Account: c.Account, RowType: "现金", Name: firstNonEmpty(c.Name, c.Account+"账户现金"),
				Currency: c.Currency, Status: status, Current: prevText, Incoming: incomingText,
			})
		} else {
			diffs = append(diffs, ImportDiffRow{
				Account: c.Account, RowType: "现金", Name: firstNonEmpty(c.Name, c.Account+"账户现金"),
				Currency: c.Currency, Status: "added", Incoming: incomingText,
			})
		}
	}

	netText := "待补录"
	if imp.NetInvestedKnown {
		netText = imp.NetInvestedCNY
	}
	totalAssets := new(big.Rat).Add(posMVTotal, cashTotal)
	reconcileCostCash := new(big.Rat).Add(posCostTotal, cashTotal)

	return ImportPreview{
		Valid:              true,
		BatchID:            imp.BatchID,
		SameBatchAlready:   sameBatch,
		HasExistingHistory: len(s.ledger.Transactions) > 0,
		NetInvestedKnown:   imp.NetInvestedKnown,
		NetInvestedText:    netText,
		PositionsMV:        RatFloatRounded(posMVTotal, 2),
		CashTotal:          RatFloatRounded(cashTotal, 2),
		TotalAssets:        RatFloatRounded(totalAssets, 2),
		UnrealizedPnL:      RatFloatRounded(posPnLTotal, 2),
		InferredCostTotal:  RatFloatRounded(posCostTotal, 2),
		ReconcileCostCash:  RatFloatRounded(reconcileCostCash, 2),
		Diffs:              diffs,
		Parsed:             imp,
	}
}

func (s *Service) ImportOpeningApply(raw []byte, confirmIfExisting bool) (ImportPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return ImportPreview{Valid: false, Error: s.loadErr}, errors.New(s.loadErr)
	}
	imp, err := parseAndNormalizeImport(raw)
	if err != nil {
		return ImportPreview{Valid: false, Error: err.Error()}, err
	}
	preview := s.buildImportPreviewLocked(imp)

	hasChanges := false
	for _, d := range preview.Diffs {
		if d.Status != "unchanged" {
			hasChanges = true
			break
		}
	}
	if preview.SameBatchAlready && !hasChanges {
		return preview, nil
	}
	hasExisting := len(s.ledger.Opening.Positions) > 0 || len(s.ledger.Opening.Cash) > 0 || len(s.ledger.Transactions) > 0
	if hasExisting && !confirmIfExisting {
		return preview, fmt.Errorf("账本已有持仓或交易记录，请先核对差异并确认导入")
	}

	nowStr := FormatSortableTime(s.nowFn())
	preLedger := cloneLedger(s.ledger)
	candidate := cloneLedger(s.ledger)
	if candidate.Opening.ImportedAt == "" {
		candidate.Opening.ImportedAt = nowStr
	}
	if !hasExisting || !candidate.Opening.NetInvestedKnown {
		candidate.Opening.NetInvestedKnown = imp.NetInvestedKnown
		candidate.Opening.NetInvestedCNY = imp.NetInvestedCNY
	}

	cashIdx := make(map[string]int, len(candidate.Opening.Cash))
	for i, c := range candidate.Opening.Cash {
		cashIdx[CashKey(c.Account, c.Currency)] = i
	}
	for _, c := range imp.Cash {
		ck := CashKey(c.Account, c.Currency)
		if idx, ok := cashIdx[ck]; ok {
			candidate.Opening.Cash[idx] = c
		} else {
			cashIdx[ck] = len(candidate.Opening.Cash)
			candidate.Opening.Cash = append(candidate.Opening.Cash, c)
		}
	}

	posIdx := make(map[string]int, len(candidate.Opening.Positions))
	for i, p := range candidate.Opening.Positions {
		posIdx[PositionKey(p.Account, p.SymbolKey)] = i
	}
	for _, p := range imp.Positions {
		p.ImportedAt = nowStr
		if imp.SnapshotTimeKnown && imp.SnapshotTime != "" {
			p.SnapshotTime = imp.SnapshotTime
		}
		pk := PositionKey(p.Account, p.SymbolKey)
		if idx, ok := posIdx[pk]; ok {
			existing := candidate.Opening.Positions[idx]
			p.ID = existing.ID
			candidate.Opening.Positions[idx] = p
		} else {
			posIdx[pk] = len(candidate.Opening.Positions)
			candidate.Opening.Positions = append(candidate.Opening.Positions, p)
		}
	}

	if imp.BatchID != "" && !preview.SameBatchAlready {
		candidate.ImportBatches = append(candidate.ImportBatches, imp.BatchID)
	}

	// Add opening audit entries (idempotent per batch if not already added)
	if !preview.SameBatchAlready || hasChanges {
		for _, p := range imp.Positions {
			seq := s.nextSeq(&candidate)
			note := "期初截图导入（推算成本来源: 截图推算，原估值时间待补）"
			if p.CostOrig != "" {
				note = fmt.Sprintf("期初截图导入（推算成本 %s，来源: 截图推算，原估值时间待补）", p.CostOrig)
			}
			candidate.Audits = append(candidate.Audits, AuditRecord{
				ID:         s.nextAuditID("openpos", seq),
				Seq:        seq,
				Type:       TxOpeningImport,
				Account:    p.Account,
				OccurredAt: p.SnapshotTime,
				RecordedAt: nowStr,
				Market:     p.Market,
				Symbol:     p.Symbol,
				Code:       p.Code,
				Name:       p.Name,
				Currency:   p.Currency,
				Status:     "期初导入",
				Note:       note,
			})
		}
		for _, c := range imp.Cash {
			seq := s.nextSeq(&candidate)
			cnyDelta := ""
			if c.Currency == "CNY" {
				cnyDelta = c.Amount
			}
			candidate.Audits = append(candidate.Audits, AuditRecord{
				ID:            s.nextAuditID("opencash", seq),
				Seq:           seq,
				Type:          TxOpeningImport,
				Account:       c.Account,
				OccurredAt:    imp.SnapshotTime,
				RecordedAt:    nowStr,
				Market:        MarketCash,
				Name:          firstNonEmpty(c.Name, c.Account+"账户现金"),
				Currency:      c.Currency,
				CashDeltaOrig: c.Amount,
				CashDeltaCNY:  cnyDelta,
				Status:        "期初导入",
				Note:          "期初账户现金余额导入",
			})
		}
	}

	if err := s.commitLocked(candidate); err != nil {
		return preview, err
	}
	s.syncHistoryAfterMutationLocked(preLedger, "", nil, "")
	return preview, nil
}

func (s *Service) PreviewTransaction(tx Transaction) MutationPreview {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return MutationPreview{Valid: false, Error: s.loadErr}
	}
	return s.previewTxLocked(s.ledger, tx, false)
}

func (s *Service) PreviewEditTransaction(tx Transaction) MutationPreview {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return MutationPreview{Valid: false, Error: s.loadErr}
	}
	return s.previewTxLocked(s.ledger, tx, true)
}

func (s *Service) previewTxLocked(base Ledger, tx Transaction, isEdit bool) MutationPreview {
	if BookkeepingEntryID(tx.ID) != "" {
		return MutationPreview{Valid: false, Error: errManagedByBookkeeping.Error()}
	}
	before, err := Replay(base)
	if err != nil {
		return MutationPreview{Valid: false, Error: err.Error()}
	}
	candidate := cloneLedger(base)
	nowStr := FormatSortableTime(s.nowFn())
	if strings.TrimSpace(tx.OccurredAt) == "" {
		tx.OccurredAt = nowStr
	}
	if strings.TrimSpace(tx.RecordedAt) == "" {
		tx.RecordedAt = nowStr
	}
	tx.Account = strings.TrimSpace(tx.Account)
	tx.Currency = strings.ToUpper(strings.TrimSpace(tx.Currency))
	if tx.Currency == "" {
		tx.Currency = "CNY"
	}
	if tx.Type == TxBuy || tx.Type == TxSell {
		if info, err := NormalizeSymbol(tx.Market, firstNonEmpty(tx.Symbol, tx.Code)); err == nil {
			tx.Market, tx.Symbol, tx.Code, tx.Currency = info.Market, info.Symbol, info.Code, info.Currency
			tx.SymbolKey = SymbolKeyFor(tx.Account, info.Symbol, tx.Name)
		}
	}

	if isEdit {
		found := false
		for i := range candidate.Transactions {
			if candidate.Transactions[i].ID == tx.ID {
				tx.Seq = candidate.Transactions[i].Seq
				tx.RecordedAt = candidate.Transactions[i].RecordedAt
				tx.CorrectedAt = nowStr
				candidate.Transactions[i] = tx
				found = true
				break
			}
		}
		if !found {
			return MutationPreview{Valid: false, Error: fmt.Sprintf("未找到待纠错交易 (%s)", tx.ID)}
		}
	} else {
		if tx.ID != "" {
			for _, existing := range candidate.Transactions {
				if existing.ID == tx.ID {
					return MutationPreview{Valid: false, Error: ErrDuplicateTransaction.Error()}
				}
			}
		} else {
			tx.ID = "preview-tx"
		}
		tx.Seq = candidate.NextSeq + 1
		candidate.Transactions = append(candidate.Transactions, tx)
	}

	after, err := Replay(candidate)
	if err != nil {
		return MutationPreview{Valid: false, Error: err.Error(), Account: tx.Account, Currency: tx.Currency, Symbol: tx.Symbol}
	}

	ck := CashKey(tx.Account, tx.Currency)
	cBefore := zeroRat()
	if b, ok := before.Cash[ck]; ok {
		cBefore = b
	}
	cAfter := zeroRat()
	if a, ok := after.Cash[ck]; ok {
		cAfter = a
	}
	cDelta := new(big.Rat).Sub(cAfter, cBefore)

	out := MutationPreview{
		Valid:      true,
		Account:    tx.Account,
		Currency:   tx.Currency,
		Symbol:     tx.Symbol,
		Name:       tx.Name,
		CashBefore: RatFloatRounded(cBefore, 2),
		CashAfter:  RatFloatRounded(cAfter, 2),
		CashDelta:  RatFloatRounded(cDelta, 2),
	}

	if tx.Type == TxFXTransfer {
		toCur := strings.ToUpper(strings.TrimSpace(tx.ToCurrency))
		tk := CashKey(tx.Account, toCur)
		tb := zeroRat()
		if b, ok := before.Cash[tk]; ok {
			tb = b
		}
		ta := zeroRat()
		if a, ok := after.Cash[tk]; ok {
			ta = a
		}
		td := new(big.Rat).Sub(ta, tb)
		tbF, taF, tdF := RatFloatRounded(tb, 2), RatFloatRounded(ta, 2), RatFloatRounded(td, 2)
		out.ToCurrency = toCur
		out.ToCashBefore, out.ToCashAfter, out.ToCashDelta = &tbF, &taF, &tdF
	}

	if tx.Type == TxBuy || tx.Type == TxSell {
		pk := PositionKey(tx.Account, SymbolKeyFor(tx.Account, tx.Symbol, tx.Name))
		sb, cb := zeroRat(), zeroRat()
		if p, ok := before.Positions[pk]; ok && p.SharesKnown {
			sb = p.SharesRat
			cb = p.CostOrigRat
		}
		sa, ca := zeroRat(), zeroRat()
		if p, ok := after.Positions[pk]; ok && p.SharesKnown {
			sa = p.SharesRat
			ca = p.CostOrigRat
			if out.Name == "" {
				out.Name = p.Name
			}
		}
		sd := new(big.Rat).Sub(sa, sb)
		sbF, saF, sdF := RatFloat(sb), RatFloat(sa), RatFloat(sd)
		cbF, caF := RatFloatRounded(cb, 2), RatFloatRounded(ca, 2)
		out.SharesBefore, out.SharesAfter, out.SharesDelta = &sbF, &saF, &sdF
		out.CostBefore, out.CostAfter = &cbF, &caF
		if tx.Type == TxSell {
			for _, tv := range after.TxViews {
				if tv.ID == tx.ID {
					out.RealizedPnLOrig = tv.RealizedPnLOrig
					out.RealizedPnLCNY = tv.RealizedPnLCNY
					break
				}
			}
		}
	}
	return out
}

func earliestBeijingDateStr(times ...string) string {
	earliest := ""
	for _, raw := range times {
		t, err := ParseTimeFlexible(raw)
		if err != nil {
			continue
		}
		d := ToBeijingDate(t)
		if earliest == "" || d < earliest {
			earliest = d
		}
	}
	return earliest
}

func (s *Service) ApplyTransaction(tx Transaction) (TransactionView, error) {
	if BookkeepingEntryID(tx.ID) != "" {
		return TransactionView{}, errManagedByBookkeeping
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.applyTransactionLocked(tx)
}

func (s *Service) applyTransactionLocked(tx Transaction) (TransactionView, error) {
	if s.loadErr != "" {
		return TransactionView{}, errors.New(s.loadErr)
	}
	nowStr := FormatSortableTime(s.nowFn())
	tx.Account = strings.TrimSpace(tx.Account)
	tx.Currency = strings.ToUpper(strings.TrimSpace(tx.Currency))
	if tx.Currency == "" {
		tx.Currency = "CNY"
	}
	if strings.TrimSpace(tx.OccurredAt) == "" {
		tx.OccurredAt = nowStr
	}
	tx.RecordedAt = nowStr

	preLedger := cloneLedger(s.ledger)
	candidate := cloneLedger(s.ledger)
	if strings.TrimSpace(tx.ID) != "" {
		for _, existing := range candidate.Transactions {
			if existing.ID == tx.ID {
				return TransactionView{}, fmt.Errorf("%w (%s)", ErrDuplicateTransaction, tx.ID)
			}
		}
	}
	seq := s.nextSeq(&candidate)
	if strings.TrimSpace(tx.ID) == "" {
		tx.ID = s.nextAuditID("tx", seq)
	}
	tx.Seq = seq
	if tx.Type == TxBuy || tx.Type == TxSell {
		info, err := NormalizeSymbol(tx.Market, firstNonEmpty(tx.Symbol, tx.Code))
		if err != nil {
			return TransactionView{}, err
		}
		tx.Market, tx.Symbol, tx.Code, tx.Currency = info.Market, info.Symbol, info.Code, info.Currency
		tx.SymbolKey = SymbolKeyFor(tx.Account, info.Symbol, tx.Name)
	}
	candidate.Transactions = append(candidate.Transactions, tx)
	if err := s.commitLocked(candidate); err != nil {
		return TransactionView{}, err
	}
	s.syncHistoryAfterMutationLocked(preLedger, earliestBeijingDateStr(tx.OccurredAt), &tx, "")
	state, _ := Replay(s.ledger)
	for _, tv := range state.TxViews {
		if tv.ID == tx.ID {
			return tv, nil
		}
	}
	return TransactionView{ID: tx.ID}, nil
}

func (s *Service) ApplyEditTransaction(tx Transaction) (TransactionView, error) {
	if BookkeepingEntryID(tx.ID) != "" {
		return TransactionView{}, errManagedByBookkeeping
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.editTransactionLocked(tx)
}

func (s *Service) editTransactionLocked(tx Transaction) (TransactionView, error) {
	if s.loadErr != "" {
		return TransactionView{}, errors.New(s.loadErr)
	}
	if strings.TrimSpace(tx.ID) == "" {
		return TransactionView{}, fmt.Errorf("缺少待纠错交易 ID")
	}
	nowStr := FormatSortableTime(s.nowFn())
	preLedger := cloneLedger(s.ledger)
	candidate := cloneLedger(s.ledger)
	idx := -1
	for i := range candidate.Transactions {
		if candidate.Transactions[i].ID == tx.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return TransactionView{}, fmt.Errorf("未找到交易记录: %s", tx.ID)
	}
	prev := candidate.Transactions[idx]
	tx.Seq = prev.Seq
	tx.RecordedAt = prev.RecordedAt
	tx.CorrectedAt = nowStr
	tx.Account = strings.TrimSpace(tx.Account)
	tx.Currency = strings.ToUpper(strings.TrimSpace(tx.Currency))
	if tx.Currency == "" {
		tx.Currency = prev.Currency
	}
	if strings.TrimSpace(tx.OccurredAt) == "" {
		tx.OccurredAt = prev.OccurredAt
	}
	if tx.Type == TxBuy || tx.Type == TxSell {
		info, err := NormalizeSymbol(tx.Market, firstNonEmpty(tx.Symbol, tx.Code))
		if err != nil {
			return TransactionView{}, err
		}
		tx.Market, tx.Symbol, tx.Code, tx.Currency = info.Market, info.Symbol, info.Code, info.Currency
		tx.SymbolKey = SymbolKeyFor(tx.Account, info.Symbol, tx.Name)
	}
	candidate.Transactions[idx] = tx

	cSeq := s.nextSeq(&candidate)
	note := strings.TrimSpace(tx.CorrectionNote)
	if note == "" {
		note = fmt.Sprintf("纠错重算原交易 %s (%s)", prev.ID, txTypeLabel(prev.Type))
	}
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("corr", cSeq),
		Seq:        cSeq,
		Type:       TxCorrection,
		Account:    tx.Account,
		OccurredAt: tx.OccurredAt,
		RecordedAt: nowStr,
		Market:     tx.Market,
		Symbol:     tx.Symbol,
		Code:       tx.Code,
		Name:       tx.Name,
		Currency:   tx.Currency,
		Status:     "已纠错",
		Note:       note,
	})

	if err := s.commitLocked(candidate); err != nil {
		return TransactionView{}, err
	}
	s.syncHistoryAfterMutationLocked(preLedger, earliestBeijingDateStr(prev.OccurredAt, tx.OccurredAt), &tx, tx.ID)
	state, _ := Replay(s.ledger)
	for _, tv := range state.TxViews {
		if tv.ID == tx.ID {
			return tv, nil
		}
	}
	return TransactionView{ID: tx.ID}, nil
}

func (s *Service) DeleteTransaction(txID string) error {
	if BookkeepingEntryID(txID) != "" {
		return errManagedByBookkeeping
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deleteTransactionLocked(txID)
}

func (s *Service) deleteTransactionLocked(txID string) error {
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	preLedger := cloneLedger(s.ledger)
	candidate := cloneLedger(s.ledger)
	idx := -1
	for i, tx := range candidate.Transactions {
		if tx.ID == txID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到交易记录: %s", txID)
	}
	removed := candidate.Transactions[idx]
	candidate.Transactions = append(candidate.Transactions[:idx], candidate.Transactions[idx+1:]...)
	seq := s.nextSeq(&candidate)
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("del", seq),
		Seq:        seq,
		Type:       TxCorrection,
		Account:    removed.Account,
		OccurredAt: removed.OccurredAt,
		RecordedAt: FormatSortableTime(s.nowFn()),
		Market:     removed.Market,
		Symbol:     removed.Symbol,
		Code:       removed.Code,
		Name:       removed.Name,
		Currency:   removed.Currency,
		Status:     "已撤销",
		Note:       fmt.Sprintf("撤销原记录 %s (%s)", removed.ID, txTypeLabel(removed.Type)),
	})
	if err := s.commitLocked(candidate); err != nil {
		return err
	}
	s.syncHistoryAfterMutationLocked(preLedger, earliestBeijingDateStr(removed.OccurredAt), nil, txID)
	return nil
}

func (s *Service) commitAndSyncAllLocked(candidate Ledger) error {
	preLedger := cloneLedger(s.ledger)
	if err := s.commitLocked(candidate); err != nil {
		return err
	}
	s.syncHistoryAfterMutationLocked(preLedger, "", nil, "")
	return nil
}

func (s *Service) DeletePosition(req DeletePositionRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	state, err := Replay(s.ledger)
	if err != nil {
		return err
	}
	var target *ComputedPosition
	for _, pk := range state.PositionOrder {
		cp := state.Positions[pk]
		if (req.PositionID != "" && cp.ID == req.PositionID) ||
			(req.Account != "" && req.SymbolKey != "" && cp.Account == req.Account && cp.SymbolKey == req.SymbolKey) {
			target = cp
			break
		}
	}
	if target == nil {
		return fmt.Errorf("未找到待删除的持仓")
	}

	candidate := cloneLedger(s.ledger)
	tradeCount := 0
	var keptTxs []Transaction
	for _, tx := range candidate.Transactions {
		sameKey := tx.Account == target.Account && (tx.SymbolKey == target.SymbolKey || (target.Symbol != "" && tx.Symbol == target.Symbol))
		if sameKey && (tx.Type == TxBuy || tx.Type == TxSell) {
			tradeCount++
			if !req.DeleteTrades {
				keptTxs = append(keptTxs, tx)
			}
			continue
		}
		if sameKey && tx.Type == TxManualValuation {
			continue
		}
		keptTxs = append(keptTxs, tx)
	}
	if tradeCount > 0 && !req.DeleteTrades {
		return fmt.Errorf("该标的包含 %d 笔买卖记录；若实际已清仓请使用「卖出」，若确认撤销录入请选择连同交易一并删除", tradeCount)
	}
	candidate.Transactions = keptTxs

	var keptOpening []OpeningPosition
	for _, p := range candidate.Opening.Positions {
		if p.ID == target.ID || (p.Account == target.Account && p.SymbolKey == target.SymbolKey) {
			continue
		}
		keptOpening = append(keptOpening, p)
	}
	candidate.Opening.Positions = keptOpening

	nowStr := FormatSortableTime(s.nowFn())
	seq := s.nextSeq(&candidate)
	note := fmt.Sprintf("删除持仓「%s」", target.Name)
	if tradeCount > 0 {
		note += fmt.Sprintf("（并撤销关联 %d 笔买卖记录，重算账户现金）", tradeCount)
	}
	if strings.TrimSpace(req.Note) != "" {
		note += " — " + strings.TrimSpace(req.Note)
	}
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("delpos", seq),
		Seq:        seq,
		Type:       TxCorrection,
		Account:    target.Account,
		OccurredAt: nowStr,
		RecordedAt: nowStr,
		Market:     target.Market,
		Symbol:     target.Symbol,
		Code:       target.Code,
		Name:       target.Name,
		Currency:   target.Currency,
		Status:     "已删除持仓",
		Note:       note,
	})
	return s.commitAndSyncAllLocked(candidate)
}

func archiveManualValuationsLocked(nextSeq func(*Ledger) int64, candidate *Ledger, account string, symbolKeys []string, displayName, status, noteFmt string) {
	matchKey := make(map[string]bool, len(symbolKeys))
	for _, k := range symbolKeys {
		if strings.TrimSpace(k) != "" {
			matchKey[k] = true
		}
	}
	var kept []Transaction
	for _, tx := range candidate.Transactions {
		if tx.Type == TxManualValuation && tx.Account == account && matchKey[tx.SymbolKey] {
			seq := nextSeq(candidate)
			candidate.Audits = append(candidate.Audits, AuditRecord{
				ID:         tx.ID + "-archived",
				Seq:        seq,
				Type:       TxManualValuation,
				Account:    tx.Account,
				OccurredAt: tx.OccurredAt,
				RecordedAt: tx.RecordedAt,
				Market:     MarketManual,
				Name:       displayName,
				Currency:   tx.Currency,
				Status:     status,
				Note:       fmt.Sprintf(noteFmt, tx.Amount),
			})
			continue
		}
		kept = append(kept, tx)
	}
	candidate.Transactions = kept
}

func (s *Service) SupplementOpeningPosition(req SupplementRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	candidate := cloneLedger(s.ledger)
	idx := -1
	for i, p := range candidate.Opening.Positions {
		if p.ID == req.PositionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到对应的期初持仓 (%s)", req.PositionID)
	}
	p := candidate.Opening.Positions[idx]
	oldKey := p.SymbolKey
	nowStr := FormatSortableTime(s.nowFn())
	var changes []string

	if strings.TrimSpace(req.Name) != "" && strings.TrimSpace(req.Name) != p.Name {
		p.Name = strings.TrimSpace(req.Name)
		changes = append(changes, "更新名称")
	}

	// Optional upgrade from manual uncoded holding to coded holding
	if strings.TrimSpace(req.Code) != "" && p.Symbol == "" {
		info, err := NormalizeSymbol(req.Market, req.Code)
		if err != nil {
			return err
		}
		if info.Market == MarketManual {
			return fmt.Errorf("请填写有效证券代码")
		}
		newKey := SymbolKeyFor(p.Account, info.Symbol, p.Name)
		for j, other := range candidate.Opening.Positions {
			if j != idx && PositionKey(other.Account, other.SymbolKey) == PositionKey(p.Account, newKey) {
				return fmt.Errorf("账户 %s 已存在相同标的 %s", p.Account, info.Symbol)
			}
		}
		p.Market = info.Market
		p.Code = info.Code
		p.Symbol = info.Symbol
		p.SymbolKey = newKey
		p.Currency = info.Currency
		changes = append(changes, "关联代码 "+info.Symbol)
	}

	if strings.TrimSpace(req.Shares) != "" {
		sh, err := ParseDecimal(req.Shares)
		if err != nil || sh.Sign() <= 0 {
			return fmt.Errorf("实际份额必须大于 0")
		}
		p.Shares = FormatPlain(sh, 6)
		p.ValuationMode = ModeLive
		// Actual shares take precedence over benchmark estimate.
		p.BenchmarkSymbol = ""
		p.BenchmarkMarketValue = ""
		p.BenchmarkPrice = ""
		p.BenchmarkTime = ""
		p.BenchmarkSharesUnchanged = false
		p.BenchmarkSeq = 0
		changes = append(changes, "补录份额 "+p.Shares)
	}

	if req.OverrideCost {
		var newCost *big.Rat
		if strings.TrimSpace(req.CostOrig) != "" {
			r, err := ParseDecimal(req.CostOrig)
			if err != nil || r.Sign() < 0 {
				return fmt.Errorf("校正总成本无效")
			}
			newCost = r
		} else if strings.TrimSpace(req.AvgCostOrig) != "" {
			if strings.TrimSpace(p.Shares) == "" {
				return fmt.Errorf("按含费平均成本换算时须同时提供实际份额")
			}
			avg, err := ParseDecimal(req.AvgCostOrig)
			sh, _ := ParseDecimal(p.Shares)
			if err != nil || avg.Sign() < 0 {
				return fmt.Errorf("含费平均成本无效")
			}
			newCost = new(big.Rat).Mul(avg, sh)
		} else {
			return fmt.Errorf("请填写校正总成本或含费平均成本")
		}
		p.CostOrig = FormatPlain(newCost, 6)
		if p.Currency == "CNY" {
			p.CostCNY = p.CostOrig
		}
		if req.CostSource != "" {
			p.CostSource = req.CostSource
		} else {
			p.CostSource = CostUserCorrected
		}
		changes = append(changes, "校正成本 "+p.CostOrig)
	}

	if p.Currency == "USD" {
		if strings.TrimSpace(req.CostFXRate) != "" {
			fx, err := ParseDecimal(req.CostFXRate)
			if err != nil || fx.Sign() <= 0 {
				return fmt.Errorf("历史成本汇率必须大于 0")
			}
			p.CostFXRate = FormatPlain(fx, 6)
			p.CostFXSource = firstNonEmpty(req.CostFXSource, "用户补录历史汇率")
			p.CostFXTime = firstNonEmpty(req.CostFXTime, nowStr)
			if strings.TrimSpace(p.CostOrig) != "" {
				orig, _ := ParseDecimal(p.CostOrig)
				p.CostCNY = FormatPlain(new(big.Rat).Mul(orig, fx), 6)
			}
			changes = append(changes, "补录历史汇率 "+p.CostFXRate)
		} else if strings.TrimSpace(req.CostCNY) != "" {
			cny, err := ParseDecimal(req.CostCNY)
			if err != nil || cny.Sign() < 0 {
				return fmt.Errorf("人民币历史成本无效")
			}
			p.CostCNY = FormatPlain(cny, 6)
			if strings.TrimSpace(p.CostOrig) != "" {
				orig, _ := ParseDecimal(p.CostOrig)
				if orig.Sign() > 0 {
					eqFX := new(big.Rat).Quo(cny, orig)
					p.CostFXRate = FormatPlain(eqFX, 6)
					p.CostFXSource = firstNonEmpty(req.CostFXSource, "由人民币历史成本推算")
					p.CostFXTime = firstNonEmpty(req.CostFXTime, nowStr)
				}
			}
			changes = append(changes, "补录人民币历史成本 "+p.CostCNY)
		}
	}

	if req.ClearBenchmark {
		p.BenchmarkSymbol = ""
		p.BenchmarkMarketValue = ""
		p.BenchmarkPrice = ""
		p.BenchmarkTime = ""
		p.BenchmarkSharesUnchanged = false
		p.BenchmarkSeq = 0
		if strings.TrimSpace(p.Shares) == "" {
			if strings.TrimSpace(p.ManualMarketValue) != "" {
				p.ValuationMode = ModeManual
			} else {
				p.ValuationMode = ModeSnapshot
			}
		}
		changes = append(changes, "清除基准估算")
	} else if req.SetBenchmark {
		if strings.TrimSpace(p.Shares) != "" {
			return fmt.Errorf("该持仓已有实际份额，优先按「份额 × 最新有效价」估值")
		}
		benchSym := ""
		if strings.TrimSpace(req.BenchmarkSymbol) != "" {
			info, err := NormalizeSymbol("", req.BenchmarkSymbol)
			if err != nil || info.Market == MarketManual {
				return fmt.Errorf("基准跟踪代码无效（可填如 QQQ / 159632 / 000001）")
			}
			benchSym = info.Symbol
		} else {
			benchSym = firstNonEmpty(p.BenchmarkSymbol, p.Symbol)
		}
		if benchSym == "" {
			return fmt.Errorf("请填写要跟踪的行情代码（如 QQQ）")
		}
		for _, tx := range candidate.Transactions {
			if tx.Account == p.Account && tx.Symbol == p.Symbol && p.Symbol != "" && (tx.Type == TxBuy || tx.Type == TxSell) {
				return fmt.Errorf("已发生买卖交易的标的须补录实际份额，不可使用基准价估算")
			}
		}
		if !req.BenchmarkSharesUnchanged {
			return fmt.Errorf("启用基准价估算须确认期间份额未发生变化")
		}
		bmv, err := ParseDecimal(req.BenchmarkMarketValue)
		if err != nil || bmv.Sign() <= 0 {
			return fmt.Errorf("基准市值必须大于 0")
		}
		bp, err := ParseDecimal(req.BenchmarkPrice)
		if err != nil || bp.Sign() <= 0 {
			return fmt.Errorf("基准报价必须大于 0")
		}
		bt, err := ParseTimeFlexible(req.BenchmarkTime)
		if err != nil {
			return fmt.Errorf("请填写有效的基准时间: %w", err)
		}
		p.BenchmarkSymbol = benchSym
		p.BenchmarkMarketValue = FormatPlain(bmv, 6)
		p.BenchmarkPrice = FormatPlain(bp, 6)
		p.BenchmarkTime = FormatSortableTime(bt)
		p.BenchmarkSharesUnchanged = true
		p.ValuationMode = ModeBenchmark
		changes = append(changes, fmt.Sprintf("基准估算(跟踪 %s，基准市值 %s / 基准价 %s)", benchSym, p.BenchmarkMarketValue, p.BenchmarkPrice))
	}

	seq := s.nextSeq(&candidate)
	if req.SetBenchmark {
		p.BenchmarkSeq = seq
	}
	if strings.TrimSpace(req.Shares) != "" {
		archiveManualValuationsLocked(s.nextSeq, &candidate, p.Account, []string{oldKey, p.SymbolKey}, p.Name, "补录份额前历史估值", "补录实际份额前手工估值 %s（已改按份额与行情估值）")
	} else if oldKey != p.SymbolKey {
		for i := range candidate.Transactions {
			if candidate.Transactions[i].Type == TxManualValuation && candidate.Transactions[i].Account == p.Account && candidate.Transactions[i].SymbolKey == oldKey {
				candidate.Transactions[i].SymbolKey = p.SymbolKey
			}
		}
	}
	candidate.Opening.Positions[idx] = p
	note := strings.Join(changes, "；")
	if req.Note != "" {
		if note != "" {
			note += " — "
		}
		note += req.Note
	}
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("adj", seq),
		Seq:        seq,
		Type:       TxOpeningAdjust,
		Account:    p.Account,
		OccurredAt: nowStr,
		RecordedAt: nowStr,
		Market:     p.Market,
		Symbol:     p.Symbol,
		Code:       p.Code,
		Name:       p.Name,
		Currency:   p.Currency,
		Quantity:   p.Shares,
		FXRate:     p.CostFXRate,
		FXSource:   p.CostFXSource,
		Status:     "期初补录",
		Note:       note,
	})
	return s.commitAndSyncAllLocked(candidate)
}

func (s *Service) SetOpeningNetInvested(known bool, amount string, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	candidate := cloneLedger(s.ledger)
	if known {
		r, err := ParseDecimal(amount)
		if err != nil {
			return fmt.Errorf("期初净投入金额无效: %w", err)
		}
		candidate.Opening.NetInvestedKnown = true
		candidate.Opening.NetInvestedCNY = FormatPlain(r, 6)
	} else {
		candidate.Opening.NetInvestedKnown = false
		candidate.Opening.NetInvestedCNY = ""
	}
	candidate.Opening.NetInvestedNote = strings.TrimSpace(note)

	nowStr := FormatSortableTime(s.nowFn())
	seq := s.nextSeq(&candidate)
	msg := "标记期初累计净投入为待补录"
	if known {
		msg = fmt.Sprintf("补录期初累计净投入 %s CNY", candidate.Opening.NetInvestedCNY)
	}
	if note != "" {
		msg += " — " + note
	}
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("net", seq),
		Seq:        seq,
		Type:       TxOpeningAdjust,
		Account:    "全部账户",
		OccurredAt: nowStr,
		RecordedAt: nowStr,
		Currency:   "CNY",
		Status:     "净投入更新",
		Note:       msg,
	})
	// This changes the account return basis only. Stored market valuations
	// and today's intraday samples are still valid.
	previousRevision := s.ledger.Revision
	if err := s.commitLocked(candidate); err != nil {
		return err
	}
	if s.history != nil {
		today := ToBeijingDate(s.nowFn())
		if day, ok := s.history.Days[today]; ok && day.LedgerRevision == previousRevision {
			day.LedgerRevision = s.ledger.Revision
			s.history.Days[today] = day
			s.historyDirty = true
		}
	}
	return nil
}

func (s *Service) SplitManualPosition(req SplitManualRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	if len(req.Items) == 0 {
		return fmt.Errorf("请至少填写一条拆分明细")
	}
	candidate := cloneLedger(s.ledger)
	idx := -1
	for i, p := range candidate.Opening.Positions {
		if p.ID == req.PositionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("未找到待拆分的持仓 (%s)", req.PositionID)
	}
	orig := candidate.Opening.Positions[idx]
	if orig.Symbol != "" {
		return fmt.Errorf("仅支持对无代码手工汇总持仓执行拆分")
	}
	for _, tx := range candidate.Transactions {
		if tx.Account == orig.Account && tx.SymbolKey == orig.SymbolKey && (tx.Type == TxBuy || tx.Type == TxSell) {
			return fmt.Errorf("该汇总项已有交易记录，不能直接拆分")
		}
	}

	nowStr := FormatSortableTime(s.nowFn())
	existingKeys := make(map[string]bool)
	for i, p := range candidate.Opening.Positions {
		if i != idx {
			existingKeys[PositionKey(p.Account, p.SymbolKey)] = true
		}
	}

	replacements := make([]OpeningPosition, 0, len(req.Items))
	for i, item := range req.Items {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			return fmt.Errorf("第 %d 条拆分明细缺少标的名称", i+1)
		}
		np := OpeningPosition{
			ID:         fmt.Sprintf("%s-split-%d-%d", orig.ID, s.nowFn().Unix(), i+1),
			Account:    orig.Account,
			Name:       name,
			Currency:   orig.Currency,
			CostSource: CostUserCorrected,
			ImportedAt: orig.ImportedAt,
		}
		if strings.TrimSpace(item.Code) != "" {
			info, err := NormalizeSymbol(item.Market, item.Code)
			if err != nil {
				return fmt.Errorf("明细 %s 代码无效: %w", name, err)
			}
			np.Market = info.Market
			np.Code = info.Code
			np.Symbol = info.Symbol
			np.Currency = info.Currency
		} else {
			np.Market = MarketManual
		}
		np.SymbolKey = SymbolKeyFor(orig.Account, np.Symbol, np.Name)
		pk := PositionKey(orig.Account, np.SymbolKey)
		if existingKeys[pk] {
			return fmt.Errorf("拆分明细 %s 与现有持仓重复", name)
		}
		existingKeys[pk] = true

		if strings.TrimSpace(item.Shares) != "" {
			sh, err := ParseDecimal(item.Shares)
			if err != nil || sh.Sign() <= 0 {
				return fmt.Errorf("明细 %s 份额必须大于 0", name)
			}
			np.Shares = FormatPlain(sh, 6)
			np.ValuationMode = ModeLive
		} else {
			mv, err := ParseDecimal(item.ManualMV)
			if err != nil || mv.Sign() < 0 {
				return fmt.Errorf("明细 %s 无份额时须填写有效的手工市值", name)
			}
			np.ManualMarketValue = FormatPlain(mv, 6)
			np.ManualValuedAt = firstNonEmpty(FormatSortableTimeStr(item.ManualValued), nowStr)
			np.ValuationMode = ModeManual
		}

		if strings.TrimSpace(item.CostOrig) != "" {
			c, err := ParseDecimal(item.CostOrig)
			if err != nil {
				return fmt.Errorf("明细 %s 成本无效", name)
			}
			np.CostOrig = FormatPlain(c, 6)
		} else if strings.TrimSpace(item.AvgCostOrig) != "" && np.Shares != "" {
			avg, err := ParseDecimal(item.AvgCostOrig)
			sh, _ := ParseDecimal(np.Shares)
			if err != nil {
				return fmt.Errorf("明细 %s 平均成本无效", name)
			}
			np.CostOrig = FormatPlain(new(big.Rat).Mul(avg, sh), 6)
		}
		if np.Currency == "CNY" {
			np.CostCNY = np.CostOrig
		} else {
			if strings.TrimSpace(item.CostFXRate) != "" && np.CostOrig != "" {
				fx, err := ParseDecimal(item.CostFXRate)
				if err != nil || fx.Sign() <= 0 {
					return fmt.Errorf("明细 %s 历史汇率无效", name)
				}
				origCost, _ := ParseDecimal(np.CostOrig)
				np.CostFXRate = FormatPlain(fx, 6)
				np.CostCNY = FormatPlain(new(big.Rat).Mul(origCost, fx), 6)
			} else if strings.TrimSpace(item.CostCNY) != "" {
				cny, err := ParseDecimal(item.CostCNY)
				if err != nil {
					return fmt.Errorf("明细 %s 人民币历史成本无效", name)
				}
				np.CostCNY = FormatPlain(cny, 6)
			}
		}
		replacements = append(replacements, np)
	}

	// Replace the summary row in place so the asset is only counted once.
	updated := make([]OpeningPosition, 0, len(candidate.Opening.Positions)-1+len(replacements))
	updated = append(updated, candidate.Opening.Positions[:idx]...)
	updated = append(updated, replacements...)
	updated = append(updated, candidate.Opening.Positions[idx+1:]...)
	candidate.Opening.Positions = updated

	archiveManualValuationsLocked(s.nextSeq, &candidate, orig.Account, []string{orig.SymbolKey}, orig.Name, "拆分前历史估值", "拆分前手工估值 %s（原汇总项已由明细替换）")

	seq := s.nextSeq(&candidate)
	candidate.Audits = append(candidate.Audits, AuditRecord{
		ID:         s.nextAuditID("split", seq),
		Seq:        seq,
		Type:       TxSplitReplace,
		Account:    orig.Account,
		OccurredAt: nowStr,
		RecordedAt: nowStr,
		Market:     MarketManual,
		Name:       orig.Name,
		Currency:   orig.Currency,
		Status:     "已拆分替换",
		Note:       fmt.Sprintf("将汇总持仓「%s」拆分为 %d 笔明细（原汇总已移除，仅计一次）", orig.Name, len(replacements)),
	})
	return s.commitAndSyncAllLocked(candidate)
}

func (s *Service) AddOpeningDirect(req AddOpeningRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != "" {
		return errors.New(s.loadErr)
	}
	acc := strings.TrimSpace(req.Account)
	if acc == "" {
		acc = DefaultAccountName
	}
	nowStr := FormatSortableTime(s.nowFn())
	candidate := cloneLedger(s.ledger)

	if req.SetNetInvested {
		if req.NetInvestedKnown {
			r, err := ParseDecimal(req.NetInvestedCNY)
			if err != nil {
				return fmt.Errorf("期初净投入无效: %w", err)
			}
			candidate.Opening.NetInvestedKnown = true
			candidate.Opening.NetInvestedCNY = FormatPlain(r, 6)
		} else {
			candidate.Opening.NetInvestedKnown = false
			candidate.Opening.NetInvestedCNY = ""
		}
		candidate.Opening.NetInvestedNote = strings.TrimSpace(req.NetInvestedNote)
	}

	if strings.TrimSpace(req.CashAmount) != "" {
		cur := strings.ToUpper(strings.TrimSpace(req.CashCurrency))
		if cur == "" {
			cur = "CNY"
		}
		amt, err := ParseDecimal(req.CashAmount)
		if err != nil || amt.Sign() < 0 {
			return fmt.Errorf("期初现金金额无效")
		}
		found := false
		for i, c := range candidate.Opening.Cash {
			if c.Account == acc && c.Currency == cur {
				prev, _ := ParseDecimal(c.Amount)
				candidate.Opening.Cash[i].Amount = FormatPlain(new(big.Rat).Add(prev, amt), 6)
				found = true
				break
			}
		}
		if !found {
			candidate.Opening.Cash = append(candidate.Opening.Cash, OpeningCash{
				Account:  acc,
				Currency: cur,
				Amount:   FormatPlain(amt, 6),
				Name:     strings.TrimSpace(req.CashName),
			})
		}
		seq := s.nextSeq(&candidate)
		cnyDelta := ""
		if cur == "CNY" {
			cnyDelta = FormatPlain(amt, 6)
		}
		candidate.Audits = append(candidate.Audits, AuditRecord{
			ID:            s.nextAuditID("opencash", seq),
			Seq:           seq,
			Type:          TxOpeningEntry,
			Account:       acc,
			OccurredAt:    nowStr,
			RecordedAt:    nowStr,
			Market:        MarketCash,
			Name:          firstNonEmpty(req.CashName, acc+"账户现金"),
			Currency:      cur,
			CashDeltaOrig: FormatPlain(amt, 6),
			CashDeltaCNY:  cnyDelta,
			Status:        "期初建账",
			Note:          firstNonEmpty(req.Note, "期初账户现金建账"),
		})
	}

	if req.AddPosition {
		name := strings.TrimSpace(req.Name)
		var info SymbolInfo
		var err error
		if NormalizeMarketHint(req.Market) == MarketManual || (strings.TrimSpace(req.Code) == "" && strings.TrimSpace(req.SnapshotMarketValue) != "") {
			info = SymbolInfo{Market: MarketManual, Currency: "CNY"}
			if name == "" {
				return fmt.Errorf("无代码手工持仓请填写标的名称")
			}
		} else {
			info, err = NormalizeSymbol(req.Market, req.Code)
			if err != nil {
				return err
			}
			if name == "" {
				name = info.Symbol
			}
		}
		sKey := SymbolKeyFor(acc, info.Symbol, name)
		for _, existing := range candidate.Opening.Positions {
			if PositionKey(existing.Account, existing.SymbolKey) == PositionKey(acc, sKey) {
				return fmt.Errorf("账户 %s 已存在持仓 %s", acc, firstNonEmpty(info.Symbol, name))
			}
		}
		seq := s.nextSeq(&candidate)
		p := OpeningPosition{
			ID:         s.nextAuditID("pos", seq),
			Account:    acc,
			Name:       name,
			Market:     info.Market,
			Code:       info.Code,
			Symbol:     info.Symbol,
			SymbolKey:  sKey,
			Currency:   info.Currency,
			ImportedAt: nowStr,
			Note:       strings.TrimSpace(req.Note),
		}
		if strings.TrimSpace(req.Shares) != "" {
			sh, err := ParseDecimal(req.Shares)
			if err != nil || sh.Sign() <= 0 {
				return fmt.Errorf("持仓数量必须大于 0")
			}
			p.Shares = FormatPlain(sh, 6)
			p.ValuationMode = ModeLive
			p.CostSource = CostOpeningActual
			var costRat *big.Rat
			if strings.TrimSpace(req.CostOrig) != "" {
				costRat, err = ParseDecimal(req.CostOrig)
				if err != nil || costRat.Sign() < 0 {
					return fmt.Errorf("剩余总成本无效")
				}
			} else if strings.TrimSpace(req.AvgCostOrig) != "" {
				avg, err := ParseDecimal(req.AvgCostOrig)
				if err != nil || avg.Sign() < 0 {
					return fmt.Errorf("含费平均成本无效")
				}
				costRat = new(big.Rat).Mul(avg, sh)
			} else {
				return fmt.Errorf("请填写剩余总成本或含费平均成本")
			}
			p.CostOrig = FormatPlain(costRat, 6)
			if p.Currency == "CNY" {
				p.CostCNY = p.CostOrig
			} else {
				if strings.TrimSpace(req.CostFXRate) != "" {
					fx, err := ParseDecimal(req.CostFXRate)
					if err != nil || fx.Sign() <= 0 {
						return fmt.Errorf("历史成本汇率无效")
					}
					p.CostFXRate = FormatPlain(fx, 6)
					p.CostFXSource = firstNonEmpty(req.CostFXSource, "用户建账录入")
					p.CostFXTime = firstNonEmpty(req.CostFXTime, nowStr)
					p.CostCNY = FormatPlain(new(big.Rat).Mul(costRat, fx), 6)
				} else if strings.TrimSpace(req.CostCNY) != "" {
					cny, err := ParseDecimal(req.CostCNY)
					if err != nil || cny.Sign() < 0 {
						return fmt.Errorf("人民币历史总成本无效")
					}
					p.CostCNY = FormatPlain(cny, 6)
					if costRat.Sign() > 0 {
						p.CostFXRate = FormatPlain(new(big.Rat).Quo(cny, costRat), 6)
						p.CostFXSource = firstNonEmpty(req.CostFXSource, "由人民币历史成本推算")
						p.CostFXTime = firstNonEmpty(req.CostFXTime, nowStr)
					}
				}
			}
		} else {
			mv, err := ParseDecimal(req.SnapshotMarketValue)
			if err != nil || mv.Sign() < 0 {
				return fmt.Errorf("快照持仓市值无效")
			}
			p.SnapshotMarketValue = FormatPlain(mv, 6)
			p.SnapshotTime = FormatSortableTimeStr(req.SnapshotTime)
			p.ValuationMode = ModeSnapshot
			p.CostSource = CostInferredSnapshot
			if strings.TrimSpace(req.SnapshotUnrealizedPnL) != "" {
				pnl, err := ParseDecimal(req.SnapshotUnrealizedPnL)
				if err != nil {
					return fmt.Errorf("快照浮盈亏无效")
				}
				p.SnapshotUnrealizedPnL = FormatPlain(pnl, 6)
				costRat := new(big.Rat).Sub(mv, pnl)
				p.CostOrig = FormatPlain(costRat, 6)
			} else if strings.TrimSpace(req.CostOrig) != "" {
				c, err := ParseDecimal(req.CostOrig)
				if err != nil {
					return fmt.Errorf("成本无效")
				}
				p.CostOrig = FormatPlain(c, 6)
			}
			if p.Currency == "CNY" && p.CostOrig != "" {
				p.CostCNY = p.CostOrig
			}
		}
		candidate.Opening.Positions = append(candidate.Opening.Positions, p)
		candidate.Audits = append(candidate.Audits, AuditRecord{
			ID:         s.nextAuditID("openpos", seq),
			Seq:        seq,
			Type:       TxOpeningEntry,
			Account:    acc,
			OccurredAt: firstNonEmpty(p.SnapshotTime, nowStr),
			RecordedAt: nowStr,
			Market:     p.Market,
			Symbol:     p.Symbol,
			Code:       p.Code,
			Name:       p.Name,
			Quantity:   p.Shares,
			Currency:   p.Currency,
			FXRate:     p.CostFXRate,
			Status:     "期初建账",
			Note:       firstNonEmpty(req.Note, "期初持仓建账"),
		})
	}

	return s.commitAndSyncAllLocked(candidate)
}
