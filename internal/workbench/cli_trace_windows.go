//go:build windows

package workbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (t *cliTrace) writeViewerScript(title string) error {
	t.cmdPath = filepath.Join(t.dir, "Samuel-CLI.ps1")
	safeTitle := strings.ReplaceAll(title, "'", "''")
	script := "$ErrorActionPreference = 'SilentlyContinue'\r\n" +
		"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\r\n" +
		"$Host.UI.RawUI.WindowTitle = 'Samuel Finance - " + safeTitle + "'\r\n" +
		"$dir = Split-Path -Parent $MyInvocation.MyCommand.Path\r\n" +
		"$log = Join-Path $dir 'progress.log'\r\n" +
		"$done = Join-Path $dir 'finished'\r\n" +
		"$seen = 0\r\n" +
		"while ($true) {\r\n" +
		"  if (Test-Path -LiteralPath $log) {\r\n" +
		"    $lines = Get-Content -LiteralPath $log -Encoding UTF8\r\n" +
		"    if ($lines -is [string]) { $lines = @($lines) }\r\n" +
		"    while ($seen -lt $lines.Count) {\r\n" +
		"      Write-Host $lines[$seen]\r\n" +
		"      $seen++\r\n" +
		"    }\r\n" +
		"  }\r\n" +
		"  if ((Test-Path -LiteralPath $done) -or -not (Test-Path -LiteralPath $log)) {\r\n" +
		"    break\r\n" +
		"  }\r\n" +
		"  Start-Sleep -Milliseconds 200\r\n" +
		"}\r\n" +
		"Write-Host ''\r\n" +
		"Write-Host '--- Task finished. Close this window anytime. ---'\r\n" +
		"Start-Sleep -Seconds 2\r\n"
	// Write UTF-8 with BOM so Windows PowerShell 5.1 displays Chinese cleanly.
	bom := []byte{0xEF, 0xBB, 0xBF}
	return os.WriteFile(t.cmdPath, append(bom, []byte(script)...), 0600)
}

func (t *cliTrace) openTerminal() error {
	if t == nil || t.cmdPath == "" {
		return nil
	}
	if wt, err := exec.LookPath("wt.exe"); err == nil {
		cmd := exec.Command(wt, "new-tab", "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", t.cmdPath)
		if cmd.Start() == nil {
			return nil
		}
	}
	cmd := exec.Command("cmd.exe", "/c", "start", "", "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", t.cmdPath)
	return cmd.Start()
}
