//go:build darwin || windows

package workbench

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/hrthas-king/Samuel/internal/app"
	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/bookkeeping"
	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/locale"
	"github.com/hrthas-king/Samuel/internal/market"
	"github.com/hrthas-king/Samuel/internal/portfolio"
	"github.com/hrthas-king/Samuel/internal/ui"
	sentinel "github.com/hrthas-king/Samuel/internal/us_market_sentinel"
)

const sessionCookieName = "samuel_workbench_session"

// Callbacks bridges the local Workbench UI with the host desktop runtime
// (Windows taskbar bar + Win32 tray + app.Engine).
type Callbacks struct {
	Version          string
	OnConfigChanged  func(next config.Config)
	OnRefresh        func()
	OnGroupChanged   func(groupID string)
	OnIntervalChange func(seconds int)
	GetAutostart     func() bool
	SetAutostart     func(enabled bool) error
	OnQuit           func()
}

type activeChart struct {
	symbol   string
	history  market.IntradayHistory
	provider string
	detail   market.DetailData
}

type chartView struct {
	market.IntradaySeries
	Symbol string                `json:"symbol"`
	Base   float64               `json:"base"`
	Digits int                   `json:"digits"`
	Detail ui.DetailPresentation `json:"detail"`
}

type groupItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"shortName"`
	Custom    bool   `json:"custom"`
}

type quoteItem struct {
	Symbol   string   `json:"symbol"`
	Name     string   `json:"name"`
	Ticker   string   `json:"ticker"`
	Session  string   `json:"session"`
	Badge    string   `json:"badge"`
	Time     string   `json:"time"`
	Price    string   `json:"price"`
	Currency string   `json:"currency"`
	Move     string   `json:"move"`
	Percent  *float64 `json:"percent,omitempty"`
	Healthy  bool     `json:"healthy"`
	Source   string   `json:"source"`
	Notice   string   `json:"notice"`
}

type framePayload struct {
	Version       string                       `json:"version"`
	Platform      string                       `json:"platform"`
	NativeDialogs bool                         `json:"nativeDialogs"`
	Autostart     bool                         `json:"autostart"`
	Language      string                       `json:"language"`
	Theme         string                       `json:"theme"`
	Interval      int                          `json:"interval"`
	UpIsRed       bool                         `json:"upIsRed"`
	ShowNet       bool                         `json:"showNet"`
	Status        string                       `json:"status"`
	Country       string                       `json:"country"`
	IP            string                       `json:"ip"`
	Latency       string                       `json:"latency"`
	Up            string                       `json:"up"`
	Down          string                       `json:"down"`
	Group         string                       `json:"group"`
	Groups        []groupItem                  `json:"groups"`
	Quotes        []quoteItem                  `json:"quotes"`
	Chart         *chartView                   `json:"chart,omitempty"`
	Portfolio     *portfolio.ValuationSnapshot `json:"portfolio,omitempty"`
	Notice        string                       `json:"notice"`
	Validating    bool                         `json:"validating"`
	BeijingNowMs  int64                        `json:"beijingNowMs"`
	BeijingTime   string                       `json:"beijingTime"`
	TimeSynced    bool                         `json:"timeSynced"`
	TimeSource    string                       `json:"timeSource,omitempty"`
	StoragePaths  map[string]string            `json:"storagePaths"`
}

type asyncTaskState struct {
	Kind       string   `json:"kind"`
	Running    bool     `json:"running"`
	Cancelling bool     `json:"cancelling"`
	CLITool    string   `json:"cliTool,omitempty"`
	ModelLabel string   `json:"modelLabel,omitempty"`
	CanOpenCLI bool     `json:"canOpenCli"`
	StagesOnly bool     `json:"stagesOnly"`
	Lines      []string `json:"lines,omitempty"`
	Error      string   `json:"error,omitempty"`
	StartedAt  string   `json:"startedAt,omitempty"`
	FinishedAt string   `json:"finishedAt,omitempty"`
}

type runningTask struct {
	state  asyncTaskState
	cancel context.CancelFunc
	trace  *cliTrace
	runID  uint64
}

type pinnedBook struct {
	book          bookkeeping.Book
	scope, period string
	at            time.Time
}

// Server hosts the embedded Samuel Finance 1.1.2 desktop workbench over loopback HTTP + SSE.
type Server struct {
	ctx      context.Context
	cancel   context.CancelFunc
	cb       Callbacks
	token    string
	listener net.Listener
	httpSrv  *http.Server
	addr     string

	mu          sync.Mutex
	cfg         config.Config
	snapshot    app.Snapshot
	notice      string
	validating  bool
	chart       activeChart
	intraday    *market.IntradayClient
	detail      *market.DetailClient
	chartNotify func()

	portSvc      *portfolio.Service
	portCoord    *portfolio.Coordinator
	portClient   *market.MenuClient
	portIntraday *market.IntradayClient
	portQuotes   chan portfolio.QuoteFetchResult
	portFX       chan portfolio.FXFetchResult
	portTicker   *time.Ticker

	bookMu    sync.Mutex
	bookStore bookkeeping.Store
	bookPins  map[string]pinnedBook

	taskMu       sync.Mutex
	taskSeq      uint64
	aiTask       *runningTask
	macroTask    *runningTask
	lastMacroCal *sentinel.Calibration

	sseMu      sync.Mutex
	sseClients map[chan string]struct{}
	broadcast  chan struct{}
}

func New(parent context.Context, cfg config.Config, cb Callbacks) (*Server, error) {
	if cb.Version == "" {
		cb.Version = "1.1.3"
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Server{
		ctx:        ctx,
		cancel:     cancel,
		cb:         cb,
		token:      hex.EncodeToString(raw[:]),
		cfg:        cfg,
		portQuotes: make(chan portfolio.QuoteFetchResult, 2),
		portFX:     make(chan portfolio.FXFetchResult, 2),
		bookPins:   make(map[string]pinnedBook),
		sseClients: make(map[chan string]struct{}),
		broadcast:  make(chan struct{}, 1),
	}
	s.chartNotify = func() { s.notifySSE() }
	s.portIntraday = market.NewIntradayClient(ctx, s.chartNotify)
	s.portSvc = portfolio.NewService("")
	s.portClient = market.NewMenuClient()
	s.portCoord = portfolio.NewCoordinator(s.portSvc, cfg.IntervalSeconds, s.portClient.Fetch, s.portClient.FetchUSDCNY)
	s.bookStore = bookkeeping.Store{Path: bookkeeping.Path(), Portfolio: s.portSvc}
	s.portTicker = time.NewTicker(time.Duration(app.QuotePollInterval(cfg.IntervalSeconds)) * time.Second)
	return s, nil
}

func (s *Server) Start() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("无法监听本地工作台端口: %w", err)
	}
	s.listener = ln
	s.addr = ln.Addr().String()
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	s.httpSrv = &http.Server{
		Handler:           s.securityMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go s.portfolioLoop()
	go s.broadcastLoop()
	go func() {
		_ = s.httpSrv.Serve(ln)
	}()
	return nil
}

func (s *Server) Addr() string {
	return s.addr
}

func (s *Server) Token() string {
	return s.token
}

func (s *Server) AuthURL(view string) string {
	if view == "" {
		view = "portfolio"
	}
	return fmt.Sprintf("http://%s/auth?token=%s&view=%s", s.addr, url.QueryEscape(s.token), url.QueryEscape(view))
}

func (s *Server) Open(view string) error {
	w, h := 1240, 820
	switch view {
	case "market":
		w, h = 920, 760
	case "bookkeeping":
		w, h = 1140, 790
	case "sentinel":
		w, h = 980, 780
	case "settings":
		w, h = 860, 700
	}
	if view == "portfolio" {
		s.portCoord.SetVisible(true)
		s.triggerPortfolioFetches(true)
	}
	return LaunchWindow(s.AuthURL(view), w, h)
}

func (s *Server) Close() {
	s.cancel()
	if s.portTicker != nil {
		s.portTicker.Stop()
	}
	s.taskMu.Lock()
	for _, t := range []*runningTask{s.aiTask, s.macroTask} {
		if t != nil {
			if t.cancel != nil {
				t.cancel()
			}
			if t.trace != nil {
				t.trace.discard()
			}
		}
	}
	s.taskMu.Unlock()
	if s.portCoord != nil {
		s.portCoord.FlushHistory()
	}
	if s.portClient != nil {
		s.portClient.Close()
	}
	if s.httpSrv != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = s.httpSrv.Shutdown(shutCtx)
		cancel()
	}
}

func (s *Server) Publish(snap app.Snapshot) {
	s.mu.Lock()
	s.snapshot = snap
	s.mu.Unlock()
	s.portCoord.ObserveMainQuotes(snap.Quotes, snap.At)
	s.notifySSE()
}

func (s *Server) SyncConfig(cfg config.Config) {
	s.mu.Lock()
	oldGroup := s.cfg.MarketGroup
	oldInterval := s.cfg.IntervalSeconds
	s.cfg = cfg
	if cfg.MarketGroup != oldGroup {
		s.chart = activeChart{}
	}
	s.mu.Unlock()
	if cfg.IntervalSeconds != oldInterval && config.ValidInterval(cfg.IntervalSeconds) {
		s.portCoord.SetInterval(cfg.IntervalSeconds)
		s.portTicker.Reset(time.Duration(app.QuotePollInterval(cfg.IntervalSeconds)) * time.Second)
	}
	s.notifySSE()
}

func (s *Server) portfolioLoop() {
	s.triggerPortfolioFetches(true)
	for {
		select {
		case <-s.ctx.Done():
			return
		case res := <-s.portQuotes:
			if s.portCoord.HandleQuoteFetch(res) {
				s.notifySSE()
			}
		case res := <-s.portFX:
			if s.portCoord.HandleFXFetch(res) {
				s.notifySSE()
			}
		case <-s.portTicker.C:
			startedQ := s.portCoord.StartQuoteFetch(s.ctx, false, s.portQuotes)
			startedFX := s.portCoord.StartFXFetch(s.ctx, false, s.portFX)
			if !startedQ && !startedFX && s.portCoord.EnsureTodayRecorded() {
				s.notifySSE()
			}
		}
	}
}

func (s *Server) triggerPortfolioFetches(force bool) {
	s.portCoord.StartQuoteFetch(s.ctx, force, s.portQuotes)
	s.portCoord.StartFXFetch(s.ctx, force, s.portFX)
}

func (s *Server) notifySSE() {
	select {
	case s.broadcast <- struct{}{}:
	default:
	}
}

func (s *Server) broadcastLoop() {
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.broadcast:
			// Coalesce burst updates cleanly (40ms debounce).
			timer := time.NewTimer(40 * time.Millisecond)
			select {
			case <-s.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			s.sseMu.Lock()
			hasClients := len(s.sseClients) > 0
			s.sseMu.Unlock()
			if !hasClients {
				continue
			}
			payload, err := json.Marshal(s.buildFrame(false))
			if err != nil {
				continue
			}
			msg := "event: frame\ndata: " + string(payload) + "\n\n"
			s.sseMu.Lock()
			for ch := range s.sseClients {
				select {
				case ch <- msg:
				default:
				}
			}
			s.sseMu.Unlock()
		}
	}
}

func (s *Server) buildFrame(startChart bool) framePayload {
	s.mu.Lock()
	cfg := s.cfg
	snap := s.snapshot
	notice := s.notice
	validating := s.validating
	var activeSym string
	if s.chart.symbol != "" {
		activeSym = s.chart.symbol
	}
	s.mu.Unlock()

	baseDir := filepath.Dir(config.Path())
	autostart := false
	if s.cb.GetAutostart != nil {
		autostart = s.cb.GetAutostart()
	}
	nowBJ := bjtime.Now()
	timeStatus := bjtime.CurrentStatus()
	f := framePayload{
		Version:       s.cb.Version,
		Platform:      runtime.GOOS,
		NativeDialogs: SupportsNativeDialogs,
		Autostart:     autostart,
		Language:      locale.Normalize(cfg.Language),
		Theme:         config.NormalizeTheme(cfg.Theme),
		Interval:      cfg.IntervalSeconds,
		UpIsRed:       cfg.UpIsRed,
		ShowNet:       cfg.ShowNetDetail,
		Status:        string(snap.Status),
		Country:       ui.Country(snap),
		IP:            snap.Geo.IP,
		Latency:       ui.CompactRTT(snap),
		Up:            "–",
		Down:          "–",
		Group:         cfg.MarketGroup,
		Groups:        make([]groupItem, 0, len(market.Groups)+len(cfg.CustomPairs)),
		Quotes:        []quoteItem{},
		Notice:        notice,
		Validating:    validating,
		BeijingNowMs:  nowBJ.UnixMilli(),
		BeijingTime:   nowBJ.Format("2006-01-02 15:04:05"),
		TimeSynced:    timeStatus.Synced,
		TimeSource:    timeStatus.Source,
		StoragePaths: map[string]string{
			"config":           config.Path(),
			"portfolio":        portfolio.LedgerPath(),
			"portfolioHistory": filepath.Join(baseDir, "portfolio_history.json"),
			"bookkeeping":      bookkeeping.Path(),
			"sentinel":         sentinel.DataDir(),
		},
	}
	if snap.Rates.Valid {
		f.Up, f.Down = ui.CompactSpeed(snap.Rates.Up), ui.CompactSpeed(snap.Rates.Down)
	}
	for _, g := range market.Groups {
		spec := market.GroupByID(g.ID)
		f.Groups = append(f.Groups, groupItem{
			ID:        g.ID,
			Name:      ui.GroupLabel(f.Language, spec),
			ShortName: ui.GroupShortLabel(f.Language, spec),
			Custom:    false,
		})
	}
	for _, pair := range cfg.CustomPairs {
		f.Groups = append(f.Groups, groupItem{
			ID:        pair.ID(),
			Name:      pair.Label(),
			ShortName: strings.ReplaceAll(pair.Label(), " / ", "/"),
			Custom:    true,
		})
	}
	views := snapshotViews(snap, cfg.MarketGroup)
	for _, v := range views {
		q := quoteItem{
			Symbol:  v.Symbol,
			Name:    ui.QuoteName(f.Language, v),
			Ticker:  market.TickerFor(v.Symbol),
			Session: ui.SessionName(f.Language, v),
			Badge:   v.EffectiveState().Badge(),
			Time:    ui.QuoteTime(f.Language, v.Quote),
			Price:   "–",
			Healthy: v.Healthy,
			Notice:  locale.Text(f.Language, v.Reason),
		}
		if val := v.Quote; val != nil {
			q.Price = fmt.Sprintf("%.*f", market.PriceDecimals(v.Symbol), val.Price)
			q.Currency = val.Currency
			q.Move = fmt.Sprintf("%+.*f", market.PriceDecimals(v.Symbol), val.ChangeAbs)
			pct := val.ChangePercent
			q.Percent = &pct
			q.Source = val.QuoteSource
			if tag := val.FeedTag(nowBJ); tag != "" {
				q.Source += " · " + locale.Text(f.Language, tag)
			}
		}
		f.Quotes = append(f.Quotes, q)
	}
	if activeSym != "" {
		for _, v := range views {
			if v.Symbol == activeSym {
				s.mu.Lock()
				if s.intraday == nil {
					s.intraday = market.NewIntradayClient(s.ctx, s.chartNotify)
					s.detail = market.NewDetailClient(s.ctx, s.chartNotify)
				}
				f.Chart = s.updateActiveChartLocked(v, f.Language, nowBJ, startChart)
				s.mu.Unlock()
				break
			}
		}
	}
	s.portSvc.UpdateDayStartPrices(s.portIntraday)
	pSnap := s.portCoord.Snapshot()
	f.Portfolio = &pSnap
	return f
}

func (s *Server) updateActiveChartLocked(v market.View, lang string, now time.Time, start bool) *chartView {
	c := &s.chart
	out := &chartView{
		Symbol:         c.symbol,
		Digits:         market.PriceDecimals(v.Symbol),
		IntradaySeries: c.history.Read(v, now, s.intraday),
	}
	if q := v.Quote; q != nil {
		provider := q.QuoteSource + "/" + q.QuoteType
		start = start || provider != c.provider
		c.provider = provider
		out.Base = q.Previous()
		if !start {
			c.detail = s.detail.ReadRegularHistory(*q, true, c.detail)
		}
	}
	c.detail = s.detail.Read(v, ui.QuoteName(lang, v), lang, start, c.detail)
	out.Detail = ui.PresentDetail(v, c.detail, lang, now)
	return out
}

func snapshotViews(s app.Snapshot, groupID string) []market.View {
	if s.MarketGroup == groupID && len(s.Quotes) > 0 {
		return s.Quotes
	}
	g := market.GroupByID(groupID)
	list := make([]market.View, 0, len(g.Symbols))
	for _, sym := range g.Symbols {
		list = append(list, market.View{Symbol: sym})
	}
	return list
}

func (s *Server) validToken(candidate string) bool {
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(s.token)) == 1
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	if hdr := r.Header.Get("X-Samuel-Token"); hdr != "" && s.validToken(hdr) {
		return true
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil && s.validToken(cookie.Value) {
		return true
	}
	return false
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "" && r.Host != s.addr {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/auth" {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if !s.isAuthenticated(r) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+s.addr {
					writeJSONError(w, http.StatusForbidden, "invalid origin")
					return
				}
			}
		} else if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			if !s.isAuthenticated(r) {
				http.Error(w, "Please open Samuel Finance from the desktop app tray or taskbar.", http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 8<<20))
	return dec.Decode(dst)
}

func (s *Server) saveConfigLocked(next config.Config) error {
	if err := config.Save(next); err != nil {
		return err
	}
	if err := market.SetCustomPairs(next.CustomPairs); err != nil {
		return err
	}
	oldGroup := s.cfg.MarketGroup
	oldInterval := s.cfg.IntervalSeconds
	s.cfg = next
	if next.MarketGroup != oldGroup {
		s.chart = activeChart{}
		market.SetActiveGroup(next.MarketGroup)
	}
	if next.IntervalSeconds != oldInterval {
		s.portCoord.SetInterval(next.IntervalSeconds)
		s.portTicker.Reset(time.Duration(app.QuotePollInterval(next.IntervalSeconds)) * time.Second)
	}
	cb := s.cb
	go func() {
		if cb.OnConfigChanged != nil {
			cb.OnConfigChanged(next)
		}
		if next.MarketGroup != oldGroup && cb.OnGroupChanged != nil {
			cb.OnGroupChanged(next.MarketGroup)
		}
		if next.IntervalSeconds != oldInterval && cb.OnIntervalChange != nil {
			cb.OnIntervalChange(next.IntervalSeconds)
		}
	}()
	return nil
}

func ensureTempXLSX(writeFn func(path string) error) ([]byte, error) {
	tmp, err := os.CreateTemp("", "samuel-export-*.xlsx")
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(path)
	if err := writeFn(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
