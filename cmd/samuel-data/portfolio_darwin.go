package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/market"
	"github.com/hrthas-king/Samuel/internal/portfolio"
)

type lookupResponse struct {
	Symbol    string   `json:"symbol"`
	Code      string   `json:"code"`
	Market    string   `json:"market"`
	Name      string   `json:"name"`
	Currency  string   `json:"currency"`
	Price     *float64 `json:"price,omitempty"`
	Decimals  int      `json:"decimals"`
	Session   string   `json:"session,omitempty"`
	QuoteTime string   `json:"quoteTime,omitempty"`
	FXRate    *float64 `json:"fxRate,omitempty"`
	FXSource  string   `json:"fxSource,omitempty"`
	FXAt      string   `json:"fxAt,omitempty"`
	Err       string   `json:"err,omitempty"`
}

type portfolioReplyBody struct {
	ReqID         string                       `json:"reqId"`
	Action        string                       `json:"action"`
	OK            bool                         `json:"ok"`
	Error         string                       `json:"error,omitempty"`
	Snapshot      *portfolio.ValuationSnapshot `json:"snapshot,omitempty"`
	TxView        *portfolio.TransactionView   `json:"txView,omitempty"`
	TxPreview     *portfolio.MutationPreview   `json:"txPreview,omitempty"`
	ImportPreview *portfolio.ImportPreview     `json:"importPreview,omitempty"`
	Lookup        *lookupResponse              `json:"lookup,omitempty"`
	ExportPath    string                       `json:"exportPath,omitempty"`
	BackupPath    string                       `json:"backupPath,omitempty"`
}

type portfolioReplyEnvelope struct {
	PortfolioReply portfolioReplyBody `json:"portfolioReply"`
}

type portLookupResult struct {
	reqID string
	reply lookupResponse
}

type portExportResult struct {
	reqID      string
	snapshotID string
	path       string
	err        error
}

type portfolioRuntime struct {
	svc            *portfolio.Service
	coord          *portfolio.Coordinator
	client         *market.MenuClient
	quotesCh       chan portfolio.QuoteFetchResult
	fxCh           chan portfolio.FXFetchResult
	lookupCh       chan portLookupResult
	exportCh       chan portExportResult
	pendingExports int
}

func newPortfolioRuntime(intervalSeconds int) *portfolioRuntime {
	svc := portfolio.NewService("")
	client := market.NewMenuClient()
	coord := portfolio.NewCoordinator(svc, intervalSeconds, client.Fetch, client.FetchUSDCNY)
	return &portfolioRuntime{
		svc:      svc,
		coord:    coord,
		client:   client,
		quotesCh: make(chan portfolio.QuoteFetchResult, 1),
		fxCh:     make(chan portfolio.FXFetchResult, 1),
		lookupCh: make(chan portLookupResult, 4),
		exportCh: make(chan portExportResult, 2),
	}
}

func (p *portfolioRuntime) close() {
	p.client.Close()
}

func (p *portfolioRuntime) triggerFetches(ctx context.Context, force bool) {
	p.coord.StartQuoteFetch(ctx, force, p.quotesCh)
	p.coord.StartFXFetch(ctx, force, p.fxCh)
}

func (p *portfolioRuntime) snapshotIfRelevant() *portfolio.ValuationSnapshot {
	snap := p.coord.Snapshot()
	if snap.IsEmpty && snap.LoadError == "" && !p.coord.IsVisible() {
		return nil
	}
	return &snap
}

