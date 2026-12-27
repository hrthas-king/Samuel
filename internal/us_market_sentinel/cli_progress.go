//go:build darwin || windows

package sentinel

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const cliProgressLimit = 128 << 10

type cliProgress struct {
	output     io.Writer
	written    int
	stagesOnly bool
}

func (p *cliProgress) line(text string) {
	if p == nil || p.written >= cliProgressLimit-1 {
		return
	}
	// Only plain text goes to the terminal, including when a model emits escape sequences.
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, text))
	limit := min(8<<10, cliProgressLimit-1-p.written)
	if len(text) > limit {
		for limit > 0 && !utf8.RuneStart(text[limit]) {
			limit--
		}
		text = text[:limit]
	}
	if text != "" {
		n, _ := fmt.Fprintln(p.output, text)
		p.written += n
	}
}

func (p *cliProgress) reasoning(text string) {
	if p != nil && !p.stagesOnly && strings.TrimSpace(text) != "" {
		p.line("思考摘要 / Reasoning · " + text)
	}
}

func cliJSONScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	return scanner
}

// Codex's report still comes from --output-last-message.
func readCodexProgress(r io.Reader, progress *cliProgress) ([]byte, error) {
	scanner := cliJSONScanner(r)
	for scanner.Scan() {
		var event struct {
			Type string `json:"type"`
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		switch event.Type {
		case "turn.started":
			progress.line("Codex 已开始研判 / Codex turn started")
		case "item.completed":
			if event.Item.Type == "reasoning" {
				progress.reasoning(event.Item.Text)
			}
		}
	}
	return nil, nil
}

func parseClaudeStreamJSON(r io.Reader, progress *cliProgress) ([]byte, error) {
	scanner := cliJSONScanner(r)
	var report []byte
	for scanner.Scan() {
		var event struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			IsError bool   `json:"is_error"`
			Result  string `json:"result"`
			Message struct {
				Content []struct {
					Type     string `json:"type"`
					Thinking string `json:"thinking"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		switch event.Type {
		case "system":
			if event.Subtype == "init" {
				progress.line("Claude 已开始研判 / Claude session started")
			}
		case "assistant":
			for _, block := range event.Message.Content {
				if block.Type == "thinking" {
					progress.reasoning(block.Thinking)
				}
			}
		case "result":
			if event.IsError || event.Subtype != "success" || len(event.Result) > cliOutputLimit {
				return nil, errModelEnvelope
			}
			report = stripCodeFence([]byte(event.Result))
		}
	}
	if scanner.Err() != nil || len(report) == 0 {
		return nil, errModelEnvelope
	}
	return report, nil
}
