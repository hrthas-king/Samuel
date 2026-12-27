package portfolio

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
)

func costSourceLabel(cs CostSource) string {
	switch cs {
	case CostInferredSnapshot:
		return "截图推算"
	case CostOpeningActual:
		return "期初实际"
	case CostUserCorrected:
		return "用户校正"
	case CostTxWeighted:
		return "交易加权"
	case CostMixedSnapshotTx:
		return "期初推算+交易加权"
	default:
		return "未知"
	}
}

func quoteStatusLabel(st QuoteStatus, session string) string {
	switch st {
	case QuoteFresh:
		return "实时行情"
	case QuoteDelayed:
		return "延迟行情"
	case QuoteClosedValid:
		return "休市最近有效价"
	case QuoteCached:
		if session != "" {
			return "缓存估算 (" + session + ")"
		}
		return "缓存估算"
	case QuoteMissing:
		return "行情缺失"
	default:
		return ""
	}
}

func EvaluateLedger(ledger Ledger, now time.Time, quotes map[string]QuoteInput, fx FXInput, quoteErr string, seq int64) ValuationSnapshot {
	snap := ValuationSnapshot{
		SnapshotID:   fmt.Sprintf("snap-r%d-%d", ledger.Revision, seq),
		Revision:     ledger.Revision,
		ValuedAt:     FormatSortableTime(now),
		BaseCurrency: firstNonEmpty(ledger.BaseCurrency, "CNY"),
		QuoteError:   quoteErr,
		Accounts:     []AccountSnapshot{},
		Positions:    []PositionSnapshot{},
		CashRows:     []CashRowSnapshot{},
	}

	state, err := Replay(ledger)
	if err != nil {
		snap.LoadError = err.Error()
		snap.IsEmpty = true
		return snap
	}
	snap.Transactions = state.TxViews

	var fxRat *big.Rat
	if fx.Available && fx.Rate > 0 {
		if r, err := RatFromFloat(fx.Rate); err == nil && r.Sign() > 0 {
			fxRat = r
			atStr := ""
			if fx.At > 0 {
				atStr = FormatSortableTime(time.Unix(fx.At, 0))
			}
			fetchedStr := ""
			if fx.FetchedAt > 0 {
				fetchedStr = FormatSortableTime(time.Unix(fx.FetchedAt, 0))
			}
			snap.FX = &FXSnapshot{
				Pair:      "USD/CNY",
				Rate:      fx.Rate,
				RateText:  fmt.Sprintf("%.4f", fx.Rate),
				At:        atStr,
				FetchedAt: fetchedStr,
				Source:    firstNonEmpty(fx.Source, "Yahoo Finance (CNY=X)"),
				Cached:    fx.Cached,
				Err:       fx.Err,
			}
		}
	} else if fx.Err != "" {
		snap.FX = &FXSnapshot{
			Pair:   "USD/CNY",
			Source: firstNonEmpty(fx.Source, "Yahoo Finance (CNY=X)"),
			Err:    fx.Err,
		}
	}

	var netTotalRat *big.Rat
	if state.NetInvestedKnown {
		netTotalRat = new(big.Rat).Add(state.OpeningNetCNY, state.PostNetInvestedCNY)
		v := RatFloatRounded(netTotalRat, 2)
		snap.Summary.NetInvestedKnown = true
		snap.Summary.NetInvestedCNY = &v
		snap.Summary.NetInvestedText = FormatFixed(netTotalRat, 2)
		snap.Summary.NetInvestedStatus = "已核对"
	} else {
		snap.Summary.NetInvestedKnown = false
		snap.Summary.NetInvestedText = "待补录"
		snap.Summary.NetInvestedStatus = "待补录"
	}

	type accAccum struct {
		cashCNY           *big.Rat
		cashUSD           *big.Rat
		cashTotalCNY      *big.Rat
		cashPending       bool
		posMVCNY          *big.Rat
		posMVPending      bool
		posCostCNY        *big.Rat
		posCostPending    bool
		unrealizedCNY     *big.Rat
		unrealizedPending bool
		valuedTotalCNY    *big.Rat
		notes             []string
	}
	accMap := make(map[string]*accAccum)
	getAcc := func(name string) *accAccum {
		if a, ok := accMap[name]; ok {
			return a
		}
		a := &accAccum{
			cashCNY:        zeroRat(),
			cashUSD:        zeroRat(),
			cashTotalCNY:   zeroRat(),
			posMVCNY:       zeroRat(),
			posCostCNY:     zeroRat(),
			unrealizedCNY:  zeroRat(),
			valuedTotalCNY: zeroRat(),
		}
		accMap[name] = a
		return a
	}

	// Track unrounded CNY market values per row so percentages use unrounded numerator/denominator!
	posMVRats := make([]*big.Rat, 0, len(state.PositionOrder))
	cashMVRats := make([]*big.Rat, 0, len(state.CashOrder))

	valuedCashTotalCNY := zeroRat()
	anyCashPending := false
	valuedPositionsMVCNY := zeroRat()
	valuedPositionsCostCNY := zeroRat()
	valuedUnrealizedCNY := zeroRat()
	dailyUnrealizedCNY := zeroRat()
	dailyUnrealizedComplete := true

	var missingReasons []string
	seenReason := make(map[string]bool)
	addMissing := func(reason string) {
		if reason != "" && !seenReason[reason] {
			seenReason[reason] = true
			missingReasons = append(missingReasons, reason)
		}
	}

	hasNonZeroActive := false
	for _, ck := range state.CashOrder {
		bal := state.Cash[ck]
		acc, cur, _ := strings.Cut(ck, "\x00")
		if bal.Sign() == 0 && len(state.CashOrder) > 1 {
			// Skip zero cash row if there are other cash balances, or keep if it's the only one?
			// Keeping non-zero cash rows avoids clutter after full FX transfer / full deploy,
			// while an account with only zero cash still shows 0 in summary.
			continue
		}
		if bal.Sign() > 0 {
			hasNonZeroActive = true
		}
		aa := getAcc(acc)
		if cur == "CNY" {
			aa.cashCNY.Add(aa.cashCNY, bal)
		} else if cur == "USD" {
			aa.cashUSD.Add(aa.cashUSD, bal)
		}

		name := state.CashNames[ck]
		if name == "" {
			if cur == "CNY" {
				name = acc + "账户现金"
			} else {
				name = fmt.Sprintf("%s账户现金 (%s)", acc, cur)
			}
		}
		row := CashRowSnapshot{
			ID:          "cash-" + acc + "-" + cur,
			Account:     acc,
			Name:        name,
			Currency:    cur,
			BalanceOrig: RatFloatRounded(bal, 2),
			Status:      "现金余额",
		}

		var cnyRat *big.Rat
		if cur == "CNY" {
			cnyRat = cloneRat(bal)
		} else if cur == "USD" {
			if bal.Sign() == 0 {
				cnyRat = zeroRat()
			} else if fxRat != nil {
				cnyRat = new(big.Rat).Mul(bal, fxRat)
				if fx.Cached {
					row.Status = "现金 (汇率缓存估算)"
					snap.Summary.HasCachedEstimate = true
				}
			} else {
				aa.cashPending = true
				anyCashPending = true
				snap.Summary.TotalAssetsPending = true
				row.Status = "待估值"
				row.MissingReason = "缺少 USD/CNY 汇率"
				addMissing(fmt.Sprintf("%s 美元现金缺少 USD/CNY 汇率", acc))
			}
		}
		if cnyRat != nil {
			v := RatFloatRounded(cnyRat, 2)
			row.BalanceCNY = &v
			aa.cashTotalCNY.Add(aa.cashTotalCNY, cnyRat)
			aa.valuedTotalCNY.Add(aa.valuedTotalCNY, cnyRat)
			valuedCashTotalCNY.Add(valuedCashTotalCNY, cnyRat)
		}
		cashMVRats = append(cashMVRats, cnyRat)
		snap.CashRows = append(snap.CashRows, row)
	}

	for _, pk := range state.PositionOrder {
		cp := state.Positions[pk]
		// Skip closed positions (known shares == 0 and no snapshot/manual fallback)
		if cp.SharesKnown && cp.SharesRat.Sign() == 0 {
			continue
		}
		hasNonZeroActive = true
		aa := getAcc(cp.Account)

		quoteSym := cp.Symbol
		if cp.ValuationMode == ModeBenchmark {
			quoteSym = firstNonEmpty(cp.BenchmarkSymbol, cp.Symbol)
		}
		decimals := 2
		if quoteSym != "" {
			decimals = market.PriceDecimals(quoteSym)
		}
		ps := PositionSnapshot{
			ID:                   cp.ID,
			Account:              cp.Account,
			Name:                 cp.Name,
			Market:               cp.Market,
			Code:                 cp.Code,
			Symbol:               cp.Symbol,
			SymbolKey:            cp.SymbolKey,
			Currency:             cp.Currency,
			SharesKnown:          cp.SharesKnown,
			SharesText:           "—",
			Decimals:             decimals,
			LatestPriceText:      "—",
			QuoteStatus:          QuoteNA,
			CostSource:           cp.CostSource,
			CostSourceLabel:      costSourceLabel(cp.CostSource),
			CostFXRate:           cp.CostFXRate,
			CostFXSource:         cp.CostFXSource,
			CostFXTime:           FormatSortableTimeStr(cp.CostFXTime),
			HasPostOpeningBuy:    cp.HasPostOpeningBuy,
			ValuationMode:        cp.ValuationMode,
			ImportedAt:           FormatSortableTimeStr(cp.ImportedAt),
			BenchmarkSymbol:      cp.BenchmarkSymbol,
			BenchmarkMarketValue: cp.BenchmarkMarketValue,
			BenchmarkPrice:       cp.BenchmarkPrice,
			BenchmarkTime:        FormatSortableTimeStr(cp.BenchmarkTime),
			CanSplit:             cp.Symbol == "" && !cp.HasPostOpeningBuy,
			CanTrade:             cp.Symbol != "" && cp.SharesKnown,
		}
		if cp.SharesKnown {
			shF := RatFloat(cp.SharesRat)
			ps.Shares = &shF
			ps.SharesText = FormatPlain(cp.SharesRat, 4)
			var costBasis *big.Rat
			switch {
			case cp.CostOrig != "":
				costBasis = cp.CostOrigRat
			case cp.Currency == "CNY" && cp.CostCNYKnown:
				costBasis = cp.CostCNYRat
			case cp.HasPostOpeningBuy:
				costBasis = cp.CostOrigRat
			}
			if costBasis != nil {
				avg := RatFloat(new(big.Rat).Quo(costBasis, cp.SharesRat))
				ps.AvgCostOrig = &avg
			}
		}
		if cp.CostOrig != "" || cp.SharesKnown || cp.SnapshotPnLRat != nil {
			cF := RatFloatRounded(cp.CostOrigRat, 2)
			ps.CostOrig = &cF
			ps.CostOrigText = FormatFixed(cp.CostOrigRat, 2)
		} else {
			ps.CostOrigText = "—"
		}
		if cp.CostSource == CostInferredSnapshot {
			snap.Summary.HasInferredSnapshotCost = true
		}

		if cp.CostCNYKnown {
			cF := RatFloatRounded(cp.CostCNYRat, 2)
			ps.CostCNY = &cF
			ps.CostCNYText = FormatFixed(cp.CostCNYRat, 2)
			aa.posCostCNY.Add(aa.posCostCNY, cp.CostCNYRat)
			valuedPositionsCostCNY.Add(valuedPositionsCostCNY, cp.CostCNYRat)
		} else if cp.Currency == "USD" && (cp.CostOrig != "" || cp.SharesKnown) {
			ps.CostCNYMissing = true
			ps.CostCNYText = "待补录"
			aa.posCostPending = true
			snap.Summary.PositionsCostPending = true
			snap.Summary.HasMissingHistoricalFX = true
			addMissing(fmt.Sprintf("%s (%s) 缺少历史成本汇率", cp.Name, cp.Symbol))
		} else {
			ps.CostCNYText = "—"
		}

		if cp.HasPostOpeningBuy {
			bOrig := RatFloatRounded(cp.BuyCumOrigRat, 2)
			bCNY := RatFloatRounded(cp.BuyCumCNYRat, 2)
			ps.BuyCumOrig = &bOrig
			ps.BuyCumCNY = &bCNY
		}

		// Attach quote info for any coded symbol or proxy benchmark symbol
		var qInput *QuoteInput
		if quoteSym != "" {
			if q, ok := quotes[quoteSym]; ok {
				qCopy := q
				qInput = &qCopy
				ps.QuoteStatus = q.Status
				ps.QuoteSessionState = string(q.SessionState)
				ps.QuoteSession = q.SessionLabel
				ps.QuoteSource = q.Source
				if q.TradeTime > 0 {
					ps.QuoteTime = FormatSortableTime(time.Unix(q.TradeTime, 0))
				}
				if q.ReceivedAt > 0 {
					ps.QuoteReceivedAt = FormatSortableTime(time.Unix(q.ReceivedAt, 0))
				}
				if q.Price > 0 {
					pF := q.Price
					ps.LatestPrice = &pF
					ps.LatestPriceText = fmt.Sprintf("%.*f", decimals, q.Price)
					cPct := q.ChangePercent
					ps.QuoteChangePct = &cPct
				}
				if cp.Symbol != "" && ps.Name == ps.Symbol && q.Name != "" {
					ps.Name = q.Name
				}
				if q.Status == QuoteCached {
					snap.Summary.HasCachedEstimate = true
				}
			} else {
				ps.QuoteStatus = QuoteMissing
			}
		}

		// Compute MV in original currency based on valuationMode
		var mvOrigRat, valuationPrice *big.Rat
		switch cp.ValuationMode {
		case ModeLive:
			if qInput != nil && qInput.Price > 0 && cp.SharesKnown {
				pRat, err := RatFromFloat(qInput.Price)
				if err == nil {
					valuationPrice = pRat
					mvOrigRat = new(big.Rat).Mul(cp.SharesRat, pRat)
					ps.ValuedAt = ps.QuoteTime
					switch qInput.Status {
					case QuoteFresh:
						ps.ValuationLabel = "份额 × 实时报价"
					case QuoteDelayed:
						ps.ValuationLabel = "份额 × 延迟报价"
					case QuoteClosedValid:
						ps.ValuationLabel = "份额 × 休市最近有效价"
					case QuoteCached:
						ps.ValuationLabel = "份额 × 缓存报价 (估算)"
					default:
						ps.ValuationLabel = "份额 × 有效报价"
					}
				}
			} else {
				ps.ValuationLabel = "待估值 (缺有效报价)"
				ps.MissingReason = "缺少有效报价"
				if qInput != nil && qInput.StatusReason != "" {
					ps.MissingReason = qInput.StatusReason
				}
				addMissing(fmt.Sprintf("%s (%s) %s", cp.Name, firstNonEmpty(cp.Code, cp.Symbol), ps.MissingReason))
			}

		case ModeBenchmark:
			snap.Summary.HasBenchmarkEstimate = true
			trackSym := firstNonEmpty(cp.BenchmarkSymbol, cp.Symbol)
			isProxy := cp.BenchmarkSymbol != "" && cp.BenchmarkSymbol != cp.Symbol
			if qInput != nil && qInput.Price > 0 && cp.BenchmarkMVRat != nil && cp.BenchmarkPriceRat != nil {
				pRat, err := RatFromFloat(qInput.Price)
				if err == nil {
					valuationPrice = pRat
					mvOrigRat = new(big.Rat).Quo(new(big.Rat).Mul(cp.BenchmarkMVRat, pRat), cp.BenchmarkPriceRat)
					ps.ValuedAt = ps.QuoteTime
					switch {
					case isProxy && qInput.Status == QuoteCached:
						ps.ValuationLabel = fmt.Sprintf("基准跟踪 %s (缓存)", trackSym)
					case isProxy:
						ps.ValuationLabel = fmt.Sprintf("基准跟踪 %s", trackSym)
					case qInput.Status == QuoteCached:
						ps.ValuationLabel = "基准价估算 (缓存)"
					default:
						ps.ValuationLabel = "基准价估算"
					}
				}
			} else {
				ps.ValuationLabel = "待估值 (基准价估算缺报价)"
				ps.MissingReason = "缺少有效报价以完成基准价估算"
				addMissing(fmt.Sprintf("%s (%s) 缺少有效报价", cp.Name, firstNonEmpty(trackSym, cp.Code)))
			}

		case ModeManual:
			snap.Summary.HasSnapshotOrManual = true
			if cp.ManualMVRat != nil {
				mvOrigRat = cloneRat(cp.ManualMVRat)
				ps.ValuedAt = FormatSortableTimeStr(cp.ManualValuedAt)
				ps.ValuationLabel = "手工估值"
				if ps.ValuedAt == "" {
					ps.ValuationLabel = "手工估值 · 时点待补"
				}
			} else if cp.SnapshotMVRat != nil {
				mvOrigRat = cloneRat(cp.SnapshotMVRat)
				ps.ValuationLabel = "手工估值"
			}

		default: // ModeSnapshot
			snap.Summary.HasSnapshotOrManual = true
			if cp.SnapshotMVRat != nil {
				mvOrigRat = cloneRat(cp.SnapshotMVRat)
				ps.ValuedAt = FormatSortableTimeStr(cp.SnapshotTime)
				if ps.ValuedAt == "" {
					ps.ValuationLabel = "截图快照 · 原始时点待补"
				} else {
					ps.ValuationLabel = "截图快照"
				}
			} else {
				ps.ValuationLabel = "待估值 (缺快照市值)"
				ps.MissingReason = "缺少快照市值"
				addMissing(fmt.Sprintf("%s 缺少快照市值", cp.Name))
			}
		}

		// Convert MV to CNY
		var mvCNYRat *big.Rat
		if mvOrigRat != nil {
			vOrig := RatFloatRounded(mvOrigRat, 2)
			ps.MarketValueOrig = &vOrig
			if cp.Currency == "CNY" {
				mvCNYRat = cloneRat(mvOrigRat)
			} else if fxRat != nil {
				mvCNYRat = new(big.Rat).Mul(mvOrigRat, fxRat)
				if fx.Cached {
					snap.Summary.HasCachedEstimate = true
					ps.ValuationLabel += " · 汇率缓存"
				}
			} else {
				ps.MissingReason = "缺少 USD/CNY 汇率"
				addMissing(fmt.Sprintf("%s (%s) 缺少 USD/CNY 汇率", cp.Name, firstNonEmpty(cp.Code, cp.Symbol)))
			}

			// Original-currency Unrealized PnL
			if ps.CostOrig != nil {
				uOrigRat := new(big.Rat).Sub(mvOrigRat, cp.CostOrigRat)
				uOrig := RatFloatRounded(uOrigRat, 2)
				ps.UnrealizedOrig = &uOrig
				if cp.CostOrigRat.Sign() > 0 {
					retPct := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(uOrigRat, cp.CostOrigRat), rat100))
					ps.UnrealizedPct = &retPct
				}
			}
		}

		if mvCNYRat != nil {
			vCNY := RatFloatRounded(mvCNYRat, 2)
			ps.MarketValueCNY = &vCNY
			aa.posMVCNY.Add(aa.posMVCNY, mvCNYRat)
			aa.valuedTotalCNY.Add(aa.valuedTotalCNY, mvCNYRat)
			valuedPositionsMVCNY.Add(valuedPositionsMVCNY, mvCNYRat)

			if valuationPrice != nil && qInput.ChangeBase > 0 {
				if base, err := RatFromFloat(qInput.ChangeBase); err == nil {
					// Market value divided by price gives the exposure used for both live and benchmark holdings.
					exposure := new(big.Rat).Quo(mvCNYRat, valuationPrice)
					priceMove := new(big.Rat).Sub(valuationPrice, base)
					dayPnL := new(big.Rat).Mul(exposure, priceMove)
					value := RatFloatRounded(dayPnL, 2)
					ps.DailyUnrealizedCNY = &value
					dailyUnrealizedCNY.Add(dailyUnrealizedCNY, dayPnL)
				}
			}

			if cp.CostCNYKnown {
				uCNYRat := new(big.Rat).Sub(mvCNYRat, cp.CostCNYRat)
				uCNY := RatFloatRounded(uCNYRat, 2)
				ps.UnrealizedCNY = &uCNY
				aa.unrealizedCNY.Add(aa.unrealizedCNY, uCNYRat)
				valuedUnrealizedCNY.Add(valuedUnrealizedCNY, uCNYRat)
				// For CNY positions, UnrealizedPct uses CNY (already set above); for USD positions,
				// compute return % in CNY when historical CNY cost is known? Wait: keep original-currency
				// return or CNY return? In Case E: native PnL = 0 USD, CNY PnL = +200 CNY. Let's keep
				// UnrealizedPct on CNY basis when CNY cost known (or native if costCNY missing)!
				// Wait: for CNY assets they are identical; for USD assets (7200-7000)/7000 = +2.86%.
				if cp.Currency == "USD" && cp.CostCNYRat.Sign() > 0 {
					retPct := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(uCNYRat, cp.CostCNYRat), rat100))
					ps.UnrealizedPct = &retPct
				}
			} else {
				aa.unrealizedPending = true
				snap.Summary.UnrealizedPending = true
			}
		} else {
			aa.posMVPending = true
			aa.unrealizedPending = true
			snap.Summary.PositionsMVPending = true
			snap.Summary.TotalAssetsPending = true
			snap.Summary.UnrealizedPending = true
		}

		dailyUnrealizedComplete = dailyUnrealizedComplete && ps.DailyUnrealizedCNY != nil
		posMVRats = append(posMVRats, mvCNYRat)
		snap.Positions = append(snap.Positions, ps)
	}

	snap.IsEmpty = !hasNonZeroActive && len(snap.CashRows) == 0 && len(ledger.Opening.Positions) == 0 && len(ledger.Opening.Cash) == 0 && len(ledger.Transactions) == 0 && (!state.NetInvestedKnown || state.OpeningNetCNY.Sign() == 0)
	snap.MissingReasons = missingReasons

	// Overall Totals
	valuedTotalAssets := new(big.Rat).Add(valuedCashTotalCNY, valuedPositionsMVCNY)
	snap.Summary.ValuedCashTotalCNY = RatFloatRounded(valuedCashTotalCNY, 2)
	snap.Summary.ValuedPositionsMVCNY = RatFloatRounded(valuedPositionsMVCNY, 2)
	snap.Summary.ValuedTotalAssetsCNY = RatFloatRounded(valuedTotalAssets, 2)
	snap.Summary.ValuedPositionsCostCNY = RatFloatRounded(valuedPositionsCostCNY, 2)
	snap.Summary.ValuedUnrealizedPnLCNY = RatFloatRounded(valuedUnrealizedCNY, 2)

	if !anyCashPending {
		c := RatFloatRounded(valuedCashTotalCNY, 2)
		snap.Summary.CashTotalCNY = &c
	}
	if !snap.Summary.TotalAssetsPending {
		v := RatFloatRounded(valuedTotalAssets, 2)
		snap.Summary.TotalAssetsCNY = &v
	}
	if !snap.Summary.PositionsMVPending {
		v := RatFloatRounded(valuedPositionsMVCNY, 2)
		snap.Summary.PositionsMVCNY = &v
	}
	if !snap.Summary.PositionsCostPending {
		v := RatFloatRounded(valuedPositionsCostCNY, 2)
		snap.Summary.PositionsCostCNY = &v
		if !anyCashPending {
			rec := new(big.Rat).Add(valuedPositionsCostCNY, valuedCashTotalCNY)
			rF := RatFloatRounded(rec, 2)
			snap.Summary.ReconcileCostCashCNY = &rF
		}
	}
	if !snap.Summary.UnrealizedPending {
		v := RatFloatRounded(valuedUnrealizedCNY, 2)
		snap.Summary.UnrealizedPnLCNY = &v
		if valuedPositionsCostCNY.Sign() > 0 {
			pct := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(valuedUnrealizedCNY, valuedPositionsCostCNY), rat100))
			snap.Summary.UnrealizedReturnPct = &pct
		}
	}
	if dailyUnrealizedComplete {
		v := RatFloatRounded(dailyUnrealizedCNY, 2)
		snap.Summary.DailyUnrealizedCNY = &v
	}

	// Total Loss = NetInvested - TotalAssets
	// Closed Loss = NetInvested - TotalAssets - (-CurrentUnrealizedPnL) = TotalLoss + CurrentUnrealizedPnL
	if netTotalRat != nil && !snap.Summary.TotalAssetsPending {
		gain, returnPct := accountGain(valuedTotalAssets, netTotalRat)
		totalLossRat := new(big.Rat).Neg(gain)
		tl := RatFloatRounded(totalLossRat, 2)
		snap.Summary.TotalLossCNY = &tl
		snap.Summary.TotalReturnPct = returnPct
		if !snap.Summary.UnrealizedPending {
			closedLossRat := new(big.Rat).Add(totalLossRat, valuedUnrealizedCNY)
			cl := RatFloatRounded(closedLossRat, 2)
			snap.Summary.ClosedLossCNY = &cl
		} else {
			snap.Summary.ClosedLossPending = true
		}
	} else {
		snap.Summary.TotalLossPending = true
		snap.Summary.ClosedLossPending = true
	}

	// Assign weights ONLY when full TotalAssets is known and > 0!
	if !snap.Summary.TotalAssetsPending && valuedTotalAssets.Sign() > 0 {
		for i := range snap.Positions {
			if mv := posMVRats[i]; mv != nil {
				w := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(mv, valuedTotalAssets), rat100))
				snap.Positions[i].WeightPct = &w
			}
		}
		for i := range snap.CashRows {
			if mv := cashMVRats[i]; mv != nil {
				w := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(mv, valuedTotalAssets), rat100))
				snap.CashRows[i].WeightPct = &w
			}
		}
	}

	// Build Account Snapshots
	for _, accName := range state.Accounts {
		aa := getAcc(accName)
		as := AccountSnapshot{
			Account:           accName,
			CashCNY:           RatFloatRounded(aa.cashCNY, 2),
			CashUSD:           RatFloatRounded(aa.cashUSD, 2),
			ValuedTotalAssets: RatFloatRounded(aa.valuedTotalCNY, 2),
			Status:            "正常",
		}
		if !aa.cashPending {
			v := RatFloatRounded(aa.cashTotalCNY, 2)
			as.CashTotalCNY = &v
		}
		if !aa.posMVPending {
			v := RatFloatRounded(aa.posMVCNY, 2)
			as.PositionsMVCNY = &v
		}
		if !aa.posCostPending {
			v := RatFloatRounded(aa.posCostCNY, 2)
			as.PositionsCostCNY = &v
		}
		if !aa.unrealizedPending {
			v := RatFloatRounded(aa.unrealizedCNY, 2)
			as.UnrealizedPnLCNY = &v
		}
		if !aa.cashPending && !aa.posMVPending {
			v := RatFloatRounded(aa.valuedTotalCNY, 2)
			as.TotalAssetsCNY = &v
			if !snap.Summary.TotalAssetsPending && valuedTotalAssets.Sign() > 0 {
				w := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(aa.valuedTotalCNY, valuedTotalAssets), rat100))
				as.WeightPct = &w
			}
		} else {
			as.Status = "待估值"
		}
		snap.Accounts = append(snap.Accounts, as)
	}
	sort.SliceStable(snap.Accounts, func(i, j int) bool {
		return i < j // keep insertion order of accounts
	})

	if snap.Summary.HasSnapshotOrManual {
		snap.ValuationTags = append(snap.ValuationTags, "含手工/快照估值")
	}
	if snap.Summary.HasBenchmarkEstimate {
		snap.ValuationTags = append(snap.ValuationTags, "含基准价估算")
	}
	if snap.Summary.HasCachedEstimate {
		snap.ValuationTags = append(snap.ValuationTags, "含缓存估算")
	}
	if snap.Summary.HasInferredSnapshotCost {
		snap.ValuationTags = append(snap.ValuationTags, "含截图推算成本")
	}
	if snap.Summary.TotalAssetsPending {
		snap.ValuationTags = append(snap.ValuationTags, "部分待估值")
	}
	if snap.Summary.HasMissingHistoricalFX {
		snap.ValuationTags = append(snap.ValuationTags, "含历史汇率待补录")
	}

	return snap
}
