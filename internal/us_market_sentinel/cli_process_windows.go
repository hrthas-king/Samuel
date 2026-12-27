//go:build windows

package sentinel

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

func cliCandidates(tool, home string) []string {
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")
	exts := []string{".exe", ".cmd", ".bat", ""}
	dirs := []string{
		filepath.Join(home, ".local", "bin"),
	}
	if appData != "" {
		dirs = append(dirs, filepath.Join(appData, "npm"))
	}
	if localAppData != "" {
		dirs = append(dirs, filepath.Join(localAppData, "Programs", tool))
	}
	switch tool {
	case "codex":
		if localAppData != "" {
			dirs = append(dirs, filepath.Join(localAppData, "Programs", "Codex"))
		}
	case "claude":
		dirs = append(dirs, filepath.Join(home, ".claude", "local"))
	case "agy":
		dirs = append(dirs, filepath.Join(home, ".gemini", "antigravity", "bin"))
		if localAppData != "" {
			dirs = append(dirs, filepath.Join(localAppData, "Programs", "Antigravity", "bin"))
		}
	case "opencode":
		dirs = append(dirs, filepath.Join(home, ".opencode", "bin"), filepath.Join(home, ".bun", "bin"))
	}
	var out []string
	for _, d := range dirs {
		for _, ext := range exts {
			out = append(out, filepath.Join(d, tool+ext))
		}
	}
	return out
}

func cliBasePaths(path string) []string {
	paths := []string{filepath.Dir(path)}
	if appData := os.Getenv("APPDATA"); appData != "" {
		paths = append(paths, filepath.Join(appData, "npm"))
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		paths = append(paths, filepath.Join(localAppData, "Microsoft", "WinGet", "Links"))
	}
	return paths
}

func configureCLIProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP,
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
