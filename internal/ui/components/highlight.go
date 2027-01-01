package components

import (
	"bytes"
	"encoding/json"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"k1s/internal/theme"
)

// HighlightYAML renders syntax-highlighted YAML matching the active theme via chroma/v2.
func HighlightYAML(src string, th *theme.Theme) string {
	lexer := lexers.Get("yaml")
	if lexer == nil {
		return src
	}
	style := styles.Get(th.Palette.ChromaStyle)
	if style == nil || style == styles.Fallback {
		if th.Palette.IsDark {
			style = styles.Get("monokai")
		} else {
			style = styles.Get("github")
		}
	}
	formatter := formatters.Get("terminal16m")
	if formatter == nil {
		return src
	}
	iter, err := lexer.Tokenise(nil, src)
	if err != nil {
		return src
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, iter); err != nil {
		return src
	}
	return strings.TrimRight(buf.String(), "\n")
}

// HighlightDescribe colorizes `kubectl describe`-style output cleanly.
func HighlightDescribe(src string, th *theme.Theme) string {
	lines := strings.Split(src, "\n")
	out := make([]string, len(lines))
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			out[i] = ""
		case strings.HasPrefix(trimmed, "Warning"):
			out[i] = th.WarningText.Render(line)
		case strings.Contains(trimmed, "OOMKilled") || strings.Contains(trimmed, "CrashLoop") || strings.Contains(trimmed, "Failed") || strings.Contains(trimmed, "Error"):
			out[i] = th.ErrorText.Render(line)
		case strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(line, " "):
			out[i] = th.SectionHead.Render(line)
		case strings.Contains(line, ":"):
			k, v, ok := strings.Cut(line, ":")
			if ok && !strings.HasPrefix(trimmed, "-") && !strings.Contains(k, "://") {
				out[i] = th.KVKey.Render(k+":") + th.KVVal.Render(v)
			} else {
				out[i] = th.KVVal.Render(line)
			}
		default:
			out[i] = th.KVVal.Render(line)
		}
	}
	return strings.Join(out, "\n")
}

// FormatLogLine applies semantic level colors and optional JSON pretty formatting.
func FormatLogLine(raw string, prettyJSON bool, th *theme.Theme) string {
	trimmed := strings.TrimSpace(raw)
	if prettyJSON && strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			var parts []string
			if lvl, ok := m["level"].(string); ok {
				parts = append(parts, styleLogLevel(lvl, th))
				delete(m, "level")
			}
			if msg, ok := m["msg"].(string); ok {
				parts = append(parts, th.BoldText.Render(msg))
				delete(m, "msg")
			}
			delete(m, "ts")
			for k, v := range m {
				b, _ := json.Marshal(v)
				parts = append(parts, th.KVKey.Render(k+"=")+th.InfoText.Render(string(b)))
			}
			return strings.Join(parts, " ")
		}
	}

	upper := strings.ToUpper(raw)
	switch {
	case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC") || strings.Contains(upper, "OUT OF MEMORY"):
		return th.ErrorText.Render(raw)
	case strings.Contains(upper, "WARN"):
		return th.WarningText.Render(raw)
	case strings.Contains(upper, "DEBUG") || strings.Contains(upper, "TRACE"):
		return th.DimText.Render(raw)
	default:
		return lipgloss.NewStyle().Foreground(th.Palette.Text).Render(raw)
	}
}

func styleLogLevel(lvl string, th *theme.Theme) string {
	u := strings.ToUpper(lvl)
	switch u {
	case "ERROR", "ERR", "FATAL", "PANIC":
		return lipgloss.NewStyle().Bold(true).Foreground(th.Palette.AccentFg).Background(th.Palette.Error).Padding(0, 1).Render(u)
	case "WARN", "WARNING":
		return lipgloss.NewStyle().Bold(true).Foreground(th.Palette.AccentFg).Background(th.Palette.Warning).Padding(0, 1).Render("WARN")
	case "DEBUG", "TRACE":
		return lipgloss.NewStyle().Foreground(th.Palette.TextDim).Background(th.Palette.Surface).Padding(0, 1).Render(u)
	default:
		return lipgloss.NewStyle().Bold(true).Foreground(th.Palette.Info).Background(th.Palette.Surface).Padding(0, 1).Render("INFO")
	}
}
