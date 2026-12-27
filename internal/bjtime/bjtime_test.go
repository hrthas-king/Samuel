package bjtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLocationAndLoadLocationAlwaysResolveBeijing(t *testing.T) {
	loc := Location()
	if loc == nil {
		t.Fatal("Location() returned nil")
	}
	_, off := time.Date(2026, 6, 1, 0, 0, 0, 0, loc).Zone()
	if off != 8*3600 {
		t.Fatalf("expected UTC+8 offset, got %d", off)
	}
	for _, name := range []string{"", "Asia/Shanghai"} {
		got, err := LoadLocation(name)
		if err != nil || got == nil {
			t.Fatalf("LoadLocation(%q) failed: %v", name, err)
		}
		_, off = time.Date(2026, 12, 27, 0, 0, 0, 0, got).Zone()
		if off != 8*3600 {
			t.Fatalf("LoadLocation(%q) offset=%d, want 28800", name, off)
		}
	}
}

func TestObserveHTTPDateAppliesLargeDriftAndIgnoresSmallJitter(t *testing.T) {
	defer ResetForTest()

	t0 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(200 * time.Millisecond)

	// Within 2s deadband -> applied offset stays 0, Synced=true
	if ok := ObserveHTTPDate("test.local", "Sun, 27 Dec 2026 10:00:01 GMT", t0, t1); !ok {
		t.Fatal("expected valid Date header to succeed")
	}
	st := CurrentStatus()
	if !st.Synced || st.OffsetMs != 0 || st.Source != "test.local" {
		t.Fatalf("unexpected deadband status: %+v", st)
	}

	// 13 hours ahead -> drift applied cleanly
	if ok := ObserveHTTPDate("ntp.test", "Sun, 27 Dec 2026 23:00:00 GMT", t0, t1); !ok {
		t.Fatal("expected drifted Date header to succeed")
	}
	st = CurrentStatus()
	wantMs := (13*time.Hour - 100*time.Millisecond).Milliseconds()
	if !st.Synced || st.OffsetMs != wantMs {
		t.Fatalf("got offsetMs=%d, want %d", st.OffsetMs, wantMs)
	}

	// Now() always reports UTC+8
	now := Now()
	_, off := now.Zone()
	if off != 8*3600 {
		t.Fatalf("Now() zone offset=%d, want 28800", off)
	}
}

func TestSyncFromHTTPServer(t *testing.T) {
	defer ResetForTest()
	target := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", target.Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	st := SyncFrom(context.Background(), srv.Client(), []string{srv.URL})
	if !st.Synced {
		t.Fatalf("expected SyncFrom to succeed: %+v", st)
	}
	diff := time.Duration(st.OffsetMs)*time.Millisecond - 2*time.Hour
	if diff < -5*time.Second || diff > 5*time.Second {
		t.Fatalf("expected ~2h offset, got %v", time.Duration(st.OffsetMs)*time.Millisecond)
	}
}