func (p *portfolioRuntime) handleCommand(ctx context.Context, cmd command, encoder *json.Encoder) (handled bool, stateChanged bool) {
	reply := func(body portfolioReplyBody) {
		body.ReqID = cmd.ReqID
		body.Action = cmd.Action
		_ = encoder.Encode(portfolioReplyEnvelope{PortfolioReply: body})
	}
	fail := func(err error) {
		reply(portfolioReplyBody{OK: false, Error: err.Error()})
	}

	switch cmd.Action {
	case "portfolio_visible":
		p.coord.SetVisible(cmd.On)
		if cmd.On {
			p.triggerFetches(ctx, true)
		}
		if cmd.ReqID != "" {
			snap := p.coord.Snapshot()
			reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		}
		return true, true

	case "portfolio_refresh":
		p.coord.ResetInFlight()
		p.triggerFetches(ctx, true)
		if cmd.ReqID != "" {
			snap := p.coord.Snapshot()
			reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		}
		return true, true

	case "portfolio_snapshot":
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, false

	case "portfolio_preview_import", "portfolio_apply_import":
		var req struct {
			Path              string `json:"path"`
			RawJSON           string `json:"rawJson"`
			ConfirmIfExisting bool   `json:"confirmIfExisting"`
		}
		if len(cmd.Payload) > 0 {
			if err := json.Unmarshal(cmd.Payload, &req); err != nil {
				fail(fmt.Errorf("导入参数格式无效: %w", err))
				return true, false
			}
		}
		if req.Path == "" && cmd.Value != "" {
			req.Path = cmd.Value
		}
		var raw []byte
		if strings.TrimSpace(req.RawJSON) != "" {
			raw = []byte(req.RawJSON)
		} else if strings.TrimSpace(req.Path) != "" {
			data, err := os.ReadFile(req.Path)
			if err != nil {
				fail(fmt.Errorf("无法读取导入文件: %w", err))
				return true, false
			}
			raw = data
		} else {
			fail(fmt.Errorf("未提供导入文件路径或内容"))
			return true, false
		}
		if cmd.Action == "portfolio_preview_import" {
			prev, err := p.svc.ImportOpeningPreview(raw)
			if err != nil {
				fail(err)
				return true, false
			}
			reply(portfolioReplyBody{OK: true, ImportPreview: &prev})
			return true, false
		}
		prev, err := p.svc.ImportOpeningApply(raw, req.ConfirmIfExisting)
		if err != nil {
			reply(portfolioReplyBody{OK: false, Error: err.Error(), ImportPreview: &prev})
			return true, false
		}
		p.coord.SyncSymbols()
		p.triggerFetches(ctx, true)
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, ImportPreview: &prev, Snapshot: &snap})
		return true, true

	case "portfolio_preview_tx", "portfolio_preview_edit_tx":
		var tx portfolio.Transaction
		if err := json.Unmarshal(cmd.Payload, &tx); err != nil {
			fail(fmt.Errorf("交易参数无效: %w", err))
			return true, false
		}
		var prev portfolio.MutationPreview
		if cmd.Action == "portfolio_preview_edit_tx" {
			prev = p.svc.PreviewEditTransaction(tx)
		} else {
			prev = p.svc.PreviewTransaction(tx)
		}
		reply(portfolioReplyBody{OK: prev.Valid, Error: prev.Error, TxPreview: &prev})
		return true, false

	case "portfolio_submit_tx", "portfolio_submit_edit_tx":
		var tx portfolio.Transaction
		if err := json.Unmarshal(cmd.Payload, &tx); err != nil {
			fail(fmt.Errorf("交易参数无效: %w", err))
			return true, false
		}
		var tv portfolio.TransactionView
		var err error
		if cmd.Action == "portfolio_submit_edit_tx" {
			tv, err = p.svc.ApplyEditTransaction(tx)
		} else {
			tv, err = p.svc.ApplyTransaction(tx)
		}
		if err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		p.triggerFetches(ctx, true)
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, TxView: &tv, Snapshot: &snap})
		return true, true

	case "portfolio_delete_tx":
		id := cmd.Value
		if id == "" && len(cmd.Payload) > 0 {
			var req struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(cmd.Payload, &req) == nil {
				id = req.ID
			}
		}
		if err := p.svc.DeleteTransaction(id); err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_delete_position":
		var req portfolio.DeletePositionRequest
		if len(cmd.Payload) > 0 {
			if err := json.Unmarshal(cmd.Payload, &req); err != nil {
				fail(fmt.Errorf("删除持仓参数无效: %w", err))
				return true, false
			}
		}
		if req.PositionID == "" && cmd.Value != "" {
			req.PositionID = cmd.Value
		}
		if err := p.svc.DeletePosition(req); err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_supplement":
		var req portfolio.SupplementRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			fail(fmt.Errorf("补录参数无效: %w", err))
			return true, false
		}
		if err := p.svc.SupplementOpeningPosition(req); err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		p.triggerFetches(ctx, true)
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_split_manual":
		var req portfolio.SplitManualRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			fail(fmt.Errorf("拆分参数无效: %w", err))
			return true, false
		}
		if err := p.svc.SplitManualPosition(req); err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		p.triggerFetches(ctx, true)
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_set_net_invested":
		var req struct {
			Known  bool   `json:"known"`
			Amount string `json:"amount"`
			Note   string `json:"note"`
		}
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			fail(fmt.Errorf("参数无效: %w", err))
			return true, false
		}
		if err := p.svc.SetOpeningNetInvested(req.Known, req.Amount, req.Note); err != nil {
			fail(err)
			return true, false
		}
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_add_opening":
		var req portfolio.AddOpeningRequest
		if err := json.Unmarshal(cmd.Payload, &req); err != nil {
			fail(fmt.Errorf("期初录入参数无效: %w", err))
			return true, false
		}
		if err := p.svc.AddOpeningDirect(req); err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		p.triggerFetches(ctx, true)
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, true

	case "portfolio_reset_corrupt":
		backup, err := p.svc.ResetCorruptFile()
		if err != nil {
			fail(err)
			return true, false
		}
		p.coord.SyncSymbols()
		snap := p.coord.Snapshot()
		reply(portfolioReplyBody{OK: true, BackupPath: backup, Snapshot: &snap})
		return true, true

	case "portfolio_lookup":
		var req struct {
			Market string `json:"market"`
			Code   string `json:"code"`
		}
		if len(cmd.Payload) > 0 {
			_ = json.Unmarshal(cmd.Payload, &req)
		}
		if req.Code == "" {
			req.Code = cmd.Value
		}
		if req.Market == "" {
			req.Market = cmd.Second
		}
		info, err := portfolio.NormalizeSymbol(req.Market, req.Code)
		if err != nil {
			fail(err)
			return true, false
		}
		if info.Market == portfolio.MarketManual {
			reply(portfolioReplyBody{OK: true, Lookup: &lookupResponse{
				Market: info.Market, Currency: info.Currency, Decimals: 2,
			}})
			return true, false
		}
		reqID := cmd.ReqID
		go func() {
			lCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			resp := lookupResponse{
				Symbol:   info.Symbol,
				Code:     info.Code,
				Market:   info.Market,
				Name:     market.AliasFor(info.Symbol),
				Currency: info.Currency,
				Decimals: market.PriceDecimals(info.Symbol),
			}
			batch, fErr := p.client.Fetch(lCtx, []string{info.Symbol})
			if fErr != nil {
				resp.Err = fErr.Error()
			} else if r := batch[info.Symbol]; r.Quote != nil {
				q := r.Quote
				price := q.Price
				resp.Price = &price
				resp.Name = q.DisplayName()
				resp.Session = q.Session
				if q.TradeTime > 0 {
					resp.QuoteTime = portfolio.FormatSortableTime(time.Unix(q.TradeTime, 0))
				}
				if q.Currency != "" {
					resp.Currency = q.Currency
				}
			} else if r.Err != "" {
				resp.Err = r.Err
			}
			if info.Currency == "USD" {
				if fx, ok := p.coord.LatestFXRate(); ok && fx.Rate > 0 {
					r := fx.Rate
					resp.FXRate = &r
					resp.FXSource = fx.Source
					if fx.At > 0 {
						resp.FXAt = portfolio.FormatSortableTime(time.Unix(fx.At, 0))
					}
				} else if fx, fxErr := p.client.FetchUSDCNY(lCtx); fxErr == nil && fx.Rate > 0 {
					r := fx.Rate
					resp.FXRate = &r
					resp.FXSource = fx.Source
					if fx.At > 0 {
						resp.FXAt = portfolio.FormatSortableTime(time.Unix(fx.At, 0))
					}
				}
			}
			select {
			case p.lookupCh <- portLookupResult{reqID: reqID, reply: resp}:
			case <-ctx.Done():
			}
		}()
		return true, false

	case "portfolio_pin_export":
		snapID := cmd.Value
		if snapID == "" && len(cmd.Payload) > 0 {
			var req struct {
				SnapshotID string `json:"snapshotId"`
			}
			if json.Unmarshal(cmd.Payload, &req) == nil {
				snapID = req.SnapshotID
			}
		}
		snap, err := p.coord.PinExport(snapID)
		if err != nil {
			fail(err)
			return true, false
		}
		reply(portfolioReplyBody{OK: true, Snapshot: &snap})
		return true, false

	case "portfolio_write_export":
		var req struct {
			SnapshotID string `json:"snapshotId"`
			Path       string `json:"path"`
		}
		if len(cmd.Payload) > 0 {
			if err := json.Unmarshal(cmd.Payload, &req); err != nil {
				fail(fmt.Errorf("导出参数无效: %w", err))
				return true, false
			}
		}
		if req.SnapshotID == "" {
			req.SnapshotID = cmd.Value
		}
		if req.Path == "" {
			req.Path = cmd.Second
		}
		bundle, ok := p.coord.GetPinnedExport(req.SnapshotID)
		if !ok {
			fail(fmt.Errorf("未找到已冻结的导出快照 (%s)", req.SnapshotID))
			return true, false
		}
		reqID := cmd.ReqID
		p.pendingExports++
		go func() {
			err := portfolio.ExportXLSX(bundle, req.Path)
			select {
			case p.exportCh <- portExportResult{reqID: reqID, snapshotID: req.SnapshotID, path: req.Path, err: err}:
			case <-ctx.Done():
			}
		}()
		return true, false

	case "portfolio_discard_export":
		snapID := cmd.Value
		if snapID == "" && len(cmd.Payload) > 0 {
			var req struct {
				SnapshotID string `json:"snapshotId"`
			}
			if json.Unmarshal(cmd.Payload, &req) == nil {
				snapID = req.SnapshotID
			}
		}
		p.coord.DiscardPinnedExport(snapID)
		reply(portfolioReplyBody{OK: true})
		return true, false
	}

	return false, false
}
