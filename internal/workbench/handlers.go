//go:build darwin || windows

package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/bookkeeping"
	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/locale"
	"github.com/hrthas-king/Samuel/internal/market"
	"github.com/hrthas-king/Samuel/internal/portfolio"
	sentinel "github.com/hrthas-king/Samuel/internal/us_market_sentinel"
	"github.com/hrthas-king/Samuel/internal/xlsx"
)

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth", s.handleAuth)
	mux.HandleFunc("/api/events", s.handleSSE)
	mux.HandleFunc("/api/frame", s.handleFrame)
	mux.HandleFunc("/api/market/open", s.handleMarketOpen)
	mux.HandleFunc("/api/market/close", s.handleMarketClose)
	mux.HandleFunc("/api/market/refresh", s.handleMarketRefresh)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/custom-pairs/add", s.handleAddPair)
	mux.HandleFunc("/api/custom-pairs/remove", s.handleRemovePair)
	mux.HandleFunc("/api/system/reveal", s.handleRevealPath)
	mux.HandleFunc("/api/system/open-json", s.handleOpenJSONDialog)

	// Portfolio endpoints
	mux.HandleFunc("/api/portfolio/snapshot", s.handlePortfolioSnapshot)
	mux.HandleFunc("/api/portfolio/visible", s.handlePortfolioVisible)
	mux.HandleFunc("/api/portfolio/refresh", s.handlePortfolioRefresh)
	mux.HandleFunc("/api/portfolio/performance", s.handlePortfolioPerformance)
	mux.HandleFunc("/api/portfolio/lookup", s.handlePortfolioLookup)
	mux.HandleFunc("/api/portfolio/preview-tx", s.handlePortfolioPreviewTx)
	mux.HandleFunc("/api/portfolio/submit-tx", s.handlePortfolioSubmitTx)
	mux.HandleFunc("/api/portfolio/preview-edit-tx", s.handlePortfolioPreviewEditTx)
	mux.HandleFunc("/api/portfolio/submit-edit-tx", s.handlePortfolioSubmitEditTx)
	mux.HandleFunc("/api/portfolio/delete-tx", s.handlePortfolioDeleteTx)
	mux.HandleFunc("/api/portfolio/delete-position", s.handlePortfolioDeletePosition)
	mux.HandleFunc("/api/portfolio/add-opening", s.handlePortfolioAddOpening)
	mux.HandleFunc("/api/portfolio/supplement", s.handlePortfolioSupplement)
	mux.HandleFunc("/api/portfolio/split-manual", s.handlePortfolioSplitManual)
	mux.HandleFunc("/api/portfolio/set-net-invested", s.handlePortfolioSetNetInvested)
	mux.HandleFunc("/api/portfolio/preview-import", s.handlePortfolioPreviewImport)
	mux.HandleFunc("/api/portfolio/apply-import", s.handlePortfolioApplyImport)
	mux.HandleFunc("/api/portfolio/export-xlsx", s.handlePortfolioExportXLSX)
	mux.HandleFunc("/api/portfolio/reset-corrupt", s.handlePortfolioResetCorrupt)
	mux.HandleFunc("/api/portfolio/reset-corrupt-history", s.handlePortfolioResetCorruptHistory)

	// Portfolio AI endpoints
	mux.HandleFunc("/api/portfolio-ai/latest", s.handlePortfolioAILatest)
	mux.HandleFunc("/api/portfolio-ai/run", s.handlePortfolioAIRun)
	mux.HandleFunc("/api/portfolio-ai/status", s.handlePortfolioAIStatus)
	mux.HandleFunc("/api/portfolio-ai/open-cli", s.handlePortfolioAIOpenCLI)
	mux.HandleFunc("/api/portfolio-ai/cancel", s.handlePortfolioAICancel)

	// Bookkeeping endpoints
	mux.HandleFunc("/api/bookkeeping/query", s.handleBookkeepingQuery)
	mux.HandleFunc("/api/bookkeeping/mutate", s.handleBookkeepingMutate)
	mux.HandleFunc("/api/bookkeeping/export-xlsx", s.handleBookkeepingExportXLSX)

	// Macro Sentinel endpoints
	mux.HandleFunc("/api/sentinel/latest", s.handleSentinelLatest)
	mux.HandleFunc("/api/sentinel/run", s.handleSentinelRun)
	mux.HandleFunc("/api/sentinel/status", s.handleSentinelStatus)
	mux.HandleFunc("/api/sentinel/open-cli", s.handleSentinelOpenCLI)
	mux.HandleFunc("/api/sentinel/cancel", s.handleSentinelCancel)
	mux.HandleFunc("/api/sentinel/calibrate", s.handleSentinelCalibrate)
	mux.HandleFunc("/api/sentinel/settings", s.handleSentinelSettings)
	mux.HandleFunc("/api/sentinel/models", s.handleSentinelModels)

	mux.HandleFunc("/favicon.ico", s.handleEmbeddedAsset("web/favicon.ico", "image/x-icon"))
	mux.HandleFunc("/icon.png", s.handleEmbeddedAsset("web/icon.png", "image/png"))
	mux.HandleFunc("/manifest.webmanifest", s.handleEmbeddedAsset("web/manifest.webmanifest", "application/manifest+json; charset=utf-8"))

	sub, err := fs.Sub(webAssets, "web")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(sub)))
	}
}

