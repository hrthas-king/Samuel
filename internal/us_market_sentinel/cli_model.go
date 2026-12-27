//go:build darwin || windows

package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type CLIModel struct {
	Tool, Path, Model string
	progress          *cliProgress
}

type CLIModelOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (c CLIModel) executable() (string, error) {
	if c.Tool != "codex" && c.Tool != "claude" && c.Tool != "agy" && c.Tool != "opencode" {
		return "", errors.New("未知的本地模型工具")
	}
	if c.Path != "" {
		if filepath.IsAbs(c.Path) {
			if path, err := exec.LookPath(c.Path); err == nil {
				return path, nil
			}
		}
		return "", fmt.Errorf("%s 路径无效，请在设置中选择可执行文件", c.Tool)
	}
	if path, err := exec.LookPath(c.Tool); err == nil && filepath.IsAbs(path) {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	candidates := cliCandidates(c.Tool, home)
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("找不到 %s，请安装并登录，或在设置中填写可执行文件路径", c.Tool)
}

const (
	cliOutputLimit    = 512 << 10
	cliModelListLimit = 4 << 20
	cliStderrLimit    = 4 << 10
)

// Drain all output to avoid blocking the child, keeping only up to the size limit.
type cliOutput struct {
	body     bytes.Buffer
	limit    int
	tooLarge bool
}

func (b *cliOutput) Write(p []byte) (int, error) {
	n := min(len(p), b.limit-b.body.Len())
	b.body.Write(p[:n])
	b.tooLarge = b.tooLarge || n < len(p)
	return len(p), nil
}

func (c CLIModel) Complete(ctx context.Context, in Input, feedback string) ([]byte, error) {
	if feedback == "" {
		c.progress.line("正在启动 CLI 研判… / Starting CLI analysis…")
	} else {
		c.progress.line("正在重新生成报告… / Regenerating the report…")
	}
	messages, err := analysisMessages(in, feedback)
	if err != nil {
		return nil, err
	}
	return c.completeMessages(ctx, messages)
}

func (c CLIModel) completeMessages(ctx context.Context, messages []message) ([]byte, error) {
	path, err := c.executable()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(messages)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "samuel-sentinel-cli-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "report.json")
	var args []string
	var parseStream func(io.Reader, *cliProgress) ([]byte, error)
	stdout := cliOutput{limit: cliOutputLimit}
	stdinData := payload
	switch c.Tool {
	case "codex":
		// This structured report uses locally computed indicators, so give it a low reasoning budget.
		args = []string{"exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only", "-c", `approval_policy="never"`,
			"-c", `model_reasoning_effort="low"`,
			"-c", "features.shell_tool=false", "-c", "features.unified_exec=false", "-c", "features.plugins=false",
			"-c", "mcp_servers={}", "-c", `web_search="disabled"`, "--color", "never", "--output-last-message", file}
		if c.Model != "" {
			args = append(args, "-c", fmt.Sprintf("model=%q", c.Model))
		}
		if c.progress != nil {
			args = append(args, "--json", "-c", `model_reasoning_summary="auto"`)
			parseStream = readCodexProgress
		}
		args = append(args, "-")
	case "claude":
		args = []string{"-p", "--tools", "", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`, "--no-session-persistence"}
		if c.progress != nil {
			args = append(args, "--output-format", "stream-json", "--verbose")
			parseStream = parseClaudeStreamJSON
		} else {
			args = append(args, "--output-format", "text")
		}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
	case "agy":
		args = []string{"--input-format", "stream-json", "--output-format", "stream-json", "--disable-slash-commands", "--sandbox"}
		parseStream = parseAgyStreamJSON
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		} else {
			args = append(args, "--effort", "low")
		}
		var envelope struct {
			Event   string `json:"event"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		envelope.Event = "user"
		envelope.Message.Content = formatAgyPrompt(messages)
		line, err := json.Marshal(envelope)
		if err != nil {
			return nil, err
		}
		stdinData = append(line, '\n')
	case "opencode":
		args = []string{"run", "--archived", "--format", "json"}
		parseStream = parseOpenCodeJSON
		if c.progress != nil {
			args = append(args, "--thinking")
		}
		if c.Model != "" {
			args = append(args, "--model", c.Model)
		}
		stdinData = append(bytes.Clone(payload), '\n')
	}
	processCtx, stopProcess := context.WithCancel(ctx)
	defer stopProcess()
	cmd := exec.CommandContext(processCtx, path, args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(stdinData)
	var streamPipe io.ReadCloser
	switch {
	case parseStream != nil:
		streamPipe, err = cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
	case c.Tool == "claude":
		cmd.Stdout = &stdout
	default:
		cmd.Stdout = io.Discard
	}
	stderrBuf := cliOutput{limit: cliStderrLimit}
	cmd.Stderr = &stderrBuf
	cmd.Env = cliEnv(path)
	configureCLIProcess(cmd)
	cmd.WaitDelay = 2 * time.Second
	if streamPipe != nil {
		if err = cmd.Start(); err != nil {
			return nil, fmt.Errorf("%s 调用失败，请在终端检查 CLI 版本、登录状态与账户额度", c.Tool)
		}
		stopRead := context.AfterFunc(processCtx, func() { _ = streamPipe.Close() })
		defer stopRead()
		body, parseErr := parseStream(streamPipe, c.progress)
		completedAgy := c.Tool == "agy" && parseErr == nil
		if completedAgy {
			// The result event ends the turn. Allow a short grace period for
			// the CLI to exit after stdin closes, even if a worker lingers.
			shutdown := time.AfterFunc(time.Second, stopProcess)
			defer shutdown.Stop()
		}
		_, _ = io.Copy(io.Discard, streamPipe)
		err = cmd.Wait()
		if completedAgy && ctx.Err() == nil {
			return body, nil
		}
		if err == nil && c.Tool != "codex" {
			return body, parseErr
		}
		if parseErr != nil && !errors.Is(parseErr, errModelEnvelope) {
			return nil, parseErr
		}
	} else {
		err = cmd.Run()
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s 研判超时或已取消：%w", c.Tool, ctx.Err())
		}
		if detail := summarizeCLIErr(stderrBuf.body.String()); detail != "" {
			return nil, fmt.Errorf("%s 调用失败：%s", c.Tool, detail)
		}
		return nil, fmt.Errorf("%s 调用失败，请在终端检查 CLI 版本、登录状态与账户额度", c.Tool)
	}
	if c.Tool == "claude" {
		if stdout.tooLarge || stdout.body.Len() == 0 {
			return nil, errModelEnvelope
		}
		return stripCodeFence(stdout.body.Bytes()), nil
	}
	output, err := os.Open(file)
	if err != nil {
		return nil, errModelEnvelope
	}
	defer output.Close()
	raw, err := io.ReadAll(io.LimitReader(output, cliOutputLimit+1))
	if err != nil || len(raw) == 0 || len(raw) > cliOutputLimit {
		return nil, errModelEnvelope
	}
	return stripCodeFence(raw), nil
}

func cliEnv(path string) []string {
	var env []string
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		switch k {
		case "PATH", "FRED_API_KEY", "SAMUEL_LLM_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "CODEX_API_KEY":
			continue
		}
		env = append(env, item)
	}
	// GUI apps often lack Homebrew/npm in PATH. Node-based CLI launchers need the
	// interpreter in the same tools directory as the selected executable.
	paths := cliBasePaths(path)
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(entry) {
			paths = append(paths, entry)
		}
	}
	return append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)))
}

