package portfolio

import (
	"math/big"

	"github.com/hrthas-king/Samuel/internal/market"
)

const LedgerVersion = 1

type ValuationMode string

const (
	ModeSnapshot  ValuationMode = "snapshot"
	ModeManual    ValuationMode = "manual"
	ModeBenchmark ValuationMode = "benchmark"
	ModeLive      ValuationMode = "live"
)

type CostSource string

const (
	CostInferredSnapshot CostSource = "inferred_snapshot"
	CostOpeningActual    CostSource = "opening_actual"
	CostUserCorrected    CostSource = "user_corrected"
	CostTxWeighted       CostSource = "tx_weighted"
	CostMixedSnapshotTx  CostSource = "mixed_snapshot_tx"
)

type QuoteStatus string

const (
	QuoteFresh       QuoteStatus = "fresh"
	QuoteDelayed     QuoteStatus = "delayed"
	QuoteClosedValid QuoteStatus = "closed_latest"
	QuoteCached      QuoteStatus = "cached"
	QuoteMissing     QuoteStatus = "missing"
	QuoteNA          QuoteStatus = "na"
)

type TxType string

const (
	TxOpeningImport   TxType = "opening_import"
	TxOpeningEntry    TxType = "opening_entry"
	TxOpeningAdjust   TxType = "opening_adjust"
	TxDeposit         TxType = "deposit"
	TxWithdraw        TxType = "withdraw"
	TxBuy             TxType = "buy"
	TxSell            TxType = "sell"
	TxFXTransfer      TxType = "fx_transfer"
	TxManualValuation TxType = "manual_valuation"
	TxSplitReplace    TxType = "split_replace"
	TxCorrection      TxType = "correction"
)

// Ledger is the canonical persisted state in portfolio.json.
type Ledger struct {
	Version       int           `json:"version"`
	Revision      int64         `json:"revision"`
	BaseCurrency  string        `json:"base_currency"`
	Opening       OpeningState  `json:"opening"`
	Transactions  []Transaction `json:"transactions"`
	Audits        []AuditRecord `json:"audits,omitempty"`
	NextSeq       int64         `json:"next_seq"`
	ImportBatches []string      `json:"import_batches,omitempty"`
}

type OpeningState struct {
	ImportedAt       string            `json:"imported_at,omitempty"`
	NetInvestedKnown bool              `json:"net_invested_known"`
	NetInvestedCNY   string            `json:"net_invested_cny,omitempty"`
	NetInvestedNote  string            `json:"net_invested_note,omitempty"`
	Cash             []OpeningCash     `json:"cash"`
	Positions        []OpeningPosition `json:"positions"`
}

type OpeningCash struct {
	Account  string `json:"account"`
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
	Name     string `json:"name,omitempty"`
}

type OpeningPosition struct {
	ID                       string        `json:"id"`
	Account                  string        `json:"account"`
	Name                     string        `json:"name"`
	Market                   string        `json:"market"`
	Code                     string        `json:"code"`
	Symbol                   string        `json:"symbol"`
	SymbolKey                string        `json:"symbol_key"`
	Currency                 string        `json:"currency"`
	Shares                   string        `json:"shares,omitempty"`
	CostOrig                 string        `json:"cost_orig,omitempty"`
	CostCNY                  string        `json:"cost_cny,omitempty"`
	CostSource               CostSource    `json:"cost_source,omitempty"`
	CostFXRate               string        `json:"cost_fx_rate,omitempty"`
	CostFXSource             string        `json:"cost_fx_source,omitempty"`
	CostFXTime               string        `json:"cost_fx_time,omitempty"`
	ValuationMode            ValuationMode `json:"valuation_mode"`
	SnapshotMarketValue      string        `json:"snapshot_market_value,omitempty"`
	SnapshotUnrealizedPnL    string        `json:"snapshot_unrealized_pnl,omitempty"`
	SnapshotTime             string        `json:"snapshot_time,omitempty"`
	ManualMarketValue        string        `json:"manual_market_value,omitempty"`
	ManualValuedAt           string        `json:"manual_valued_at,omitempty"`
	BenchmarkSymbol          string        `json:"benchmark_symbol,omitempty"`
	BenchmarkMarketValue     string        `json:"benchmark_market_value,omitempty"`
	BenchmarkPrice           string        `json:"benchmark_price,omitempty"`
	BenchmarkTime            string        `json:"benchmark_time,omitempty"`
	BenchmarkSharesUnchanged bool          `json:"benchmark_shares_unchanged,omitempty"`
	BenchmarkSeq             int64         `json:"benchmark_seq,omitempty"`
	ImportedAt               string        `json:"imported_at,omitempty"`
	Note                     string        `json:"note,omitempty"`
}