func (s *Server) handleEmbeddedAsset(assetPath, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := webAssets.ReadFile(assetPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if !s.validToken(token) {
		http.Error(w, "invalid token", http.StatusForbidden)
		return
	}
	view := r.URL.Query().Get("view")
	switch view {
	case "market", "portfolio", "bookkeeping", "sentinel", "settings":
	default:
		view = "portfolio"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/#"+view, http.StatusFound)
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 4)
	s.sseMu.Lock()
	s.sseClients[ch] = struct{}{}
	s.sseMu.Unlock()
	defer func() {
		s.sseMu.Lock()
		delete(s.sseClients, ch)
		s.sseMu.Unlock()
	}()
	if data, err := json.Marshal(s.buildFrame(false)); err == nil {
		fmt.Fprintf(w, "event: frame\ndata: %s\n\n", data)
		flusher.Flush()
	}
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case msg := <-ch:
			_, _ = w.Write([]byte(msg))
			flusher.Flush()
		case <-keepalive.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			flusher.Flush()
		}
	}
}

func (s *Server) handleFrame(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.buildFrame(false))
}

func (s *Server) handleMarketOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol string `json:"symbol"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	if s.chart.symbol != req.Symbol {
		s.chart = activeChart{symbol: req.Symbol}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.buildFrame(true))
}

func (s *Server) handleMarketClose(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.chart = activeChart{}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMarketRefresh(w http.ResponseWriter, r *http.Request) {
	go bjtime.Sync(s.ctx)
	if s.cb.OnRefresh != nil {
		s.cb.OnRefresh()
	}
	s.portCoord.ResetInFlight()
	s.triggerPortfolioFetches(true)
	writeJSON(w, http.StatusOK, s.buildFrame(true))
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.buildFrame(false))
		return
	}
	var req struct {
		Language  *string `json:"language,omitempty"`
		Theme     *string `json:"theme,omitempty"`
		Interval  *int    `json:"interval,omitempty"`
		UpIsRed   *bool   `json:"upIsRed,omitempty"`
		ShowNet   *bool   `json:"showNet,omitempty"`
		Group     *string `json:"group,omitempty"`
		Autostart *bool   `json:"autostart,omitempty"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Autostart != nil && s.cb.SetAutostart != nil {
		if err := s.cb.SetAutostart(*req.Autostart); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.mu.Lock()
	next := s.cfg
	reloadNews := false
	if req.Language != nil && locale.Valid(*req.Language) {
		if next.Language != *req.Language {
			reloadNews = true
		}
		next.Language = *req.Language
	}
	if req.Theme != nil && config.ValidTheme(*req.Theme) {
		next.Theme = *req.Theme
	}
	if req.Interval != nil && config.ValidInterval(*req.Interval) {
		next.IntervalSeconds = *req.Interval
	}
	if req.UpIsRed != nil {
		next.UpIsRed = *req.UpIsRed
	}
	if req.ShowNet != nil {
		next.ShowNetDetail = *req.ShowNet
	}
	if req.Group != nil && next.HasMarketGroup(*req.Group) {
		next.MarketGroup = *req.Group
	}
	if reloadNews {
		s.chart.detail.News = market.DetailResult[[]market.NewsItem]{}
	}
	err := s.saveConfigLocked(next)
	s.mu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.notifySSE()
	writeJSON(w, http.StatusOK, s.buildFrame(reloadNews))
}

