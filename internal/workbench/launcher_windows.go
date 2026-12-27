//go:build windows

package workbench

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/winapi"
)

var (
	wbUser32             = winapi.DLL("user32.dll")
	wbKernel32           = winapi.DLL("kernel32.dll")
	wbEnumWindows        = wbUser32.NewProc("EnumWindows")
	wbIsWindowVisible    = wbUser32.NewProc("IsWindowVisible")
	wbGetClassName       = wbUser32.NewProc("GetClassNameW")
	wbGetWindowText      = wbUser32.NewProc("GetWindowTextW")
	wbLoadImage          = wbUser32.NewProc("LoadImageW")
	wbGetSystemMetrics   = wbUser32.NewProc("GetSystemMetrics")
	wbSendMessageTimeout = wbUser32.NewProc("SendMessageTimeoutW")
	wbGetModuleHandle    = wbKernel32.NewProc("GetModuleHandleW")

	wbIconsOnce sync.Once
	wbBigIcon   uintptr
	wbSmallIcon uintptr

	wbEnumMu      sync.Mutex
	wbEnumApplied map[uintptr]int
	wbEnumSetIcon func(uintptr)
	wbEnumCBOnce  sync.Once
	wbEnumCB      uintptr
)

// LaunchWindow opens the requested Samuel Finance workbench view in a clean
// isolated Microsoft Edge / Chrome desktop app window (falling back to the
// default browser if neither is installed), and applies the native Samuel
// application icon to the launched window so the Windows taskbar shows the
// native Samuel icon instead of a generic browser globe.
func LaunchWindow(authURL string, width, height int) error {
	if width <= 0 {
		width = 1240
	}
	if height <= 0 {
		height = 800
	}
	profileDir := filepath.Join(filepath.Dir(config.Path()), "WorkbenchProfile")
	_ = os.MkdirAll(profileDir, 0700)
	icoPath := ensureNativeIconFile(profileDir)

	if browser := findChromiumAppBrowser(); browser != "" {
		cmd := exec.Command(
			browser,
			"--app="+authURL,
			"--user-data-dir="+profileDir,
			fmt.Sprintf("--window-size=%d,%d", width, height),
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-features=msEdgeSidebarV2",
		)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			go applyNativeIconToWorkbenchWindows(icoPath)
			return nil
		}
	}
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", authURL)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func ensureNativeIconFile(profileDir string) string {
	data, err := webAssets.ReadFile("web/favicon.ico")
	if err != nil || len(data) == 0 {
		return ""
	}
	path := filepath.Join(profileDir, "Samuel.ico")
	if info, err := os.Stat(path); err == nil && info.Size() == int64(len(data)) {
		return path
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return ""
	}
	return path
}

func nativeAppIcons(icoPath string) (big, small uintptr) {
	wbIconsOnce.Do(func() {
		const (
			imageIcon      = 1
			lrLoadFromFile = 0x0010
			smCXIcon       = 11
			smCYIcon       = 12
			smCXSmIcon     = 49
			smCYSmIcon     = 50
		)
		bigW, _, _ := wbGetSystemMetrics.Call(smCXIcon)
		bigH, _, _ := wbGetSystemMetrics.Call(smCYIcon)
		if bigW < 32 {
			bigW, bigH = 48, 48
		}
		smW, _, _ := wbGetSystemMetrics.Call(smCXSmIcon)
		smH, _, _ := wbGetSystemMetrics.Call(smCYSmIcon)
		if smW < 16 {
			smW, smH = 16, 16
		}
		// Prefer the executable's own embedded native "APP" icon resource.
		hInst, _, _ := wbGetModuleHandle.Call(0)
		if hInst != 0 {
			name := winapi.UTF16("APP")
			wbBigIcon, _, _ = wbLoadImage.Call(hInst, uintptr(unsafe.Pointer(name)), imageIcon, bigW, bigH, 0)
			wbSmallIcon, _, _ = wbLoadImage.Call(hInst, uintptr(unsafe.Pointer(name)), imageIcon, smW, smH, 0)
			runtime.KeepAlive(name)
		}
		// Fallback to the extracted embedded Samuel.ico (e.g. during go test / dev runs).
		if (wbBigIcon == 0 || wbSmallIcon == 0) && icoPath != "" {
			p := winapi.UTF16(icoPath)
			if wbBigIcon == 0 {
				wbBigIcon, _, _ = wbLoadImage.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, bigW, bigH, lrLoadFromFile)
			}
			if wbSmallIcon == 0 {
				wbSmallIcon, _, _ = wbLoadImage.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, smW, smH, lrLoadFromFile)
			}
			runtime.KeepAlive(p)
		}
	})
	return wbBigIcon, wbSmallIcon
}

