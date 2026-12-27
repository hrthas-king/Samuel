//go:build (windows || darwin) && (amd64 || arm64)

package market

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hrthas-king/Samuel/internal/watchlist"
)

type ResearchHeadline struct {
	Title       string `json:"title"`
	Source      string `json:"source"`
	Category    string `json:"category,omitempty"`
	URL         string `json:"url,omitempty"`
	PublishedAt string `json:"published_at"`
}

type HoldingResearch struct {
	Symbol         string             `json:"symbol"`
	Name           string             `json:"name"`
	QuoteType      string             `json:"quote_type"`
	Currency       string             `json:"currency"`
	Price          *float64           `json:"price,omitempty"`
	ChangePct      *float64           `json:"change_pct,omitempty"`
	Session        string             `json:"session,omitempty"`
	TrailingPE     *float64           `json:"trailing_pe,omitempty"`
	ForwardPE      *float64           `json:"forward_pe,omitempty"`
	EPS            *float64           `json:"eps,omitempty"`
	EPSAsOf        string             `json:"eps_as_of,omitempty"`
	EarningsDate   string             `json:"earnings_date,omitempty"`
	EarningsStatus string             `json:"earnings_status,omitempty"`
	EarningsSource string             `json:"earnings_source,omitempty"`
	YearLow        *float64           `json:"year_low,omitempty"`
	YearHigh       *float64           `json:"year_high,omitempty"`
	PosIn52WPct    *float64           `json:"pos_in_52w_pct,omitempty"`
	Return5DPct    *float64           `json:"return_5d_pct,omitempty"`
	Return20DPct   *float64           `json:"return_20d_pct,omitempty"`
	Return60DPct   *float64           `json:"return_60d_pct,omitempty"`
	Dist50MAPct    *float64           `json:"dist_50ma_pct,omitempty"`
	Dist200MAPct   *float64           `json:"dist_200ma_pct,omitempty"`
	News           []ResearchHeadline `json:"news,omitempty"`
	Warnings       []string           `json:"warnings,omitempty"`
}

