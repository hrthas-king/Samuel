//go:build darwin || windows

package workbench

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

type cliTrace struct {
	mu      sync.Mutex
	dir     string
	logPath string
	cmdPath string
	done    bool
}

func newCLITrace(appName, label, initialLine string) (*cliTrace, error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	dir := filepath.Join(os.TempDir(), "Samuel-CLI-"+hex.EncodeToString(id[:]))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	title := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, label)
	logPath := filepath.Join(dir, "progress.log")
	header := appName + " · " + title + "\n" + initialLine + "\n"
	if err := os.WriteFile(logPath, []byte(header), 0600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	t := &cliTrace{dir: dir, logPath: logPath}
	if err := t.writeViewerScript(title); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return t, nil
}

func (t *cliTrace) finish(message string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.done {
		return
	}
	t.done = true
	if message != "" {
		if f, err := os.OpenFile(t.logPath, os.O_WRONLY|os.O_APPEND, 0600); err == nil {
			_, _ = f.WriteString(message + "\n")
			_ = f.Close()
		}
	}
	_ = os.WriteFile(filepath.Join(t.dir, "finished"), []byte("done\n"), 0600)
}

func (t *cliTrace) readLines() []string {
	if t == nil {
		return nil
	}
	raw, err := os.ReadFile(t.logPath)
	if err != nil {
		return nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	return lines
}

func (t *cliTrace) discard() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_ = os.RemoveAll(t.dir)
}