type Transaction struct {
	ID             string `json:"id"`
	Seq            int64  `json:"seq"`
	Type           TxType `json:"type"`
	Account        string `json:"account"`
	OccurredAt     string `json:"occurred_at"`
	RecordedAt     string `json:"recorded_at"`
	Market         string `json:"market,omitempty"`
	Symbol         string `json:"symbol,omitempty"`
	SymbolKey      string `json:"symbol_key,omitempty"`
	Code           string `json:"code,omitempty"`
	Name           string `json:"name,omitempty"`
	Currency       string `json:"currency"`
	Quantity       string `json:"quantity,omitempty"`
	Price          string `json:"price,omitempty"`
	Fee            string `json:"fee,omitempty"`
	Amount         string `json:"amount,omitempty"`
	FXRate         string `json:"fx_rate,omitempty"`
	FXSource       string `json:"fx_source,omitempty"`
	FXTime         string `json:"fx_time,omitempty"`
	ToCurrency     string `json:"to_currency,omitempty"`
	ToAmount       string `json:"to_amount,omitempty"`
	Note           string `json:"note,omitempty"`
	CorrectedAt    string `json:"corrected_at,omitempty"`
	CorrectionNote string `json:"correction_note,omitempty"`
}

type AuditRecord struct {
	ID              string `json:"id"`
	Seq             int64  `json:"seq"`
	Type            TxType `json:"type"`
	Account         string `json:"account"`
	OccurredAt      string `json:"occurred_at,omitempty"`
	RecordedAt      string `json:"recorded_at"`
	Market          string `json:"market,omitempty"`
	Symbol          string `json:"symbol,omitempty"`
	Code            string `json:"code,omitempty"`
	Name            string `json:"name,omitempty"`
	Quantity        string `json:"quantity,omitempty"`
	Price           string `json:"price,omitempty"`
	Fee             string `json:"fee,omitempty"`
	Currency        string `json:"currency,omitempty"`
	FXRate          string `json:"fx_rate,omitempty"`
	FXSource        string `json:"fx_source,omitempty"`
	CashDeltaOrig   string `json:"cash_delta_orig,omitempty"`
	CashDeltaCNY    string `json:"cash_delta_cny,omitempty"`
	RealizedPnLOrig string `json:"realized_pnl_orig,omitempty"`
	RealizedPnLCNY  string `json:"realized_pnl_cny,omitempty"`
	Status          string `json:"status,omitempty"`
	Note            string `json:"note,omitempty"`
}

type ImportSnapshotFile struct {
	Schema            string            `json:"schema"`
	BatchID           string            `json:"batch_id"`
	Currency          string            `json:"currency"`
	NetInvestedKnown  bool              `json:"net_invested_known"`
	NetInvestedCNY    string            `json:"net_invested_cny,omitempty"`
	SnapshotTimeKnown bool              `json:"snapshot_time_known"`
	SnapshotTime      string            `json:"snapshot_time,omitempty"`
	Cash              []OpeningCash     `json:"cash"`
	Positions         []OpeningPosition `json:"positions"`
	ExpectedTotals    *ExpectedTotals   `json:"expected_totals,omitempty"`
}