// FetchHoldingResearch collects fundamentals, 1-year trend statistics, earnings/annual
// report dates, and verified news headlines for one portfolio symbol in parallel.
func FetchHoldingResearch(ctx context.Context, symbol, displayName string, q *Quote) HoldingResearch {
	out := HoldingResearch{
		Symbol:    symbol,
		Name:      firstNonEmptyString(displayName, AliasFor(symbol), symbol),
		QuoteType: detailQuoteType(symbol),
		Currency:  currencyForResearch(symbol, q),
	}
	if q != nil {
		p := roundTo(q.Price, PriceDecimals(symbol))
		chg := roundTo(q.ChangePercent, 2)
		out.Price = &p
		out.ChangePct = &chg
		out.Session = q.SessionText()
		if q.QuoteType != "" {
			out.QuoteType = q.QuoteType
		}
		if q.Currency != "" {
			out.Currency = q.Currency
		}
		if q.Description != "" && (out.Name == "" || out.Name == symbol) {
			out.Name = q.Description
		}
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	var newsCollected []NewsItem

	// 1. Live quote metrics (PE, Forward PE, EPS, Yahoo earnings date, 52W high/low)
	if q != nil {
		provider := ""
		if strings.HasPrefix(q.UpdateMode, "yahoo_") {
			provider = "Yahoo"
		} else if strings.HasPrefix(q.QuoteSource, "Tencent ") {
			provider = "Tencent"
		}
		if provider != "" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if m, ok := fetchDetailMetrics(ctx, *q, provider); ok {
					mu.Lock()
					if m.TrailingPE != nil {
						v := roundTo(*m.TrailingPE, 2)
						out.TrailingPE = &v
					}
					if m.ForwardPE != nil {
						v := roundTo(*m.ForwardPE, 2)
						out.ForwardPE = &v
					}
					if m.EPS != nil {
						v := roundTo(*m.EPS, 4)
						out.EPS = &v
					}
					if m.YearLow != nil {
						v := roundTo(*m.YearLow, PriceDecimals(symbol))
						out.YearLow = &v
					}
					if m.YearHigh != nil {
						v := roundTo(*m.YearHigh, PriceDecimals(symbol))
						out.YearHigh = &v
					}
					if !m.Earnings.Start.IsZero() {
						out.EarningsDate = formatEarningsWindow(m.Earnings)
						if m.Earnings.Reported {
							out.EarningsStatus = "已披露"
						} else if m.Earnings.Estimated {
							out.EarningsStatus = "预计"
						} else {
							out.EarningsStatus = "计划"
						}
						out.EarningsSource = m.Earnings.Source
					}
					mu.Unlock()
				}
			}()
		}
	}

	// 2. Mainland CN fundamentals (EastMoney appointment/actual annual report date + EPS)
	if watchlist.IsMainlandSymbol(symbol) && detailQuoteType(symbol) == "EQUITY" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if mf, ok := fetchMainlandFundamentals(ctx, symbol); ok {
				mu.Lock()
				if mf.EPS != nil {
					v := roundTo(*mf.EPS, 4)
					out.EPS = &v
					if !mf.EPSAsOf.IsZero() {
						out.EPSAsOf = mf.EPSAsOf.Format("2006-01-02")
					}
				}
				if !mf.Earnings.Start.IsZero() {
					out.EarningsDate = mf.Earnings.Start.Format("2006-01-02")
					if mf.Earnings.Reported {
						out.EarningsStatus = "已披露"
					} else {
						out.EarningsStatus = "预约披露"
					}
					out.EarningsSource = mf.Earnings.Source
				}
				mu.Unlock()
			}
		}()
	}

	// 3. 1-Year daily closes & trend metrics (5D / 20D / 60D return, 50MA / 200MA distance, 52W range)
	wg.Add(1)
	go func() {
		defer wg.Done()
		closes, yLow, yHigh, ok := fetchSymbolYearHistory(ctx, symbol)
		if !ok || len(closes) == 0 {
			mu.Lock()
			out.Warnings = append(out.Warnings, symbol+" 缺少近 1 年历史日线，无法计算均线趋势")
			mu.Unlock()
			return
		}
		refPrice := closes[len(closes)-1]
		if q != nil && q.Price > 0 {
			refPrice = q.Price
		}
		mu.Lock()
		if out.YearLow == nil && yLow > 0 {
			v := roundTo(yLow, PriceDecimals(symbol))
			out.YearLow = &v
		}
		if out.YearHigh == nil && yHigh > 0 {
			v := roundTo(yHigh, PriceDecimals(symbol))
			out.YearHigh = &v
		}
		applyTrendStats(&out, closes, refPrice)
		mu.Unlock()
	}()

	// 4. Company / ETF / annual report / macro news headlines
	wg.Add(1)
	go func() {
		defer wg.Done()
		items := fetchResearchNewsForSymbol(ctx, symbol, out.Name, out.QuoteType)
		mu.Lock()
		newsCollected = append(newsCollected, items...)
		mu.Unlock()
	}()

	wg.Wait()

	if len(newsCollected) > 0 {
		deduped := recentNews(newsCollected, time.Now(), out.QuoteType == "EQUITY")
		for _, n := range deduped {
			out.News = append(out.News, ResearchHeadline{
				Title:       n.Title,
				Source:      n.Source,
				Category:    n.Category,
				URL:         n.URL,
				PublishedAt: n.Published.In(chinaMarketZone).Format("2006-01-02 15:04"),
			})
		}
	} else {
		out.Warnings = append(out.Warnings, symbol+" 近 7 天无相关公开新闻命中")
	}

	return out
}

func currencyForResearch(symbol string, q *Quote) string {
	if q != nil && q.Currency != "" {
		return q.Currency
	}
	if watchlist.IsUSSymbol(symbol) {
		return "USD"
	}
	if watchlist.IsMainlandSymbol(symbol) {
		return "CNY"
	}
	return ""
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func formatEarningsWindow(e EarningsDate) string {
	if e.End.IsZero() || e.End.Equal(e.Start) {
		return e.Start.Format("2006-01-02")
	}
	return e.Start.Format("2006-01-02") + " ~ " + e.End.Format("2006-01-02")
}

func roundTo(v float64, decimals int) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}