func ensureWorkbenchEnumCB() uintptr {
	wbEnumCBOnce.Do(func() {
		wbEnumCB = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
			vis, _, _ := wbIsWindowVisible.Call(hwnd)
			if vis == 0 {
				return 1
			}
			var clsBuf [64]uint16
			n, _, _ := wbGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
			if n == 0 {
				return 1
			}
			cls := syscall.UTF16ToString(clsBuf[:n])
			if !strings.HasPrefix(cls, "Chrome_WidgetWin_") {
				return 1
			}
			var titleBuf [256]uint16
			tn, _, _ := wbGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
			if tn == 0 {
				return 1
			}
			title := syscall.UTF16ToString(titleBuf[:tn])
			if strings.Contains(title, "Samuel Finance") {
				if wbEnumApplied[hwnd] < 3 {
					wbEnumSetIcon(hwnd)
					wbEnumApplied[hwnd]++
				}
			}
			return 1
		})
	})
	return wbEnumCB
}

func applyNativeIconToWorkbenchWindows(icoPath string) {
	bigIcon, smallIcon := nativeAppIcons(icoPath)
	if bigIcon == 0 && smallIcon == 0 {
		return
	}
	const (
		wmSetIcon       = 0x0080
		iconSmall       = 0
		iconBig         = 1
		smtoAbortIfHung = 0x0002
		iconTimeoutMs   = 300
	)
	setIcons := func(hwnd uintptr) {
		var res uintptr
		if bigIcon != 0 {
			wbSendMessageTimeout.Call(hwnd, wmSetIcon, iconBig, bigIcon, smtoAbortIfHung, iconTimeoutMs, uintptr(unsafe.Pointer(&res)))
		}
		if smallIcon != 0 {
			wbSendMessageTimeout.Call(hwnd, wmSetIcon, iconSmall, smallIcon, smtoAbortIfHung, iconTimeoutMs, uintptr(unsafe.Pointer(&res)))
		}
	}

	cb := ensureWorkbenchEnumCB()
	applied := make(map[uintptr]int)
	deadline := time.Now().Add(8 * time.Second)

	for time.Now().Before(deadline) {
		wbEnumMu.Lock()
		wbEnumApplied = applied
		wbEnumSetIcon = setIcons
		wbEnumWindows.Call(cb, 0)
		wbEnumApplied = nil
		wbEnumSetIcon = nil
		wbEnumMu.Unlock()

		// Stop early once we have reinforced every matched window a couple of times.
		if len(applied) > 0 {
			allDone := true
			for _, count := range applied {
				if count < 3 {
					allDone = false
					break
				}
			}
			if allDone {
				return
			}
			time.Sleep(450 * time.Millisecond)
		} else {
			time.Sleep(150 * time.Millisecond)
		}
	}
}

func findChromiumAppBrowser() string {
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	local := os.Getenv("LOCALAPPDATA")
	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(local, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	for _, name := range []string{"msedge.exe", "chrome.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// RevealInFileManager selects the exported file in Windows Explorer.
func RevealInFileManager(path string) error {
	if path == "" {
		return nil
	}
	cmd := exec.Command("explorer.exe", "/select,"+filepath.Clean(path))
	return cmd.Start()
}