type ExpectedTotals struct {
	PositionsMarketValue string `json:"positions_market_value"`
	CashTotal            string `json:"cash_total"`
	TotalAssets          string `json:"total_assets"`
	UnrealizedPnL        string `json:"unrealized_pnl"`
	InferredPositionCost string `json:"inferred_positions_cost"`
	ReconcileCostCash    string `json:"reconcile_cost_with_cash"`
}

// QuoteInput feeds live/cached market data into pure evaluation.
type QuoteInput struct {
	Symbol        string
	Name          string
	Price         float64
	PreviousClose float64 // Source-provided previous close for mainland securities
	ChangeBase    float64 // Reference for the displayed quote's price change
	ChangePercent float64
	Currency      string
	TradeTime     int64
	ReceivedAt    int64
	SessionState  market.SessionState
	SessionLabel  string
	Source        string
	Decimals      int
	Status        QuoteStatus
	StatusReason  string
	DelaySeconds  int
	IsReference   bool
}

type FXInput struct {
	Available bool
	Rate      float64
	At        int64
	FetchedAt int64
	Source    string
	Cached    bool
	Err       string
}

// ValuationSnapshot is the immutable evaluated view shared by UI and Excel export.
type ValuationSnapshot struct {
	SnapshotID     string                `json:"snapshotId"`
	Revision       int64                 `json:"revision"`
	ValuedAt       string                `json:"valuedAt"`
	BaseCurrency   string                `json:"baseCurrency"`
	IsEmpty        bool                  `json:"isEmpty"`
	LoadError      string                `json:"loadError,omitempty"`
	HistoryError   string                `json:"historyError,omitempty"`
	QuoteError     string                `json:"quoteError,omitempty"`
	FX             *FXSnapshot           `json:"fx,omitempty"`
	Summary        SummarySnapshot       `json:"summary"`
	Accounts       []AccountSnapshot     `json:"accounts"`
	Positions      []PositionSnapshot    `json:"positions"`
	CashRows       []CashRowSnapshot     `json:"cashRows"`
	Transactions   []TransactionView     `json:"transactions,omitempty"`
	MissingReasons []string              `json:"missingReasons,omitempty"`
	ValuationTags  []string              `json:"valuationTags,omitempty"`
	Performance    *PortfolioPerformance `json:"performance,omitempty"`
}

type FXSnapshot struct {
	Pair      string  `json:"pair"`
	Rate      float64 `json:"rate"`
	RateText  string  `json:"rateText"`
	At        string  `json:"at"`
	FetchedAt string  `json:"fetchedAt,omitempty"`
	Source    string  `json:"source"`
	Cached    bool    `json:"cached"`
	Err       string  `json:"err,omitempty"`
}