func formatAgyPrompt(messages []message) string {
	var b strings.Builder
	b.WriteString("【严格执行约束】你正在非交互式单轮 JSON 报告模式中运行。禁止调用任何工具（严禁使用命令、搜索、浏览器、读/写文件或子代理）。请仅基于下方提供的实时数据，直接输出唯一一个合法的 JSON 对象，不要附加任何解释或 Markdown 代码块。\n\n")
	for _, m := range messages {
		role := strings.TrimSpace(m.Role)
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		switch role {
		case "system":
			b.WriteString("=== System Instructions ===\n")
		case "user":
			b.WriteString("=== User Data & Request ===\n")
		default:
			b.WriteString("=== " + role + " ===\n")
		}
		b.WriteString(content)
		b.WriteString("\n\n")
	}
	return b.String()
}

func summarizeCLIErr(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		// Never expose lines that might echo secrets or prompt blobs.
		lower := strings.ToLower(line)
		if strings.Contains(lower, "api_key") || strings.Contains(lower, "authorization") || strings.Contains(lower, "bearer ") {
			continue
		}
		return cleanText(line, 200)
	}
	return ""
}

func parseAgyStreamJSON(r io.Reader, progress *cliProgress) ([]byte, error) {
	scanner := cliJSONScanner(r)
	startedThinking := false
	startedResponse := false
	var streamedResponse bytes.Buffer
	for scanner.Scan() {
		var ev struct {
			Event string `json:"event"`
			Init  *struct {
				Model string `json:"model"`
			} `json:"init"`
			Step *struct {
				Type            string  `json:"step_type"`
				State           string  `json:"state"`
				TextDelta       string  `json:"text_delta"`
				ThoughtDelta    string  `json:"thought_delta"`
				DurationSeconds float64 `json:"duration_seconds"`
			} `json:"step_update"`
			Result *struct {
				Status          string          `json:"status"`
				Response        string          `json:"response"`
				Error           string          `json:"error"`
				StructuredOut   json.RawMessage `json:"structured_output"`
				DurationSeconds float64         `json:"duration_seconds"`
				Usage           *struct {
					InputTokens    int `json:"input_tokens"`
					OutputTokens   int `json:"output_tokens"`
					ThinkingTokens int `json:"thinking_tokens"`
					TotalTokens    int `json:"total_tokens"`
				} `json:"usage"`
			} `json:"result"`
		}
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		if ev.Event == "init" {
			if ev.Init != nil && ev.Init.Model != "" {
				progress.line(fmt.Sprintf("Antigravity 会话已就绪（模型: %s） / Antigravity session ready", ev.Init.Model))
			} else {
				progress.line("Antigravity 会话已就绪 / Antigravity session ready")
			}
		}
		if ev.Event == "step_update" && ev.Step != nil {
			if ev.Step.ThoughtDelta != "" {
				if !startedThinking {
					progress.line("模型深度思考中… / Model reasoning in progress…")
					startedThinking = true
				}
				progress.reasoning(ev.Step.ThoughtDelta)
			}
			if ev.Step.Type == "agent_response" {
				if !startedResponse {
					progress.line("模型开始返回输出 / Model response started")
					startedResponse = true
				}
				if ev.Step.TextDelta != "" && streamedResponse.Len()+len(ev.Step.TextDelta) <= cliOutputLimit {
					streamedResponse.WriteString(ev.Step.TextDelta)
				}
			}
		}
		if ev.Event == "result" && ev.Result != nil {
			if ev.Result.Usage != nil && ev.Result.Usage.TotalTokens > 0 {
				progress.line(fmt.Sprintf("模型完成响应 · 耗时 %.1fs · tokens: in=%d out=%d think=%d",
					ev.Result.DurationSeconds,
					ev.Result.Usage.InputTokens,
					ev.Result.Usage.OutputTokens,
					ev.Result.Usage.ThinkingTokens))
			}
			if ev.Result.Status != "SUCCESS" {
				if msg := strings.TrimSpace(ev.Result.Error); msg != "" {
					return nil, fmt.Errorf("agy 返回错误 (%s): %s", ev.Result.Status, cleanText(msg, 240))
				}
				return nil, fmt.Errorf("agy 未完成响应 (status=%s)", ev.Result.Status)
			}
			rawResp := ev.Result.Response
			if strings.TrimSpace(rawResp) == "" && len(ev.Result.StructuredOut) > 0 {
				rawResp = string(ev.Result.StructuredOut)
			}
			if strings.TrimSpace(rawResp) == "" && streamedResponse.Len() > 0 {
				rawResp = streamedResponse.String()
			}
			if len(rawResp) == 0 || len(rawResp) > cliOutputLimit {
				return nil, errModelEnvelope
			}
			body := extractJSONObject(stripCodeFence([]byte(rawResp)))
			if len(body) == 0 {
				return nil, errModelEnvelope
			}
			return body, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取 agy 输出流失败: %w", err)
	}
	return nil, errModelEnvelope
}

func parseOpenCodeJSON(r io.Reader, progress *cliProgress) ([]byte, error) {
	scanner := cliJSONScanner(r)
	var out bytes.Buffer
	for scanner.Scan() {
		var ev struct {
			Type string `json:"type"`
			Part *struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"part"`
		}
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "step_start":
			progress.line("OpenCode 开始一个模型步骤 / OpenCode step started")
		case "reasoning":
			if ev.Part != nil && ev.Part.Type == "reasoning" {
				progress.reasoning(ev.Part.Text)
			}
		case "text":
			if ev.Part == nil || ev.Part.Type != "text" {
				continue
			}
			if out.Len()+len(ev.Part.Text) > cliOutputLimit {
				return nil, errModelEnvelope
			}
			out.WriteString(ev.Part.Text)
		case "step_finish":
			progress.line("OpenCode 模型步骤完成 / OpenCode step finished")
		case "error":
			progress.line("OpenCode 返回错误 / OpenCode reported an error")
		}
	}
	if scanner.Err() != nil || out.Len() == 0 {
		return nil, errModelEnvelope
	}
	return stripCodeFence(out.Bytes()), nil
}

func listCLIModels(ctx context.Context, tool, customPath string) []CLIModelOption {
	args := []string{"models"}
	timeout := 8 * time.Second
	switch tool {
	case "agy":
		timeout = 25 * time.Second
	case "codex":
		args = []string{"debug", "models"}
		timeout = 15 * time.Second
	case "opencode":
	default:
		return []CLIModelOption{}
	}
	path, err := (CLIModel{Tool: tool, Path: customPath}).executable()
	if err != nil {
		return []CLIModelOption{}
	}
	queryCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(queryCtx, path, args...)
	cmd.Env = cliEnv(path)
	cmd.Stderr = io.Discard
	out := cliOutput{limit: cliModelListLimit}
	cmd.Stdout = &out
	configureCLIProcess(cmd)
	cmd.WaitDelay = 2 * time.Second
	if cmd.Run() != nil || out.tooLarge {
		return []CLIModelOption{}
	}
	if tool == "codex" {
		return parseCodexModelList(out.body.Bytes())
	}
	return parseCLIModelList(out.body.Bytes())
}

func parseCodexModelList(raw []byte) []CLIModelOption {
	options := []CLIModelOption{}
	var catalog struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Visibility  string `json:"visibility"`
		} `json:"models"`
	}
	if json.Unmarshal(raw, &catalog) != nil {
		return options
	}
	seen := map[string]bool{}
	for _, model := range catalog.Models {
		id := strings.TrimSpace(model.Slug)
		if model.Visibility != "list" || id == "" || strings.ContainsAny(id, " \t\r\n") || seen[id] {
			continue
		}
		seen[id] = true
		label := strings.TrimSpace(model.DisplayName)
		if label == "" {
			label = id
		}
		options = append(options, CLIModelOption{ID: id, Label: label})
	}
	return options
}

func parseCLIModelList(raw []byte) []CLIModelOption {
	options := []CLIModelOption{}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		id, label, hasTab := strings.Cut(line, "\t")
		id = strings.TrimSpace(id)
		label = strings.TrimSpace(label)
		if !hasTab {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			id = fields[0]
			label = strings.TrimSpace(strings.TrimPrefix(line, id))
		}
		if id == "" || strings.ContainsAny(id, " \t\r\n") || strings.HasPrefix(id, "-") || seen[id] {
			continue
		}
		seen[id] = true
		if label == "" {
			label = id
		}
		options = append(options, CLIModelOption{ID: id, Label: label})
	}
	return options
}

func stripCodeFence(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(trimmed, []byte("```")) || !bytes.HasSuffix(trimmed, []byte("```")) {
		return trimmed
	}
	newline := bytes.IndexByte(trimmed, '\n')
	if newline < 0 {
		return trimmed
	}
	inner := trimmed[newline+1 : len(trimmed)-3]
	if bytes.Contains(inner, []byte("```")) {
		return trimmed
	}
	return bytes.TrimSpace(inner)
}
