package portfolio

import (
	"fmt"
	"strings"

	"github.com/hrthas-king/Samuel/internal/watchlist"
)

const (
	MarketSSE    = "SSE"
	MarketSZSE   = "SZSE"
	MarketBSE    = "BSE"
	MarketUS     = "US"
	MarketManual = "MANUAL"
	MarketCash   = "CASH"
)

type SymbolInfo struct {
	Market   string `json:"market"`
	Code     string `json:"code"`
	Symbol   string `json:"symbol"`
	Currency string `json:"currency"`
	IsETF    bool   `json:"is_etf"`
}

func NormalizeMarketHint(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "AUTO":
		return ""
	case "SH", "SS", "SSE", "沪市", "上交所":
		return MarketSSE
	case "SZ", "SZSE", "深市", "深交所":
		return MarketSZSE
	case "BJ", "BSE", "北交所":
		return MarketBSE
	case "US", "NASDAQ", "NYSE", "美股":
		return MarketUS
	case "MANUAL", "手工", "无代码":
		return MarketManual
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

// NormalizeSymbol normalizes an optional market hint and code string into a canonical
// market symbol while preserving 6-digit leading zeros (e.g. "000001" -> "000001.SZ").
func NormalizeSymbol(marketHint, codeInput string) (SymbolInfo, error) {
	hint := NormalizeMarketHint(marketHint)
	raw := strings.ToUpper(strings.TrimSpace(codeInput))
	if hint == MarketManual {
		if raw != "" {
			return SymbolInfo{}, fmt.Errorf("手工无代码持仓不应填写证券代码")
		}
		return SymbolInfo{Market: MarketManual, Currency: "CNY"}, nil
	}
	if raw == "" {
		return SymbolInfo{}, fmt.Errorf("请输入证券代码")
	}

	var explicitSuffix string
	base := raw
	if left, right, ok := strings.Cut(raw, "."); ok {
		switch right {
		case "SH", "SS":
			base, explicitSuffix = left, ".SS"
		case "SZ":
			base, explicitSuffix = left, ".SZ"
		case "BJ":
			base, explicitSuffix = left, ".BJ"
		}
	}

	normalized, err := watchlist.NormalizeCode(base)
	if err != nil {
		return SymbolInfo{}, err
	}

	if watchlist.IsUSSymbol(normalized) {
		if explicitSuffix != "" || (hint != "" && hint != MarketUS) {
			return SymbolInfo{}, fmt.Errorf("美股代码 %s 与所选市场不匹配", raw)
		}
		return SymbolInfo{
			Market:   MarketUS,
			Code:     normalized,
			Symbol:   normalized,
			Currency: "USD",
		}, nil
	}

	if explicitSuffix != "" && !strings.HasSuffix(normalized, explicitSuffix) {
		return SymbolInfo{}, fmt.Errorf("代码 %s 与交易所后缀 %s 不匹配", base, explicitSuffix)
	}

	marketName := MarketForSymbol(normalized)
	if hint != "" && hint != marketName {
		return SymbolInfo{}, fmt.Errorf("代码 %s 属于 %s，与所选市场 %s 不匹配", base, marketName, hint)
	}

	return SymbolInfo{
		Market:   marketName,
		Code:     base, // exact 6 digits, preserving leading zeros
		Symbol:   normalized,
		Currency: "CNY",
		IsETF:    watchlist.IsMainlandETF(normalized),
	}, nil
}

func MarketForSymbol(symbol string) string {
	switch {
	case strings.HasSuffix(symbol, ".SS"):
		return MarketSSE
	case strings.HasSuffix(symbol, ".SZ"):
		return MarketSZSE
	case strings.HasSuffix(symbol, ".BJ"):
		return MarketBSE
	case watchlist.IsUSSymbol(symbol):
		return MarketUS
	case symbol == "":
		return MarketManual
	default:
		return ""
	}
}

func CodeFromSymbol(symbol string) string {
	if watchlist.IsMainlandSymbol(symbol) {
		return symbol[:6]
	}
	return symbol
}

func CurrencyForMarket(marketName string) string {
	if marketName == MarketUS {
		return "USD"
	}
	return "CNY"
}

func SymbolKeyFor(account, symbol, name string) string {
	if symbol != "" {
		return symbol
	}
	return "MANUAL:" + strings.TrimSpace(name)
}

func PositionKey(account, symbolKey string) string {
	return strings.TrimSpace(account) + "\x00" + strings.TrimSpace(symbolKey)
}

func CashKey(account, currency string) string {
	return strings.TrimSpace(account) + "\x00" + strings.ToUpper(strings.TrimSpace(currency))
}