func (s *Server) handleAddPair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		First  string `json:"first"`
		Second string `json:"second"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	lang := locale.Normalize(s.cfg.Language)
	s.validating = true
	s.notice = ""
	s.mu.Unlock()
	s.notifySSE()

	pair, err := market.ValidateCustomPair(r.Context(), req.First, req.Second)
	s.mu.Lock()
	s.validating = false
	if err != nil {
		msg := locale.Text(lang, err.Error())
		s.notice = msg
		s.mu.Unlock()
		s.notifySSE()
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}
	next, addErr := s.cfg.AddPair(pair)
	if addErr != nil {
		s.notice = addErr.Error()
		s.mu.Unlock()
		s.notifySSE()
		writeJSONError(w, http.StatusBadRequest, addErr.Error())
		return
	}
	saveErr := s.saveConfigLocked(next)
	s.mu.Unlock()
	if saveErr != nil {
		writeJSONError(w, http.StatusBadRequest, saveErr.Error())
		return
	}
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "frame": s.buildFrame(false)})
}

func (s *Server) handleRemovePair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	next, err := s.cfg.RemovePair(req.ID)
	if err == nil {
		err = s.saveConfigLocked(next)
	}
	s.mu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "frame": s.buildFrame(false)})
}

func (s *Server) handleRevealPath(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := RevealInFileManager(req.Path); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOpenJSONDialog(w http.ResponseWriter, r *http.Request) {
	if !SupportsNativeDialogs {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "supported": false})
		return
	}
	path, picked, err := NativeOpenJSON("选择期初持仓 JSON 文件 / Choose Opening Portfolio JSON")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !picked {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": true})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("无法读取文件: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "rawJson": string(data)})
}

// --- Portfolio Handlers ---

func (s *Server) handlePortfolioSnapshot(w http.ResponseWriter, r *http.Request) {
	s.portSvc.UpdateDayStartPrices(s.portIntraday)
	snap := s.portCoord.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioVisible(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Visible bool `json:"visible"`
	}
	_ = decodeBody(r, &req)
	s.portCoord.SetVisible(req.Visible)
	if req.Visible {
		s.triggerPortfolioFetches(true)
	}
	snap := s.portCoord.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioRefresh(w http.ResponseWriter, r *http.Request) {
	s.portCoord.ResetInFlight()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioPerformance(w http.ResponseWriter, r *http.Request) {
	perf, err := s.portCoord.Performance()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "performance": perf})
}

func (s *Server) handlePortfolioLookup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Market string `json:"market"`
		Code   string `json:"code"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := portfolio.NormalizeSymbol(req.Market, req.Code)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	type lookupReply struct {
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
	if info.Market == portfolio.MarketManual {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"lookup": lookupReply{Market: info.Market, Currency: info.Currency, Decimals: 2},
		})
		return
	}
	lCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	resp := lookupReply{
		Symbol:   info.Symbol,
		Code:     info.Code,
		Market:   info.Market,
		Name:     market.AliasFor(info.Symbol),
		Currency: info.Currency,
		Decimals: market.PriceDecimals(info.Symbol),
	}
	batch, fErr := s.portClient.Fetch(lCtx, []string{info.Symbol})
	if fErr != nil {
		resp.Err = fErr.Error()
	} else if res := batch[info.Symbol]; res.Quote != nil {
		q := res.Quote
		p := q.Price
		resp.Price = &p
		resp.Name = q.DisplayName()
		resp.Session = q.Session
		if q.TradeTime > 0 {
			resp.QuoteTime = portfolio.FormatSortableTime(time.Unix(q.TradeTime, 0))
		}
		if q.Currency != "" {
			resp.Currency = q.Currency
		}
	} else if res.Err != "" {
		resp.Err = res.Err
	}
	if info.Currency == "USD" {
		if fx, ok := s.portCoord.LatestFXRate(); ok && fx.Rate > 0 {
			rate := fx.Rate
			resp.FXRate = &rate
			resp.FXSource = fx.Source
			if fx.At > 0 {
				resp.FXAt = portfolio.FormatSortableTime(time.Unix(fx.At, 0))
			}
		} else if fx, fxErr := s.portClient.FetchUSDCNY(lCtx); fxErr == nil && fx.Rate > 0 {
			rate := fx.Rate
			resp.FXRate = &rate
			resp.FXSource = fx.Source
			if fx.At > 0 {
				resp.FXAt = portfolio.FormatSortableTime(time.Unix(fx.At, 0))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": resp.Err == "" || resp.Price != nil, "error": resp.Err, "lookup": resp})
}

func (s *Server) handlePortfolioPreviewTx(w http.ResponseWriter, r *http.Request) {
	var tx portfolio.Transaction
	if err := decodeBody(r, &tx); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev := s.portSvc.PreviewTransaction(tx)
	writeJSON(w, http.StatusOK, map[string]any{"ok": prev.Valid, "error": prev.Error, "txPreview": prev})
}

func (s *Server) handlePortfolioSubmitTx(w http.ResponseWriter, r *http.Request) {
	var tx portfolio.Transaction
	if err := decodeBody(r, &tx); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	tv, err := s.portSvc.ApplyTransaction(tx)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "txView": tv, "snapshot": snap})
}