func applyTrendStats(out *HoldingResearch, closes []float64, refPrice float64) {
	n := len(closes)
	if n == 0 || refPrice <= 0 {
		return
	}
	pctSince := func(daysBack int) *float64 {
		if n <= daysBack {
			return nil
		}
		base := closes[n-1-daysBack]
		if base <= 0 {
			return nil
		}
		v := roundTo((refPrice-base)/base*100.0, 2)
		return &v
	}
	maDist := func(window int) *float64 {
		if n < window {
			return nil
		}
		var sum float64
		for _, c := range closes[n-window:] {
			sum += c
		}
		ma := sum / float64(window)
		if ma <= 0 {
			return nil
		}
		v := roundTo((refPrice-ma)/ma*100.0, 2)
		return &v
	}
	out.Return5DPct = pctSince(5)
	out.Return20DPct = pctSince(20)
	out.Return60DPct = pctSince(60)
	out.Dist50MAPct = maDist(50)
	out.Dist200MAPct = maDist(200)
	if out.YearLow != nil && out.YearHigh != nil && *out.YearHigh > *out.YearLow {
		pct := roundTo((refPrice-*out.YearLow)/(*out.YearHigh-*out.YearLow)*100.0, 1)
		out.PosIn52WPct = &pct
	}
}

func newResearchHTTPSession() (*httpSession, error) {
	session, err := newHTTPSession()
	if err != nil {
		return nil, err
	}
	_ = session.setTimeouts(1500, 4500, 8000, 12000)
	return session, nil
}