type SummarySnapshot struct {
	NetInvestedKnown        bool     `json:"netInvestedKnown"`
	NetInvestedCNY          *float64 `json:"netInvestedCny,omitempty"`
	NetInvestedText         string   `json:"netInvestedText"`
	NetInvestedStatus       string   `json:"netInvestedStatus"`
	TotalAssetsPending      bool     `json:"totalAssetsPending"`
	TotalAssetsCNY          *float64 `json:"totalAssetsCny,omitempty"`
	ValuedTotalAssetsCNY    float64  `json:"valuedTotalAssetsCny"`
	CashTotalCNY            *float64 `json:"cashTotalCny,omitempty"`
	ValuedCashTotalCNY      float64  `json:"valuedCashTotalCny"`
	PositionsMVPending      bool     `json:"positionsMvPending"`
	PositionsMVCNY          *float64 `json:"positionsMvCny,omitempty"`
	ValuedPositionsMVCNY    float64  `json:"valuedPositionsMvCny"`
	PositionsCostPending    bool     `json:"positionsCostPending"`
	PositionsCostCNY        *float64 `json:"positionsCostCny,omitempty"`
	ValuedPositionsCostCNY  float64  `json:"valuedPositionsCostCny"`
	ReconcileCostCashCNY    *float64 `json:"reconcileCostCashCny,omitempty"`
	UnrealizedPending       bool     `json:"unrealizedPending"`
	UnrealizedPnLCNY        *float64 `json:"unrealizedPnlCny,omitempty"`
	ValuedUnrealizedPnLCNY  float64  `json:"valuedUnrealizedPnlCny"`
	UnrealizedReturnPct     *float64 `json:"unrealizedReturnPct,omitempty"`
	DailyUnrealizedCNY      *float64 `json:"dailyUnrealizedCny,omitempty"`
	ClosedLossPending       bool     `json:"closedLossPending"`
	ClosedLossCNY           *float64 `json:"closedLossCny,omitempty"`
	TotalLossPending        bool     `json:"totalLossPending"`
	TotalLossCNY            *float64 `json:"totalLossCny,omitempty"`
	TotalReturnPct          *float64 `json:"totalReturnPct,omitempty"`
	HasSnapshotOrManual     bool     `json:"hasSnapshotOrManual"`
	HasBenchmarkEstimate    bool     `json:"hasBenchmarkEstimate"`
	HasCachedEstimate       bool     `json:"hasCachedEstimate"`
	HasMissingHistoricalFX  bool     `json:"hasMissingHistoricalFx"`
	HasInferredSnapshotCost bool     `json:"hasInferredSnapshotCost"`
}

type AccountSnapshot struct {
	Account           string   `json:"account"`
	CashCNY           float64  `json:"cashCny"`
	CashUSD           float64  `json:"cashUsd"`
	CashTotalCNY      *float64 `json:"cashTotalCny,omitempty"`
	PositionsMVCNY    *float64 `json:"positionsMvCny,omitempty"`
	PositionsCostCNY  *float64 `json:"positionsCostCny,omitempty"`
	UnrealizedPnLCNY  *float64 `json:"unrealizedPnlCny,omitempty"`
	TotalAssetsCNY    *float64 `json:"totalAssetsCny,omitempty"`
	ValuedTotalAssets float64  `json:"valuedTotalAssetsCny"`
	WeightPct         *float64 `json:"weightPct,omitempty"`
	Status            string   `json:"status"`
}

type PositionSnapshot struct {
	ID                   string        `json:"id"`
	Account              string        `json:"account"`
	Name                 string        `json:"name"`
	Market               string        `json:"market"`
	Code                 string        `json:"code"`
	Symbol               string        `json:"symbol"`
	SymbolKey            string        `json:"symbolKey"`
	Currency             string        `json:"currency"`
	SharesKnown          bool          `json:"sharesKnown"`
	Shares               *float64      `json:"shares,omitempty"`
	SharesText           string        `json:"sharesText"`
	Decimals             int           `json:"decimals"`
	LatestPrice          *float64      `json:"latestPrice,omitempty"`
	LatestPriceText      string        `json:"latestPriceText"`
	QuoteChangePct       *float64      `json:"quoteChangePct,omitempty"`
	QuoteSession         string        `json:"quoteSession,omitempty"`
	QuoteSessionState    string        `json:"quoteSessionState,omitempty"`
	QuoteSource          string        `json:"quoteSource,omitempty"`
	QuoteTime            string        `json:"quoteTime,omitempty"`
	QuoteReceivedAt      string        `json:"quoteReceivedAt,omitempty"`
	QuoteStatus          QuoteStatus   `json:"quoteStatus"`
	CostOrig             *float64      `json:"costOrig,omitempty"`
	CostOrigText         string        `json:"costOrigText"`
	CostCNY              *float64      `json:"costCny,omitempty"`
	CostCNYText          string        `json:"costCnyText"`
	CostCNYMissing       bool          `json:"costCnyMissing"`
	CostSource           CostSource    `json:"costSource"`
	CostSourceLabel      string        `json:"costSourceLabel"`
	CostFXRate           string        `json:"costFxRate,omitempty"`
	CostFXSource         string        `json:"costFxSource,omitempty"`
	CostFXTime           string        `json:"costFxTime,omitempty"`
	AvgCostOrig          *float64      `json:"avgCostOrig,omitempty"`
	HasPostOpeningBuy    bool          `json:"hasPostOpeningBuy"`
	BuyCumOrig           *float64      `json:"buyCumOrig,omitempty"`
	BuyCumCNY            *float64      `json:"buyCumCny,omitempty"`
	MarketValueOrig      *float64      `json:"marketValueOrig,omitempty"`
	MarketValueCNY       *float64      `json:"marketValueCny,omitempty"`
	WeightPct            *float64      `json:"weightPct,omitempty"`
	UnrealizedOrig       *float64      `json:"unrealizedOrig,omitempty"`
	UnrealizedCNY        *float64      `json:"unrealizedCny,omitempty"`
	UnrealizedPct        *float64      `json:"unrealizedPct,omitempty"`
	DailyUnrealizedCNY   *float64      `json:"dailyUnrealizedCny,omitempty"`
	ValuationMode        ValuationMode `json:"valuationMode"`
	ValuationLabel       string        `json:"valuationLabel"`
	ValuedAt             string        `json:"valuedAt,omitempty"`
	ImportedAt           string        `json:"importedAt,omitempty"`
	BenchmarkSymbol      string        `json:"benchmarkSymbol,omitempty"`
	BenchmarkMarketValue string        `json:"benchmarkMarketValue,omitempty"`
	BenchmarkPrice       string        `json:"benchmarkPrice,omitempty"`
	BenchmarkTime        string        `json:"benchmarkTime,omitempty"`
	CanSplit             bool          `json:"canSplit"`
	CanTrade             bool          `json:"canTrade"`
	MissingReason        string        `json:"missingReason,omitempty"`
}