func (s *Server) handlePortfolioPreviewEditTx(w http.ResponseWriter, r *http.Request) {
	var tx portfolio.Transaction
	if err := decodeBody(r, &tx); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev := s.portSvc.PreviewEditTransaction(tx)
	writeJSON(w, http.StatusOK, map[string]any{"ok": prev.Valid, "error": prev.Error, "txPreview": prev})
}

func (s *Server) handlePortfolioSubmitEditTx(w http.ResponseWriter, r *http.Request) {
	var tx portfolio.Transaction
	if err := decodeBody(r, &tx); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	tv, err := s.portSvc.ApplyEditTransaction(tx)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "txView": tv, "snapshot": snap})
}

func (s *Server) handlePortfolioDeleteTx(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.DeleteTransaction(req.ID); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioDeletePosition(w http.ResponseWriter, r *http.Request) {
	var req portfolio.DeletePositionRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.DeletePosition(req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioAddOpening(w http.ResponseWriter, r *http.Request) {
	var req portfolio.AddOpeningRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.AddOpeningDirect(req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioSupplement(w http.ResponseWriter, r *http.Request) {
	var req portfolio.SupplementRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.SupplementOpeningPosition(req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioSplitManual(w http.ResponseWriter, r *http.Request) {
	var req portfolio.SplitManualRequest
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.SplitManualPosition(req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioSetNetInvested(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Known  bool   `json:"known"`
		Amount string `json:"amount"`
		Note   string `json:"note"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	if err := s.portSvc.SetOpeningNetInvested(req.Known, req.Amount, req.Note); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "snapshot": snap})
}

func (s *Server) handlePortfolioPreviewImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		RawJSON string `json:"rawJson"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := readImportPayload(req.Path, req.RawJSON)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev, err := s.portSvc.ImportOpeningPreview(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "importPreview": prev})
}

func (s *Server) handlePortfolioApplyImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path              string `json:"path"`
		RawJSON           string `json:"rawJson"`
		ConfirmIfExisting bool   `json:"confirmIfExisting"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := readImportPayload(req.Path, req.RawJSON)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.PushMarketCache()
	prev, err := s.portSvc.ImportOpeningApply(raw, req.ConfirmIfExisting)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error(), "importPreview": prev})
		return
	}
	s.portCoord.SyncSymbols()
	s.triggerPortfolioFetches(true)
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "importPreview": prev, "snapshot": snap})
}

func readImportPayload(path, rawJSON string) ([]byte, error) {
	if strings.TrimSpace(rawJSON) != "" {
		return []byte(rawJSON), nil
	}
	if strings.TrimSpace(path) != "" {
		return os.ReadFile(path)
	}
	return nil, errors.New("未提供导入文件路径或内容")
}

func (s *Server) handlePortfolioExportXLSX(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SnapshotID string `json:"snapshotId"`
		UseNative  bool   `json:"useNative"`
	}
	_ = decodeBody(r, &req)
	snap, err := s.portCoord.PinExport(req.SnapshotID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer s.portCoord.DiscardPinnedExport(snap.SnapshotID)
	bundle, ok := s.portCoord.GetPinnedExport(snap.SnapshotID)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "导出快照已失效")
		return
	}
	suggested := fmt.Sprintf("Samuel_持仓_%s.xlsx", bjtime.Now().Format("20060102_150405"))
	if req.UseNative && SupportsNativeDialogs {
		path, picked, err := NativeSaveXLSX("导出持仓 Excel / Export Portfolio Workbook", suggested)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !picked {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": true})
			return
		}
		if err := portfolio.ExportXLSX(bundle, path); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "exportPath": path, "filename": filepath.Base(path)})
		return
	}
	data, err := ensureTempXLSX(func(path string) error {
		return portfolio.ExportXLSX(bundle, path)
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="Samuel_Portfolio_`+bjtime.Now().Format("20060102_150405")+`.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handlePortfolioResetCorrupt(w http.ResponseWriter, r *http.Request) {
	backup, err := s.portSvc.ResetCorruptFile()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.portCoord.SyncSymbols()
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backupPath": backup, "snapshot": snap})
}

func (s *Server) handlePortfolioResetCorruptHistory(w http.ResponseWriter, r *http.Request) {
	backup, err := s.portSvc.ResetCorruptHistoryFile()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap := s.portCoord.Snapshot()
	s.notifySSE()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backupPath": backup, "snapshot": snap})
}

// --- Portfolio AI Handlers ---

func (s *Server) handlePortfolioAILatest(w http.ResponseWriter, r *http.Request) {
	res, err := sentinel.LatestPortfolioAI()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "report": res, "task": s.snapshotTask(true)})
}

func (s *Server) handlePortfolioAIStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": s.snapshotTask(true)})
}

func (s *Server) handlePortfolioAIRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force       bool `json:"force"`
		HideAmounts bool `json:"hideAmounts"`
	}
	_ = decodeBody(r, &req)

	s.taskMu.Lock()
	if s.aiTask != nil && s.aiTask.state.Running {
		st := s.readTaskStateLocked(s.aiTask)
		s.taskMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
		return
	}
	if s.aiTask != nil && s.aiTask.trace != nil {
		s.aiTask.trace.discard()
	}
	cliTool, modelLabel := sentinel.ActiveCLIBackend()
	var trace *cliTrace
	progressPath := ""
	if cliTool != "" {
		initial := "正在准备持仓 AI 分析… / Preparing portfolio AI analysis…"
		if req.HideAmounts {
			initial = "已隐藏金额：终端仅显示执行阶段 / Amounts hidden: showing stages only"
		}
		if tr, err := newCLITrace("Samuel Finance", "持仓 AI 总结 ("+cliTool+")", initial); err == nil {
			trace = tr
			progressPath = tr.logPath
			// Samuel Finance 1.1.2 behavior: auto-open terminal for local CLI runs!
			_ = tr.openTerminal()
		}
	}
	runCtx, cancel := context.WithCancel(s.ctx)
	s.taskSeq++
	id := s.taskSeq
	task := &runningTask{
		runID:  id,
		cancel: cancel,
		trace:  trace,
		state: asyncTaskState{
			Kind:       "portfolio_ai",
			Running:    true,
			CLITool:    cliTool,
			ModelLabel: modelLabel,
			CanOpenCLI: trace != nil,
			StagesOnly: req.HideAmounts,
			StartedAt:  bjtime.Now().Format("15:04:05"),
		},
	}
	s.aiTask = task
	st := s.readTaskStateLocked(task)
	s.taskMu.Unlock()

	go func() {
		_, err := sentinel.RunPortfolioAI(runCtx, req.Force, progressPath, req.HideAmounts)
		s.taskMu.Lock()
		if s.aiTask != nil && s.aiTask.runID == id {
			s.aiTask.state.Running = false
			s.aiTask.state.Cancelling = false
			s.aiTask.state.FinishedAt = bjtime.Now().Format("15:04:05")
			if err != nil {
				s.aiTask.state.Error = err.Error()
				if s.aiTask.trace != nil {
					s.aiTask.trace.finish("分析结束 / Finished: " + err.Error())
				}
			} else if s.aiTask.trace != nil {
				s.aiTask.trace.finish("完成 / Completed")
			}
		}
		s.taskMu.Unlock()
		s.notifySSE()
	}()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
}

func (s *Server) handlePortfolioAIOpenCLI(w http.ResponseWriter, r *http.Request) {
	s.taskMu.Lock()
	tr := (*cliTrace)(nil)
	if s.aiTask != nil {
		tr = s.aiTask.trace
	}
	s.taskMu.Unlock()
	if tr == nil {
		writeJSONError(w, http.StatusBadRequest, "当前没有可打开的 CLI 进度任务")
		return
	}
	if err := tr.openTerminal(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePortfolioAICancel(w http.ResponseWriter, r *http.Request) {
	s.taskMu.Lock()
	if s.aiTask != nil && s.aiTask.state.Running && s.aiTask.cancel != nil {
		s.aiTask.state.Cancelling = true
		s.aiTask.cancel()
	}
	st := s.readTaskStateLocked(s.aiTask)
	s.taskMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
}

// --- Bookkeeping Handlers ---

func (s *Server) handleBookkeepingQuery(w http.ResponseWriter, r *http.Request) {
	var q bookkeeping.Query
	if r.Method == http.MethodPost {
		if err := decodeBody(r, &q); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if q.Zone == "" {
		q.Zone = "Asia/Shanghai"
	}
	s.bookMu.Lock()
	b, err := s.bookStore.Read(q.Zone)
	s.bookMu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := b.Snapshot(q, bjtime.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "view": view})
}

func (s *Server) handleBookkeepingMutate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
		bookkeeping.Mutation
		Query bookkeeping.Query `json:"query"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Query.Zone == "" {
		req.Query.Zone = "Asia/Shanghai"
	}
	if req.Action == "add" || req.Action == "edit" || req.Action == "delete" {
		s.portCoord.PushMarketCache()
	}
	s.bookMu.Lock()
	b, err := s.bookStore.Change(req.Action, req.Query.Zone, req.Mutation, bjtime.Now())
	s.bookMu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	view, err := b.Snapshot(req.Query, bjtime.Now())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	investmentChanged := req.ExpectedPortfolio != nil && b.PortfolioRevision != nil && *req.ExpectedPortfolio != *b.PortfolioRevision
	if investmentChanged || req.Type == bookkeeping.InvestmentTransfer {
		s.portCoord.SyncSymbols()
		s.notifySSE()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "view": view, "investmentChanged": investmentChanged})
}

func (s *Server) handleBookkeepingExportXLSX(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope             string            `json:"scope"`
		Period            string            `json:"period"`
		ExpectedRevision  *int64            `json:"expectedRevision"`
		ExpectedPortfolio *int64            `json:"expectedPortfolioRevision,omitempty"`
		Query             bookkeeping.Query `json:"query"`
		UseNative         bool              `json:"useNative"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Query.Zone == "" {
		req.Query.Zone = "Asia/Shanghai"
	}
	now := bjtime.Now()
	s.bookMu.Lock()
	b, err := s.bookStore.Read(req.Query.Zone)
	s.bookMu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	portfolioChanged := req.ExpectedPortfolio != nil && (b.PortfolioRevision == nil || *b.PortfolioRevision != *req.ExpectedPortfolio)
	if req.ExpectedRevision != nil && (*req.ExpectedRevision != b.Revision || portfolioChanged) {
		writeJSONError(w, http.StatusConflict, "导出前请刷新账本 / Refresh before export")
		return
	}
	sheets, err := b.Workbook(req.Scope, req.Period, now)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	suggested := fmt.Sprintf("Samuel_记账_%s.xlsx", req.Period)
	if req.UseNative && SupportsNativeDialogs {
		path, picked, err := NativeSaveXLSX("导出记账 Excel / Export Bookkeeping Workbook", suggested)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !picked {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": true})
			return
		}
		if err := xlsx.Save(sheets, path); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "exportPath": path, "filename": filepath.Base(path)})
		return
	}
	data, err := ensureTempXLSX(func(path string) error {
		return xlsx.Save(sheets, path)
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="Samuel_Bookkeeping_%s.xlsx"`, req.Period))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// --- Macro Sentinel Handlers ---

func (s *Server) handleSentinelLatest(w http.ResponseWriter, r *http.Request) {
	style := r.URL.Query().Get("style")
	res, err := sentinel.LatestMacro(style)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.taskMu.Lock()
	cal := s.lastMacroCal
	s.taskMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "report": res, "calibration": cal, "task": s.snapshotTask(false)})
}

func (s *Server) handleSentinelStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": s.snapshotTask(false)})
}

func (s *Server) handleSentinelRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Style string `json:"style"`
		Force bool   `json:"force"`
	}
	_ = decodeBody(r, &req)
	if req.Style == "" {
		req.Style = sentinel.Left
	}
	s.taskMu.Lock()
	if s.macroTask != nil && s.macroTask.state.Running {
		st := s.readTaskStateLocked(s.macroTask)
		s.taskMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
		return
	}
	if s.macroTask != nil && s.macroTask.trace != nil {
		s.macroTask.trace.discard()
	}
	cliTool, modelLabel := sentinel.ActiveCLIBackend()
	var trace *cliTrace
	progressPath := ""
	if cliTool != "" {
		if tr, err := newCLITrace("Samuel Finance", "美股宏观研判 ("+cliTool+")", "正在读取宏观与市场数据… / Reading macro & market data…"); err == nil {
			trace = tr
			progressPath = tr.logPath
		}
	}
	runCtx, cancel := context.WithCancel(s.ctx)
	s.taskSeq++
	id := s.taskSeq
	task := &runningTask{
		runID:  id,
		cancel: cancel,
		trace:  trace,
		state: asyncTaskState{
			Kind:       "macro",
			Running:    true,
			CLITool:    cliTool,
			ModelLabel: modelLabel,
			CanOpenCLI: trace != nil,
			StartedAt:  bjtime.Now().Format("15:04:05"),
		},
	}
	s.macroTask = task
	st := s.readTaskStateLocked(task)
	s.taskMu.Unlock()

	go func() {
		_, err := sentinel.RunMacro(runCtx, req.Style, req.Force, progressPath)
		s.taskMu.Lock()
		if s.macroTask != nil && s.macroTask.runID == id {
			s.macroTask.state.Running = false
			s.macroTask.state.Cancelling = false
			s.macroTask.state.FinishedAt = bjtime.Now().Format("15:04:05")
			if err != nil {
				s.macroTask.state.Error = err.Error()
				if s.macroTask.trace != nil {
					s.macroTask.trace.finish("研判结束 / Finished: " + err.Error())
				}
			} else if s.macroTask.trace != nil {
				s.macroTask.trace.finish("完成 / Completed")
			}
		}
		s.taskMu.Unlock()
		s.notifySSE()
	}()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
}

