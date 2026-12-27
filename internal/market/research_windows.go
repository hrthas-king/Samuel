//go:build windows && (amd64 || arm64)

package market

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/hrthas-king/Samuel/internal/winapi"
)

var (
	advapi32Research   = winapi.DLL("advapi32.dll")
	regGetValueResProc = advapi32Research.NewProc("RegGetValueW")
)

// NewResearchClient gives on-demand research its own HTTP client on Windows,
// honoring both environment proxy variables and the Windows system proxy
// settings (HKCU Internet Settings) with HTTPS-only redirects.
func NewResearchClient() (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DisableCompression = true
	transport.Proxy = windowsSystemProxy
	dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = dialer.DialContext
	transport.TLSHandshakeTimeout = 4500 * time.Millisecond
	transport.ResponseHeaderTimeout = 45 * time.Second
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, previous []*http.Request) error {
			if req.URL.Scheme != "https" || len(previous) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	return client, nil
}

func windowsSystemProxy(req *http.Request) (*url.URL, error) {
	if proxyURL, err := http.ProxyFromEnvironment(req); err != nil || proxyURL != nil {
		return proxyURL, err
	}
	enabled, server, override := readWindowsProxySettings()
	if !enabled || server == "" {
		return nil, nil
	}
	if req.URL != nil && proxyBypassed(req.URL.Hostname(), override) {
		return nil, nil
	}
	raw := selectWindowsProxy(server, req.URL.Scheme)
	if raw == "" {
		return nil, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	return url.Parse(raw)
}

func readWindowsProxySettings() (bool, string, string) {
	const hkeyCurrentUser = 0x80000001
	subkey := winapi.UTF16(`Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	var enable uint32
	size := uint32(4)
	nameEnable := winapi.UTF16("ProxyEnable")
	r, _, _ := regGetValueResProc.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)), uintptr(unsafe.Pointer(nameEnable)), 0x10, 0, uintptr(unsafe.Pointer(&enable)), uintptr(unsafe.Pointer(&size)))
	if r != 0 || enable == 0 {
		return false, "", ""
	}
	readStr := func(valName string) string {
		name := winapi.UTF16(valName)
		var buf [1024]uint16
		cb := uint32(len(buf) * 2)
		ret, _, _ := regGetValueResProc.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subkey)), uintptr(unsafe.Pointer(name)), 0x2, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&cb)))
		if ret != 0 {
			return ""
		}
		return strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	}
	return true, readStr("ProxyServer"), readStr("ProxyOverride")
}

func selectWindowsProxy(server, scheme string) string {
	server = strings.TrimSpace(server)
	if !strings.Contains(server, "=") {
		return server
	}
	scheme = strings.ToLower(scheme)
	var fallback string
	for _, part := range strings.Split(server, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if k == scheme {
			return v
		}
		if k == "http" && fallback == "" {
			fallback = v
		}
		if k == "socks" && fallback == "" {
			fallback = "socks5://" + strings.TrimPrefix(v, "socks5://")
		}
	}
	return fallback
}

func proxyBypassed(host, override string) bool {
	if host == "" || override == "" {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || h == "127.0.0.1" || h == "::1" {
		return true
	}
	for _, item := range strings.Split(override, ";") {
		p := strings.ToLower(strings.TrimSpace(item))
		if p == "" {
			continue
		}
		if p == "<local>" && !strings.Contains(h, ".") {
			return true
		}
		if p == h {
			return true
		}
		if strings.HasPrefix(p, "*") && strings.HasSuffix(h, p[1:]) {
			return true
		}
	}
	return false
}