type CashRowSnapshot struct {
	ID            string   `json:"id"`
	Account       string   `json:"account"`
	Name          string   `json:"name"`
	Currency      string   `json:"currency"`
	BalanceOrig   float64  `json:"balanceOrig"`
	BalanceCNY    *float64 `json:"balanceCny,omitempty"`
	WeightPct     *float64 `json:"weightPct,omitempty"`
	Status        string   `json:"status"`
	MissingReason string   `json:"missingReason,omitempty"`
}

type TransactionView struct {
	ID                 string   `json:"id"`
	Seq                int64    `json:"seq"`
	Type               TxType   `json:"type"`
	TypeLabel          string   `json:"typeLabel"`
	Account            string   `json:"account"`
	OccurredAt         string   `json:"occurredAt"`
	RecordedAt         string   `json:"recordedAt"`
	Market             string   `json:"market"`
	Symbol             string   `json:"symbol"`
	Code               string   `json:"code"`
	Name               string   `json:"name"`
	Currency           string   `json:"currency"`
	Quantity           *float64 `json:"quantity,omitempty"`
	Price              *float64 `json:"price,omitempty"`
	Fee                *float64 `json:"fee,omitempty"`
	Amount             *float64 `json:"amount,omitempty"`
	FXRate             *float64 `json:"fxRate,omitempty"`
	FXSource           string   `json:"fxSource,omitempty"`
	FXTime             string   `json:"fxTime,omitempty"`
	ToCurrency         string   `json:"toCurrency,omitempty"`
	ToAmount           *float64 `json:"toAmount,omitempty"`
	CashDeltaOrig      *float64 `json:"cashDeltaOrig,omitempty"`
	CashDeltaCNY       *float64 `json:"cashDeltaCny,omitempty"`
	RealizedPnLOrig    *float64 `json:"realizedPnlOrig,omitempty"`
	RealizedPnLCNY     *float64 `json:"realizedPnlCny,omitempty"`
	Status             string   `json:"status"`
	Note               string   `json:"note"`
	Editable           bool     `json:"editable"`
	BookkeepingEntryID string   `json:"bookkeepingEntryId,omitempty"`
	CorrectedAt        string   `json:"correctedAt,omitempty"`
}

