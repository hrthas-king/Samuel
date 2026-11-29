//go:build (windows || darwin) && (amd64 || arm64)

package market

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// MenuClient owns independent sessions so slow menu or portfolio fetches cannot
// block the selected pair's quote session mutex or reset its cookies and connection.
type MenuClient struct {
	mu            sync.Mutex
	session       *httpSession
	yahooAuth     *httpSession
	crumb         string
	yahooRecovery yahooQuoteRecovery
}

func NewMenuClient() *MenuClient { return &MenuClient{} }

func (c *MenuClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		c.session.close()
		c.session = nil
	}
	c.resetYahooAuthLocked()
}

func ensureMenuSession(slot **httpSession) (*httpSession, error) {
	if *slot == nil {
		sess, err := newHTTPSession()
		if err != nil {
			return nil, err
		}
		*slot = sess
	}
	return *slot, nil
}

func (c *MenuClient) resetYahooAuthLocked() {
	if c.yahooAuth != nil {
		c.yahooAuth.close()
		c.yahooAuth = nil
	}
	c.crumb = ""
}

func (c *MenuClient) Fetch(ctx context.Context, symbols []string) (map[string]SymbolResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	yahoo := func(ctx context.Context, syms []string) (map[string]SymbolResult, error) {
		return c.yahooRecovery.fetch(ctx, syms, func(ctx context.Context, reqSyms []string) (map[string]SymbolResult, error) {
			sess, err := ensureMenuSession(&c.yahooAuth)
			if err != nil {
				return nil, err
			}
			if c.crumb == "" {
				c.crumb, err = requestCrumb(ctx, sess)
				if err != nil {
					c.resetYahooAuthLocked()
					return nil, err
				}
			}
			batch, err := tryV7Batch(ctx, sess, reqSyms, c.crumb)
			var httpErr HTTPError
			if errors.As(err, &httpErr) && (httpErr.StatusCode == 401 || httpErr.StatusCode == 403) {
				// Let the public chart supply the current poll; re-authenticate after cooldown.
				c.resetYahooAuthLocked()
			}
			return batch, err
		}, func(ctx context.Context, missing []string) (map[string]SymbolResult, error) {
			sess, err := ensureMenuSession(&c.session)
			if err != nil {
				return nil, err
			}
			return fetchChartBatch(ctx, missing, func(ctx context.Context, symbol string) (Quote, error) {
				return fetchChartSymbol(ctx, sess, symbol)
			})
		})
	}
	tencent := func(ctx context.Context, syms []string) (map[string]SymbolResult, error) {
		sess, err := ensureMenuSession(&c.session)
		if err != nil {
			return nil, err
		}
		query, ok := TencentQueryForSymbols(syms)
		if !ok {
			return nil, fmt.Errorf("腾讯源不支持该代码列表")
		}
		return fetchTencentRealtimeLocked(ctx, sess, syms, query)
	}
	return fetchMenuBatches(ctx, symbols, yahoo, tencent)
}

// FetchUSDCNY fetches the latest verified USD/CNY spot quote independently of equity capitalization.
func (c *MenuClient) FetchUSDCNY(ctx context.Context) (FXRate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return FXRate{}, err
	}
	sess, err := ensureMenuSession(&c.session)
	if err != nil {
		return FXRate{}, err
	}
	fxCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	now := time.Now()
	var lastErr error
	for _, host := range []string{PrimaryHost, FallbackHost} {
		status, body, err := doHTTPGet(fxCtx, sess, host, "/v8/finance/chart/CNY%3DX?interval=1d&range=1d", false)
		if err != nil {
			lastErr = err
			continue
		}
		if status != 200 {
			lastErr = HTTPError{StatusCode: status}
			continue
		}
		fx, parseErr := parseCNYRate(body, now)
		if parseErr == nil {
			return FXRate{
				Pair:      "USD/CNY",
				Rate:      fx.rate,
				At:        fx.at,
				FetchedAt: now.Unix(),
				Source:    "Yahoo Finance (CNY=X)",
			}, nil
		}
		lastErr = parseErr
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法获取 USD/CNY 汇率")
	}
	return FXRate{}, lastErr
}
