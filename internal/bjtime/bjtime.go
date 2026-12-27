// Package bjtime provides canonical Beijing time (Asia/Shanghai, UTC+8)
// synchronized online from reliable HTTPS Date headers with graceful offline fallback.
package bjtime

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// ZoneName is the canonical IANA identifier for Beijing time.
	ZoneName = "Asia/Shanghai"

	// deadband ignores sub-2s deltas because HTTP Date headers have 1s resolution.
	deadband = 2 * time.Second

	syncInterval = 10 * time.Minute
	retryDelay   = 15 * time.Second
	probeTimeout = 5 * time.Second
)

var (
	beijingLoc = loadBeijingLocation()

	offsetNanos atomic.Int64

	statusMu sync.RWMutex
	status   Status

	defaultEndpoints = []string{
		"https://www.baidu.com/",
		"https://www.cloudflare.com/",
		"https://www.apple.com/library/test/success.html",
		"https://api.github.com/",
	}
)

// Status describes the latest online Beijing time synchronization state.
type Status struct {
	Synced   bool      `json:"synced"`
	Source   string    `json:"source,omitempty"`
	OffsetMs int64     `json:"offsetMs"`
	SyncedAt time.Time `json:"syncedAt,omitempty"`
}

func loadBeijingLocation() *time.Location {
	if loc, err := time.LoadLocation(ZoneName); err == nil && loc != nil {
		return loc
	}
	return time.FixedZone(ZoneName, 8*3600)
}

// Location returns the canonical Asia/Shanghai (UTC+8) location, never nil.
func Location() *time.Location {
	return beijingLoc
}

// LoadLocation loads an IANA timezone, always succeeding for empty or Asia/Shanghai
// even on Windows systems without external zoneinfo files.
func LoadLocation(zone string) (*time.Location, error) {
	z := strings.TrimSpace(zone)
	if z == "" || z == ZoneName {
		if loc, err := time.LoadLocation(ZoneName); err == nil && loc != nil {
			return loc, nil
		}
		return beijingLoc, nil
	}
	return time.LoadLocation(z)
}

// Now returns the current time synchronized to online Beijing time (UTC+8).
func Now() time.Time {
	return time.Now().Add(time.Duration(offsetNanos.Load())).In(beijingLoc)
}

// Today returns the current YYYY-MM-DD calendar date in synchronized Beijing time.
func Today() string {
	return Now().Format(time.DateOnly)
}

// InBeijing converts any instant into canonical Asia/Shanghai (UTC+8).
func InBeijing(t time.Time) time.Time {
	return t.In(beijingLoc)
}

// CurrentStatus returns the latest network synchronization status.
func CurrentStatus() Status {
	statusMu.RLock()
	defer statusMu.RUnlock()
	return status
}

// ObserveHTTPDate parses an RFC1123/RFC850/ANSI HTTP Date header measured
// between local request start t0 and response arrival t1, updating the global
// clock offset when valid.
func ObserveHTTPDate(source, dateHeader string, t0, t1 time.Time) bool {
	if strings.TrimSpace(dateHeader) == "" {
		return false
	}
	serverUTC, err := http.ParseTime(strings.TrimSpace(dateHeader))
	if err != nil {
		return false
	}
	// Reject implausible server dates (e.g. broken captive portals returning 1970).
	if serverUTC.Year() < 2020 || serverUTC.Year() > 2100 {
		return false
	}
	if t1.Before(t0) {
		t1 = t0
	}
	rtt := t1.Sub(t0)
	localMid := t0.Add(rtt / 2)
	delta := serverUTC.Sub(localMid)
	applied := delta
	if applied >= -deadband && applied <= deadband {
		applied = 0
	}
	offsetNanos.Store(int64(applied))
	statusMu.Lock()
	status = Status{
		Synced:   true,
		Source:   source,
		OffsetMs: applied.Milliseconds(),
		SyncedAt: t1.Add(applied).In(beijingLoc),
	}
	statusMu.Unlock()
	return true
}

// Sync probes reliable HTTPS endpoints in parallel and adopts the first valid
// HTTP Date header to synchronize Beijing time.
func Sync(ctx context.Context) Status {
	return SyncFrom(ctx, nil, defaultEndpoints)
}

// SyncFrom runs parallel HEAD probes against the supplied endpoints.
func SyncFrom(ctx context.Context, client *http.Client, endpoints []string) Status {
	if len(endpoints) == 0 {
		return CurrentStatus()
	}
	if client == nil {
		tr := &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: 4 * time.Second,
		}
		defer tr.CloseIdleConnections()
		client = &http.Client{
			Transport: tr,
			Timeout:   probeTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	type probeResult struct {
		source string
		date   string
		t0, t1 time.Time
	}
	ch := make(chan probeResult, len(endpoints))
	var wg sync.WaitGroup
	for _, rawURL := range endpoints {
		wg.Add(1)
		go func(endpoint string) {
			defer wg.Done()
			req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, endpoint, nil)
			if err != nil {
				return
			}
			req.Header.Set("User-Agent", "Samuel-Finance/1.1")
			req.Header.Set("Cache-Control", "no-cache")
			t0 := time.Now()
			resp, err := client.Do(req)
			t1 := time.Now()
			if err != nil {
				return
			}
			dateHdr := resp.Header.Get("Date")
			_ = resp.Body.Close()
			if dateHdr == "" {
				return
			}
			host := endpoint
			if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
				host = u.Host
			}
			select {
			case ch <- probeResult{source: host, date: dateHdr, t0: t0, t1: t1}:
			default:
			}
		}(rawURL)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	for res := range ch {
		if ObserveHTTPDate(res.source, res.date, res.t0, res.t1) {
			cancel()
			return CurrentStatus()
		}
	}
	return CurrentStatus()
}

// StartSync launches background online Beijing time synchronization until ctx is canceled.
func StartSync(ctx context.Context) {
	go func() {
		st := Sync(ctx)
		delay := syncInterval
		if !st.Synced {
			delay = retryDelay
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				st = Sync(ctx)
				if !st.Synced {
					timer.Reset(retryDelay)
				} else {
					timer.Reset(syncInterval)
				}
			}
		}
	}()
}

// SetOffsetForTest overrides the synchronized offset for unit tests.
func SetOffsetForTest(offset time.Duration) {
	offsetNanos.Store(int64(offset))
}

// ResetForTest clears synchronized offset and status for unit tests.
func ResetForTest() {
	offsetNanos.Store(0)
	statusMu.Lock()
	status = Status{}
	statusMu.Unlock()
}