func (s *Server) handleSentinelOpenCLI(w http.ResponseWriter, r *http.Request) {
	s.taskMu.Lock()
	tr := (*cliTrace)(nil)
	if s.macroTask != nil {
		tr = s.macroTask.trace
	}
	s.taskMu.Unlock()
	if tr == nil {
		writeJSONError(w, http.StatusBadRequest, "当前没有可打开的 CLI 进度任务")
		return
	}
	if err := tr.openTerminal(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSentinelCancel(w http.ResponseWriter, r *http.Request) {
	s.taskMu.Lock()
	if s.macroTask != nil && s.macroTask.state.Running && s.macroTask.cancel != nil {
		s.macroTask.state.Cancelling = true
		s.macroTask.cancel()
	}
	st := s.readTaskStateLocked(s.macroTask)
	s.taskMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": st})
}

func (s *Server) handleSentinelCalibrate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force bool `json:"force"`
	}
	_ = decodeBody(r, &req)
	cal, err := sentinel.CalibrateMacro(r.Context(), req.Force)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.taskMu.Lock()
	s.lastMacroCal = &cal
	s.taskMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "calibration": cal})
}

func (s *Server) handleSentinelSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		prefs, err := sentinel.GetPreferences()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": prefs})
		return
	}
	var changes map[string]string
	if err := decodeBody(r, &changes); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	prefs, err := sentinel.SavePreferences(r.Context(), changes)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": prefs})
}

func (s *Server) handleSentinelModels(w http.ResponseWriter, r *http.Request) {
	tool := strings.TrimSpace(r.URL.Query().Get("tool"))
	customPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if tool != "agy" && tool != "opencode" && tool != "codex" && tool != "claude" {
		writeJSONError(w, http.StatusBadRequest, "不支持的模型工具")
		return
	}
	models := sentinel.ListCLIModels(r.Context(), tool, customPath)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "models": models})
}

func (s *Server) snapshotTask(ai bool) asyncTaskState {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	if ai {
		return s.readTaskStateLocked(s.aiTask)
	}
	return s.readTaskStateLocked(s.macroTask)
}

func (s *Server) readTaskStateLocked(t *runningTask) asyncTaskState {
	if t == nil {
		return asyncTaskState{}
	}
	st := t.state
	if t.trace != nil {
		st.Lines = t.trace.readLines()
	}
	return st
}
