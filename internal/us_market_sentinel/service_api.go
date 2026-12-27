//go:build darwin || windows

package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
	"github.com/hrthas-king/Samuel/internal/config"
	"github.com/hrthas-king/Samuel/internal/market"
)

// ModelPreferences is the exported view of sentinel model & FRED preferences.
type ModelPreferences = modelPreferences

// DataDir returns the active us_market_sentinel storage directory adjacent to config.Path().
func DataDir() string {
	return filepath.Join(filepath.Dir(config.Path()), "us_market_sentinel")
}

// GetPreferences returns redacted model & FRED preferences.
func GetPreferences() (ModelPreferences, error) {
	env, err := settings(DataDir())
	if err != nil {
		return ModelPreferences{}, err
	}
	return preferences(env), nil
}

// SavePreferences validates and atomically updates .env preferences, returning the updated view.
func SavePreferences(ctx context.Context, changes map[string]string) (ModelPreferences, error) {
	dir := DataDir()
	if err := savePreferences(ctx, dir, changes); err != nil {
		return ModelPreferences{}, err
	}
	env, err := settings(dir)
	if err != nil {
		return ModelPreferences{}, err
	}
	return preferences(env), nil
}

// ListCLIModels returns available model options for a configured CLI tool.
func ListCLIModels(ctx context.Context, tool, customPath string) []CLIModelOption {
	if customPath == "" {
		if env, err := settings(DataDir()); err == nil {
			p := preferences(env)
			switch tool {
			case "agy":
				customPath = p.AgyPath
			case "opencode":
				customPath = p.OpenCodePath
			case "codex":
				customPath = p.CodexPath
			case "claude":
				customPath = p.ClaudePath
			}
		}
	}
	return listCLIModels(ctx, tool, customPath)
}

// ActiveCLIBackend returns the configured local CLI tool name ("codex", "claude",
// "agy", "opencode") and display label if a local CLI backend is active; otherwise "".
func ActiveCLIBackend() (tool string, label string) {
	env, err := settings(DataDir())
	if err != nil {
		return "", ""
	}
	p := preferences(env)
	switch p.Backend {
	case "agy", "opencode", "codex", "claude":
		return p.Backend, modelDisplayLabel(env)
	default:
		return "", modelDisplayLabel(env)
	}
}

// LatestMacro returns the most recent saved macro report for style ("left_dca" or "right_confirm").
func LatestMacro(style string) (*Result, error) {
	if style == "" {
		if env, err := settings(DataDir()); err == nil && env["SAMUEL_SENTINEL_STYLE"] != "" {
			style = env["SAMUEL_SENTINEL_STYLE"]
		} else {
			style = Left
		}
	}
	if style != Left && style != Right {
		return nil, errors.New("策略必须为 left_dca 或 right_confirm")
	}
	prev, _ := (Store{DataDir()}).previous(style, bjtime.Now().UTC().Add(time.Minute))
	if prev == nil {
		return nil, nil
	}
	res := prev.Final
	return &res, nil
}

// RunMacro executes a live US macro sentiment & timing analysis, optionally appending CLI progress.
func RunMacro(ctx context.Context, style string, force bool, progressPath string) (Result, error) {
	dir := DataDir()
	env, err := settings(dir)
	if err != nil {
		return Result{}, err
	}
	if style == "" {
		style = env["SAMUEL_SENTINEL_STYLE"]
		if style == "" {
			style = Left
		}
	}
	client, err := market.NewResearchClient()
	if err != nil {
		return Result{}, err
	}
	defer client.CloseIdleConnections()
	f := Fetcher{Client: client, Dir: dir, FREDKey: env["FRED_API_KEY"], Now: bjtime.Now().UTC(), Force: force}
	model := configuredModel(client, env)
	var progress *cliProgress
	if cli, ok := model.(CLIModel); ok && progressPath != "" {
		file, err := os.OpenFile(progressPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			return Result{}, fmt.Errorf("无法打开 CLI 进度文件: %w", err)
		}
		defer file.Close()
		progress = &cliProgress{output: file}
		cli.progress = progress
		model = cli
	}
	r, saveErr := runToday(ctx, f, style, model)
	if r.Signal == "" {
		return Result{}, saveErr
	}
	if saveErr == nil {
		if r.Mode == "llm" {
			progress.line("AI 研判完成，报告已保存 / AI report saved")
		} else {
			progress.line("AI 未完成，已保存量化结果 / Quantitative result saved")
		}
	}
	return r, saveErr
}

// CalibrateMacro runs 5/20/60 trading-day forward return calibration on saved macro snapshots.
func CalibrateMacro(ctx context.Context, force bool) (Calibration, error) {
	dir := DataDir()
	env, err := settings(dir)
	if err != nil {
		return Calibration{}, err
	}
	client, err := market.NewResearchClient()
	if err != nil {
		return Calibration{}, err
	}
	defer client.CloseIdleConnections()
	f := Fetcher{Client: client, Dir: dir, FREDKey: env["FRED_API_KEY"], Now: bjtime.Now().UTC(), Force: force}
	return calibrate(ctx, f)
}

// LatestPortfolioAI loads portfolio-ai-latest.json if present.
func LatestPortfolioAI() (*PortfolioAIResult, error) {
	raw, err := os.ReadFile(portfolioAIReportPath(DataDir()))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var saved PortfolioAIResult
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, nil
	}
	return &saved, nil
}

// RunPortfolioAI executes a full portfolio + macro AI analysis and persists portfolio-ai-latest.json.
func RunPortfolioAI(ctx context.Context, force bool, progressPath string, stagesOnly bool) (PortfolioAIResult, error) {
	dir := DataDir()
	env, err := settings(dir)
	if err != nil {
		return PortfolioAIResult{}, err
	}
	client, err := market.NewResearchClient()
	if err != nil {
		return PortfolioAIResult{}, err
	}
	defer client.CloseIdleConnections()
	f := Fetcher{Client: client, Dir: dir, FREDKey: env["FRED_API_KEY"], Now: bjtime.Now().UTC(), Force: force}
	model := configuredModel(client, env)
	label := modelDisplayLabel(env)
	var progress *cliProgress
	if progressPath != "" {
		file, err := os.OpenFile(progressPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err != nil {
			return PortfolioAIResult{}, fmt.Errorf("无法打开 CLI 进度文件: %w", err)
		}
		defer file.Close()
		progress = &cliProgress{output: file, stagesOnly: stagesOnly}
		if cli, ok := model.(CLIModel); ok {
			cli.progress = progress
			model = cli
		}
	}
	progress.line("正在读取实时持仓账本并同步报价… / Loading live portfolio snapshot…")
	snap, today, batch, evalWarn := evaluateCurrentPortfolio(ctx)
	if snap.LoadError != "" {
		return PortfolioAIResult{}, errors.New(snap.LoadError)
	}
	if snap.IsEmpty {
		return PortfolioAIResult{}, errors.New("当前持仓账本为空，请先导入或录入持仓后再执行 AI 分析")
	}
	in := collectPortfolioAIDossier(ctx, f, snap, today, batch, evalWarn, progress)
	res := analyzePortfolioAI(ctx, in, model, label, progress)
	saveErr := atomicJSON(portfolioAIReportPath(dir), res)
	if saveErr == nil {
		if res.AnalysisMode == "llm" {
			progress.line("AI 持仓分析已完成 / Portfolio AI analysis saved")
		} else {
			progress.line("已完成量化数据收集（AI 未完成） / Quantitative dossier ready (LLM degraded)")
		}
	}
	sort.Strings(res.Guards)
	return res, saveErr
}