type MutationPreview struct {
	Valid           bool     `json:"valid"`
	Error           string   `json:"error,omitempty"`
	Account         string   `json:"account"`
	Currency        string   `json:"currency"`
	Symbol          string   `json:"symbol,omitempty"`
	Name            string   `json:"name,omitempty"`
	CashBefore      float64  `json:"cashBefore"`
	CashAfter       float64  `json:"cashAfter"`
	CashDelta       float64  `json:"cashDelta"`
	ToCurrency      string   `json:"toCurrency,omitempty"`
	ToCashBefore    *float64 `json:"toCashBefore,omitempty"`
	ToCashAfter     *float64 `json:"toCashAfter,omitempty"`
	ToCashDelta     *float64 `json:"toCashDelta,omitempty"`
	SharesBefore    *float64 `json:"sharesBefore,omitempty"`
	SharesAfter     *float64 `json:"sharesAfter,omitempty"`
	SharesDelta     *float64 `json:"sharesDelta,omitempty"`
	CostBefore      *float64 `json:"costBefore,omitempty"`
	CostAfter       *float64 `json:"costAfter,omitempty"`
	RealizedPnLOrig *float64 `json:"realizedPnlOrig,omitempty"`
	RealizedPnLCNY  *float64 `json:"realizedPnlCny,omitempty"`
}

type ImportDiffRow struct {
	Account  string `json:"account"`
	RowType  string `json:"rowType"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Symbol   string `json:"symbol"`
	Currency string `json:"currency"`
	Status   string `json:"status"` // "added", "updated", "unchanged"
	Current  string `json:"current,omitempty"`
	Incoming string `json:"incoming"`
}

type ImportPreview struct {
	Valid              bool               `json:"valid"`
	Error              string             `json:"error,omitempty"`
	BatchID            string             `json:"batchId"`
	SameBatchAlready   bool               `json:"sameBatchAlready"`
	HasExistingHistory bool               `json:"hasExistingHistory"`
	NetInvestedKnown   bool               `json:"netInvestedKnown"`
	NetInvestedText    string             `json:"netInvestedText"`
	PositionsMV        float64            `json:"positionsMv"`
	CashTotal          float64            `json:"cashTotal"`
	TotalAssets        float64            `json:"totalAssets"`
	UnrealizedPnL      float64            `json:"unrealizedPnl"`
	InferredCostTotal  float64            `json:"inferredCostTotal"`
	ReconcileCostCash  float64            `json:"reconcileCostCash"`
	Diffs              []ImportDiffRow    `json:"diffs"`
	Parsed             ImportSnapshotFile `json:"-"`
}

// ExportBundle is an immutable point-in-time package frozen at click of Export Excel.
type ExportBundle struct {
	Snapshot ValuationSnapshot
}

// internal computed state from replaying opening + transactions.
type ComputedPosition struct {
	OpeningPosition
	SharesRat         *big.Rat
	SharesKnown       bool
	CostOrigRat       *big.Rat
	CostCNYRat        *big.Rat
	CostCNYKnown      bool
	BuyCumOrigRat     *big.Rat
	BuyCumCNYRat      *big.Rat
	HasPostOpeningBuy bool
	SnapshotMVRat     *big.Rat
	SnapshotPnLRat    *big.Rat
	ManualMVRat       *big.Rat
	BenchmarkMVRat    *big.Rat
	BenchmarkPriceRat *big.Rat
	BenchmarkSeq      int64
}

type ComputedState struct {
	NetInvestedKnown   bool
	OpeningNetCNY      *big.Rat
	PostNetInvestedCNY *big.Rat
	Cash               map[string]*big.Rat // CashKey -> exact balance
	CashNames          map[string]string   // CashKey -> display label
	CashOrder          []string
	Positions          map[string]*ComputedPosition // PositionKey -> computed holding
	PositionOrder      []string
	TxViews            []TransactionView
	Accounts           []string
}
