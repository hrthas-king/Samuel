//go:build darwin || windows

package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/config"
)

func TestWorkbenchAuthSecurityAndCoreFlows(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SAMUEL_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("PULSEBAR_CONFIG", "")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Default()
	srv, err := New(ctx, cfg, Callbacks{Version: "1.1.2"})
	if err != nil {
		t.Fatalf("New server: %v", err)
	}
	if err := srv.Start(); err != nil {
		t.Fatalf("Start server: %v", err)
	}
	defer srv.Close()

	base := "http://" + srv.Addr()
	client := &http.Client{Timeout: 5 * time.Second}

	// 1. Unauthenticated API call must be rejected.
	resp, err := client.Get(base + "/api/frame")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/frame = %d, want 401", resp.StatusCode)
	}

	// 2. Evil Origin header on POST must be rejected even with valid token.
	evilReq, _ := http.NewRequest(http.MethodPost, base+"/api/settings", strings.NewReader(`{"theme":"dark"}`))
	evilReq.Header.Set("X-Samuel-Token", srv.Token())
	evilReq.Header.Set("Origin", "https://evil.example")
	evilResp, err := client.Do(evilReq)
	if err != nil {
		t.Fatal(err)
	}
	evilResp.Body.Close()
	if evilResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin POST = %d, want 403", evilResp.StatusCode)
	}

	postJSON := func(path string, body any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(raw))
		req.Header.Set("X-Samuel-Token", srv.Token())
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer r.Body.Close()
		outRaw, _ := io.ReadAll(r.Body)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("POST %s status %d: %s", path, r.StatusCode, string(outRaw))
		}
		var out map[string]any
		if err := json.Unmarshal(outRaw, &out); err != nil {
			t.Fatalf("decode %s: %v (%s)", path, err, string(outRaw))
		}
		return out
	}

	// 3. Static web assets & /auth cookie exchange work cleanly.
	noRedir := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	authResp, err := noRedir.Get(srv.AuthURL("bookkeeping"))
	if err != nil {
		t.Fatal(err)
	}
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusFound || authResp.Header.Get("Location") != "/#bookkeeping" {
		t.Fatalf("/auth response = %d loc=%q", authResp.StatusCode, authResp.Header.Get("Location"))
	}
	cookies := authResp.Cookies()
	if len(cookies) == 0 || cookies[0].Name != sessionCookieName || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}
	idxReq, _ := http.NewRequest(http.MethodGet, base+"/", nil)
	idxReq.AddCookie(cookies[0])
	idxResp, err := client.Do(idxReq)
	if err != nil {
		t.Fatal(err)
	}
	idxBody, _ := io.ReadAll(idxResp.Body)
	idxResp.Body.Close()
	if idxResp.StatusCode != http.StatusOK || !strings.Contains(string(idxBody), "Samuel Finance") {
		t.Fatalf("GET / failed: %d", idxResp.StatusCode)
	}
	for _, iconPath := range []string{"/favicon.ico", "/icon.png"} {
		iconResp, err := client.Get(base + iconPath)
		if err != nil {
			t.Fatalf("GET %s: %v", iconPath, err)
		}
		iconBytes, _ := io.ReadAll(iconResp.Body)
		iconResp.Body.Close()
		if iconResp.StatusCode != http.StatusOK || len(iconBytes) < 100 {
			t.Fatalf("GET %s failed: status=%d len=%d", iconPath, iconResp.StatusCode, len(iconBytes))
		}
	}

	// 4. Settings update persists theme & language.
	setRes := postJSON("/api/settings", map[string]any{"theme": "dark", "language": "en"})
	if setRes["theme"] != "dark" || setRes["language"] != "en" {
		t.Fatalf("unexpected settings reply: %+v", setRes)
	}

	// 5. Portfolio opening + Excel export bytes (PK zip header).
	openRes := postJSON("/api/portfolio/add-opening", map[string]any{
		"account":               "主力账户",
		"cashCurrency":          "CNY",
		"cashAmount":            "10000",
		"addPosition":           true,
		"market":                "MANUAL",
		"name":                  "场外纳指测试",
		"snapshotMarketValue":   "20000",
		"snapshotUnrealizedPnl": "2000",
	})
	snap := openRes["snapshot"].(map[string]any)
	snapID := snap["snapshotId"].(string)
	if snapID == "" {
		t.Fatal("missing snapshotId")
	}
	expReq, _ := http.NewRequest(http.MethodPost, base+"/api/portfolio/export-xlsx", strings.NewReader(`{"snapshotId":"`+snapID+`","useNative":false}`))
	expReq.Header.Set("X-Samuel-Token", srv.Token())
	expResp, err := client.Do(expReq)
	if err != nil {
		t.Fatal(err)
	}
	xlsxBytes, _ := io.ReadAll(expResp.Body)
	expResp.Body.Close()
	if expResp.StatusCode != http.StatusOK || len(xlsxBytes) < 100 || string(xlsxBytes[:2]) != "PK" {
		t.Fatalf("invalid portfolio xlsx export: status=%d len=%d", expResp.StatusCode, len(xlsxBytes))
	}

	// 6. Bookkeeping opening + linked investment transfer synced into Portfolio!
	today := bjtime.Today()
	qRes := postJSON("/api/bookkeeping/query", map[string]any{"timeZone": "Asia/Shanghai"})
	view := qRes["view"].(map[string]any)
	rev := int64(view["revision"].(float64))

	openBk := postJSON("/api/bookkeeping/mutate", map[string]any{
		"action":           "opening",
		"expectedRevision": rev,
		"date":             today,
		"amountFen":        500000, // 5000.00 CNY
		"query":            map[string]any{"timeZone": "Asia/Shanghai"},
	})
	rev = int64(openBk["view"].(map[string]any)["revision"].(float64))
	var portRev *int64
	if pr, ok := openBk["view"].(map[string]any)["portfolioRevision"].(float64); ok {
		v := int64(pr)
		portRev = &v
	}

	invRes := postJSON("/api/bookkeeping/mutate", map[string]any{
		"action":                    "add",
		"expectedRevision":          rev,
		"expectedPortfolioRevision": portRev,
		"id":                        "inv-test-1",
		"date":                      today,
		"type":                      "investment_transfer",
		"amountFen":                 100000, // 1000.00 CNY transferred to portfolio
		"portfolioAccount":          "主力账户",
		"note":                      "定投转入",
		"query":                     map[string]any{"timeZone": "Asia/Shanghai"},
	})
	bkView := invRes["view"].(map[string]any)
	if int64(bkView["cashFen"].(float64)) != 400000 {
		t.Fatalf("expected bookkeeping cash 400000 fen after 1000 transfer, got %v", bkView["cashFen"])
	}

	// 7. Sentinel settings round-trip (redacts API key).
	postJSON("/api/sentinel/settings", map[string]any{
		"backend": "api",
		"baseURL": "https://example.test/v1",
		"model":   "test-model",
		"apiKey":  "super-secret-key",
	})
	sReq, _ := http.NewRequest(http.MethodGet, base+"/api/sentinel/settings", nil)
	sReq.Header.Set("X-Samuel-Token", srv.Token())
	sResp, err := client.Do(sReq)
	if err != nil {
		t.Fatal(err)
	}
	sBody, _ := io.ReadAll(sResp.Body)
	sResp.Body.Close()
	if strings.Contains(string(sBody), "super-secret-key") || !strings.Contains(string(sBody), `"hasAPIKey":true`) {
		t.Fatalf("sentinel settings leaked or dropped key: %s", string(sBody))
	}
}
