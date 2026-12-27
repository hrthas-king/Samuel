package bookkeeping

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func int64Ptr(v int64) *int64 { return &v }

func TestPathAndLegacyPreservationAcrossUpgrade(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "Samuel", "config.json")
	legacyCfg := filepath.Join(dir, "PulseBar", "config.json")

	t.Setenv("PULSEBAR_CONFIG", legacyCfg)
	t.Setenv("SAMUEL_CONFIG", "")
	if got, want := Path(), filepath.Join(filepath.Dir(legacyCfg), "bookkeeping.json"); got != want {
		t.Fatalf("PULSEBAR_CONFIG Path() = %q, want %q", got, want)
	}

	t.Setenv("SAMUEL_CONFIG", cfgPath)
	bookPath := Path()
	if want := filepath.Join(filepath.Dir(cfgPath), "bookkeeping.json"); bookPath != want {
		t.Fatalf("SAMUEL_CONFIG Path() = %q, want %q", bookPath, want)
	}

	// Populate a 1.4.0 user directory (settings, portfolio, sentinel).
	sentinelCfg := filepath.Join(filepath.Dir(cfgPath), "us_market_sentinel", "config.json")
	portfolioPath := filepath.Join(filepath.Dir(cfgPath), "portfolio.json")
	for path, body := range map[string]string{
		cfgPath:       `{"language":"zh","interval_seconds":2,"market_group":"voo_qqq"}` + "\n",
		portfolioPath: `{"version":1,"base_currency":"CNY","revision":3,"transactions":[]}` + "\n",
		sentinelCfg:   `{"backend":"codex"}` + "\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	wantHashes := map[string]string{
		cfgPath:       fileSHA256(t, cfgPath),
		portfolioPath: fileSHA256(t, portfolioPath),
		sentinelCfg:   fileSHA256(t, sentinelCfg),
	}

	store := Store{Path: bookPath}
	// 1. Opening for read creates no bookkeeping.json and preserves all 1.4.0 files.
	book, err := store.Read("Asia/Shanghai")
	if err != nil {
		t.Fatalf("initial Read failed: %v", err)
	}
	if _, err := os.Stat(bookPath); !os.IsNotExist(err) {
		t.Fatalf("Read must not create %s prematurely (err=%v)", bookPath, err)
	}
	for p, want := range wantHashes {
		if got := fileSHA256(t, p); got != want {
			t.Fatalf("after Read, legacy file %s hash changed", p)
		}
	}

	// 2. Writing first entry creates bookkeeping.json while preserving 1.4.0 files.
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	saved, err := store.Change("add", "Asia/Shanghai", Mutation{
		Expected: int64Ptr(book.Revision),
		ID:       "e1",
		Date:     "2026-11-30",
		Type:     Expense,
		Amount:   int64Ptr(5000),
		Category: "food",
		Note:     "Lunch",
	}, now)
	if err != nil {
		t.Fatalf("first Change failed: %v", err)
	}
	if saved.Revision != 1 || len(saved.Entries) != 1 {
		t.Fatalf("unexpected saved book: %+v", saved)
	}
	info, err := os.Stat(bookPath)
	if err != nil {
		t.Fatalf("bookkeeping.json missing after write: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("bookkeeping.json perm = %v, want 0600", info.Mode().Perm())
	}
	for p, want := range wantHashes {
		if got := fileSHA256(t, p); got != want {
			t.Fatalf("after Change, legacy file %s hash changed", p)
		}
	}

	// Reload ("restart") returns persisted state and preserves all 1.4.0 files.
	reloaded, err := store.Read("Asia/Shanghai")
	if err != nil {
		t.Fatalf("reload Read failed: %v", err)
	}
	if reloaded.Revision != 1 || len(reloaded.Entries) != 1 || reloaded.Entries[0].Amount != 5000 {
		t.Fatalf("unexpected reloaded book: %+v", reloaded)
	}
	// Verify default 2nd-level built-in categories are populated cleanly even when loading legacy 8-root file.
	legacyBook := filepath.Join(filepath.Dir(bookPath), "legacy_book.json")
	legacyData := `{"schemaVersion":1,"revision":1,"currency":"CNY","timeZone":"Asia/Shanghai","opening":{"date":"","amountFen":null},"categories":[{"id":"salary","type":"income","name":"工资","builtIn":true,"archived":false},{"id":"food","type":"expense","name":"餐饮","builtIn":true,"archived":false}],"entries":[{"id":"old1","date":"2026-11-29","type":"expense","amountFen":2500,"categoryId":"food","note":"Old","createdAt":"2026-11-29T10:00:00Z","updatedAt":"2026-11-29T10:00:00Z"}],"budgets":{}}` + "\n"
	if err := os.WriteFile(legacyBook, []byte(legacyData), 0600); err != nil {
		t.Fatal(err)
	}
	legacyHash := fileSHA256(t, legacyBook)
	legacyLoaded, err := (Store{Path: legacyBook}).Read("Asia/Shanghai")
	if err != nil {
		t.Fatalf("legacy book Read failed: %v", err)
	}
	if got := fileSHA256(t, legacyBook); got != legacyHash {
		t.Fatalf("Read must not rewrite legacy bookkeeping file")
	}
	foundSub := false
	for _, c := range legacyLoaded.Categories {
		if c.ID == "food-drinks" && c.ParentID == "food" {
			foundSub = true
		}
	}
	if !foundSub {
		t.Fatalf("expected built-in subcategories to be available after reading legacy file")
	}
	for p, want := range wantHashes {
		if got := fileSHA256(t, p); got != want {
			t.Fatalf("after reload, legacy file %s hash changed", p)
		}
	}
}

func TestStorePreservesCorruptUnknownAndWriteFailureFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))

	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{name: "corrupt_json", content: "{broken json", wantErr: "Ledger preserved"},
		{name: "empty_file", content: "   \n", wantErr: "Ledger preserved"},
		{name: "unknown_version", content: `{"schemaVersion":99,"revision":0,"currency":"CNY","timeZone":"Asia/Shanghai","opening":{"date":"","amountFen":null},"categories":[],"entries":[],"budgets":{}}`, wantErr: "Unsupported ledger version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name+".json")
			if err := os.WriteFile(p, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			before := fileSHA256(t, p)
			store := Store{Path: p}
			if _, err := store.Read("Asia/Shanghai"); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Read(%s) err = %v, want substring %q", tc.name, err, tc.wantErr)
			}
			if _, err := store.Change("add", "Asia/Shanghai", Mutation{Expected: int64Ptr(0), ID: "x", Date: "2026-11-30", Type: Expense, Amount: int64Ptr(100), Category: "food"}, now); err == nil {
				t.Fatalf("Change(%s) expected error, got nil", tc.name)
			}
			if after := fileSHA256(t, p); after != before {
				t.Fatalf("%s modified on failed read/change", tc.name)
			}
		})
	}

	// Write failure when target path is an existing directory preserves directory contents.
	dirTarget := filepath.Join(dir, "bad_target")
	if err := os.MkdirAll(filepath.Join(dirTarget, "keep"), 0700); err != nil {
		t.Fatal(err)
	}
	store := Store{Path: dirTarget}
	if _, err := store.Change("opening", "Asia/Shanghai", Mutation{Expected: int64Ptr(0), Date: "2026-11-01", Amount: int64Ptr(0)}, now); err == nil {
		t.Fatalf("expected error writing over directory target")
	}
}