func fetchSymbolYearHistory(parent context.Context, symbol string) (closes []float64, yLow, yHigh float64, ok bool) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	session, err := newResearchHTTPSession()
	if err != nil {
		return nil, 0, 0, false
	}
	defer session.close()

	if watchlist.IsMainlandSymbol(symbol) {
		if code, okCode := TencentQueryForSymbols([]string{symbol}); okCode {
			code = strings.TrimPrefix(code, "r_")
			to := time.Now().In(chinaMarketZone)
			from := to.AddDate(-1, 0, -14)
			path := "/appstock/app/kline/kline?param=" + code + ",day," + from.Format("2006-01-02") + "," + to.Format("2006-01-02") + ",365"
			if status, body, err := doHTTPRequestLimited(ctx, session, "web.ifzq.gtimg.cn", path, false, "GET", nil, 256<<10); err == nil && status == 200 {
				if c, lo, hi, parsed := parseTencentYearCloses(code, body); parsed {
					return c, lo, hi, true
				}
			}
		}
	}

	path := "/v8/finance/chart/" + url.PathEscape(symbol) + "?range=1y&interval=1d&includePrePost=false"
	for _, host := range []string{FallbackHost, PrimaryHost} {
		status, body, err := doHTTPGet(ctx, session, host, path, false)
		if err == nil && status == 200 {
			if c, lo, hi, parsed := parseYahooYearCloses(symbol, body); parsed {
				return c, lo, hi, true
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, 0, 0, false
}

func parseTencentYearCloses(code string, body []byte) ([]float64, float64, float64, bool) {
	var resp struct {
		Code int
		Data map[string]struct{ Day [][]string }
	}
	if json.Unmarshal(body, &resp) != nil || resp.Code != 0 {
		return nil, 0, 0, false
	}
	rows := resp.Data[code].Day
	if len(rows) == 0 {
		return nil, 0, 0, false
	}
	closes := make([]float64, 0, len(rows))
	low, high := math.Inf(1), 0.0
	for _, row := range rows {
		if len(row) < 5 {
			continue
		}
		c, err1 := strconv.ParseFloat(strings.TrimSpace(row[2]), 64)
		h, err2 := strconv.ParseFloat(strings.TrimSpace(row[3]), 64)
		l, err3 := strconv.ParseFloat(strings.TrimSpace(row[4]), 64)
		if err1 != nil || c <= 0 {
			continue
		}
		closes = append(closes, c)
		if err2 == nil && err3 == nil && l > 0 && h >= l {
			low = min(low, l)
			high = max(high, h)
		}
	}
	if len(closes) == 0 || math.IsInf(low, 1) {
		return closes, 0, 0, len(closes) > 0
	}
	return closes, low, high, true
}

func parseYahooYearCloses(expectedSymbol string, body []byte) ([]float64, float64, float64, bool) {
	var resp struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Symbol string `json:"symbol"`
				} `json:"meta"`
				Indicators struct {
					Quote []struct {
						Close []*float64 `json:"close"`
						High  []*float64 `json:"high"`
						Low   []*float64 `json:"low"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.Chart.Result) != 1 {
		return nil, 0, 0, false
	}
	r := resp.Chart.Result[0]
	if normalizeSymbol(r.Meta.Symbol) != expectedSymbol || len(r.Indicators.Quote) != 1 {
		return nil, 0, 0, false
	}
	q := r.Indicators.Quote[0]
	closes := make([]float64, 0, len(q.Close))
	low, high := math.Inf(1), 0.0
	for i, cp := range q.Close {
		if cp == nil || *cp <= 0 || math.IsNaN(*cp) || math.IsInf(*cp, 0) {
			continue
		}
		closes = append(closes, *cp)
		if i < len(q.High) && i < len(q.Low) && q.High[i] != nil && q.Low[i] != nil && *q.Low[i] > 0 && *q.High[i] >= *q.Low[i] {
			low = min(low, *q.Low[i])
			high = max(high, *q.High[i])
		}
	}
	if len(closes) == 0 || math.IsInf(low, 1) {
		return closes, 0, 0, len(closes) > 0
	}
	return closes, low, high, true
}

func fetchResearchNewsForSymbol(parent context.Context, symbol, name, quoteType string) []NewsItem {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	now := time.Now()
	var items []NewsItem

	if watchlist.IsUSSymbol(symbol) {
		if session, err := newResearchHTTPSession(); err == nil {
			path := "/v1/finance/search?q=" + url.QueryEscape(symbol) + "&quotesCount=0&newsCount=12"
			status, body, err := doHTTPRequestLimited(ctx, session, FallbackHost, path, false, "GET", nil, 128<<10)
			session.close()
			if err == nil && status == 200 {
				var feed struct {
					News []struct {
						Title, Publisher, Link string
						ProviderPublishTime    int64
						RelatedTickers         []string
					}
				}
				if json.Unmarshal(body, &feed) == nil {
					for _, row := range feed.News {
						if !slices.Contains(row.RelatedTickers, symbol) && !strings.Contains(strings.ToUpper(row.Title), symbol) {
							continue
						}
						items = append(items, NewsItem{
							Title:     row.Title,
							Source:    row.Publisher,
							URL:       SecureNewsURL(row.Link),
							Published: time.Unix(row.ProviderPublishTime, 0).UTC(),
						})
					}
				}
			}
		}
	}

	if cnItems, ok := fetchDetailNews(ctx, symbol, name, quoteType, "zh"); ok {
		items = append(items, cnItems...)
	}
	if quoteType == "ETF" && strings.TrimSpace(name) != "" && name != symbol {
		clean := strings.ReplaceAll(compactFeedText(name, 40), "\"", "")
		if clean != "" {
			if session, err := newResearchHTTPSession(); err == nil {
				terms := fmt.Sprintf("\"%s\" (净值 OR 溢价 OR 持仓 OR 成分股 OR 财报 OR 政策 OR 美联储)", clean)
				path := "/news/search?q=" + url.QueryEscape(terms) + "&format=rss&mkt=zh-HK&setlang=zh-Hant&qft=interval%3D%227%22"
				status, body, err := doHTTPRequestLimited(ctx, session, "www.bing.com", path, false, "GET", nil, 128<<10)
				session.close()
				if err == nil && status == 200 {
					if etfNews, ok := parseRSSNews(body, now, false); ok {
						items = append(items, etfNews...)
					}
				}
			}
		}
	}
	return items
}
