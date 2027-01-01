package views

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
	"k1s/internal/ui/components"
	"k1s/internal/ui/layout"
)

var sincePresets = []struct {
	key     string
	label   string
	seconds int64
}{
	{"0", "all", 0},
	{"1", "1m", 60},
	{"2", "5m", 300},
	{"3", "15m", 900},
	{"4", "1h", 3600},
	{"5", "24h", 86400},
}

// LogViewer renders a full-screen streaming Kubernetes pod log viewer.
type LogViewer struct {
	Namespace    string
	Pod          string
	Containers   []string
	ContainerIdx int // -1 means all containers
	Follow       bool
	Previous     bool
	Timestamps   bool
	Wrap         bool
	PrettyJSON   bool
	SinceIdx     int // index into sincePresets
	MaxLines     int

	RawLines    []k8s.LogLine
	Viewport    viewport.Model
	SearchInput textinput.Model
	Searching   bool
	FilterQuery string
	Width       int
	Height      int
	colorMap    map[string]int
}

func NewLogViewer(ns, pod, container string, containers []k8s.ContainerInfo, previous bool, maxLines int) *LogViewer {
	if maxLines <= 0 {
		maxLines = 5000
	}
	vp := viewport.New()
	vp.SoftWrap = true
	vp.MouseWheelEnabled = true

	si := textinput.New()
	si.Prompt = "/ "
	si.Placeholder = "filter logs..."
	si.CharLimit = 100

	cNames := make([]string, 0, len(containers))
	cIdx := -1
	for i, c := range containers {
		cNames = append(cNames, c.Name)
		if container != "" && c.Name == container {
			cIdx = i
		}
	}

	return &LogViewer{
		Namespace:    ns,
		Pod:          pod,
		Containers:   cNames,
		ContainerIdx: cIdx,
		Follow:       !previous,
		Previous:     previous,
		Timestamps:   false,
		Wrap:         true,
		PrettyJSON:   true,
		SinceIdx:     0,
		MaxLines:     maxLines,
		Viewport:     vp,
		SearchInput:  si,
		colorMap:     make(map[string]int),
	}
}

func (l *LogViewer) CurrentContainer() string {
	if l.ContainerIdx >= 0 && l.ContainerIdx < len(l.Containers) {
		return l.Containers[l.ContainerIdx]
	}
	return ""
}

func (l *LogViewer) Options() k8s.LogOptions {
	return k8s.LogOptions{
		Namespace:    l.Namespace,
		Pod:          l.Pod,
		Container:    l.CurrentContainer(),
		Follow:       l.Follow,
		Previous:     l.Previous,
		Timestamps:   l.Timestamps,
		TailLines:    200,
		SinceSeconds: sincePresets[l.SinceIdx].seconds,
	}
}

func (l *LogViewer) SetSize(w, h int) {
	l.Width = w
	l.Height = h
	l.Viewport.SetWidth(max(10, w-2))
	l.Viewport.SetHeight(max(3, h-4)) // border(2) + toggle bar(1) + divider(1)
}

func (l *LogViewer) Clear(th *theme.Theme) {
	l.RawLines = nil
	l.Rebuild(th)
}

func (l *LogViewer) AppendLines(lines []k8s.LogLine, th *theme.Theme) {
	l.RawLines = append(l.RawLines, lines...)
	if len(l.RawLines) > l.MaxLines {
		l.RawLines = l.RawLines[len(l.RawLines)-l.MaxLines:]
	}
	l.Rebuild(th)
	if l.Follow {
		l.Viewport.GotoBottom()
	}
}

func (l *LogViewer) Rebuild(th *theme.Theme) {
	l.Viewport.SoftWrap = l.Wrap
	q := strings.ToLower(strings.TrimSpace(l.FilterQuery))
	multiContainer := l.ContainerIdx == -1 && len(l.Containers) > 1

	rendered := make([]string, 0, len(l.RawLines))
	for _, line := range l.RawLines {
		if q != "" && !strings.Contains(strings.ToLower(line.Text), q) && !strings.Contains(strings.ToLower(line.Container), q) {
			continue
		}
		var parts []string
		if l.Timestamps {
			ts := line.Timestamp
			if ts.IsZero() {
				ts = time.Now()
			}
			parts = append(parts, th.DimText.Render(ts.Format("15:04:05.000")))
		}
		if multiContainer && line.Container != "" {
			idx, ok := l.colorMap[line.Container]
			if !ok {
				idx = len(l.colorMap)
				l.colorMap[line.Container] = idx
			}
			cStyle := lipgloss.NewStyle().Bold(true).Foreground(th.ContainerColor(idx))
			parts = append(parts, cStyle.Render(fmt.Sprintf("%-11s", truncateStr(line.Container, 11)))+th.TopBarSep.Render("│"))
		}
		parts = append(parts, components.FormatLogLine(line.Text, l.PrettyJSON, th))
		rendered = append(rendered, strings.Join(parts, " "))
	}

	if len(rendered) == 0 {
		if q != "" {
			l.Viewport.SetContent(th.MutedText.Render(fmt.Sprintf("  No log lines matching %q", l.FilterQuery)))
		} else {
			l.Viewport.SetContent(th.MutedText.Render("  ◌ Waiting for log output..."))
		}
		return
	}
	l.Viewport.SetContent(strings.Join(rendered, "\n"))
}

// SaveToFile dumps raw logs to a timestamped file in /tmp and returns its path.
func (l *LogViewer) SaveToFile() (string, error) {
	name := fmt.Sprintf("k1s-%s-%s-%s.log", l.Namespace, l.Pod, time.Now().Format("150405"))
	path := filepath.Join(os.TempDir(), name)
	var sb strings.Builder
	for _, ln := range l.RawLines {
		if !ln.Timestamp.IsZero() {
			sb.WriteString(ln.Timestamp.Format(time.RFC3339) + " ")
		}
		if ln.Container != "" {
			sb.WriteString("[" + ln.Container + "] ")
		}
		sb.WriteString(ln.Text + "\n")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// LogAction describes side-effects requested by the log viewer.
type LogAction struct {
	RestartStream bool
	SaveLogs      bool
	CopyAll       bool
}

func (l *LogViewer) Update(msg tea.Msg, th *theme.Theme) (LogAction, tea.Cmd) {
	var act LogAction
	if l.Searching {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			switch kp.String() {
			case "esc":
				l.Searching = false
				l.SearchInput.Blur()
				l.FilterQuery = ""
				l.Rebuild(th)
				return act, nil
			case "enter":
				l.Searching = false
				l.SearchInput.Blur()
				l.FilterQuery = l.SearchInput.Value()
				l.Rebuild(th)
				return act, nil
			}
		}
		var cmd tea.Cmd
		l.SearchInput, cmd = l.SearchInput.Update(msg)
		l.FilterQuery = l.SearchInput.Value()
		l.Rebuild(th)
		return act, cmd
	}

	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "/":
			l.Searching = true
			l.SearchInput.SetValue(l.FilterQuery)
			l.SearchInput.CursorEnd()
			return act, l.SearchInput.Focus()
		case "f":
			l.Follow = !l.Follow
			if l.Follow {
				l.Viewport.GotoBottom()
			}
			act.RestartStream = true
			return act, nil
		case "t":
			l.Timestamps = !l.Timestamps
			l.Rebuild(th)
			return act, nil
		case "w":
			l.Wrap = !l.Wrap
			l.Rebuild(th)
			return act, nil
		case "j":
			l.PrettyJSON = !l.PrettyJSON
			l.Rebuild(th)
			return act, nil
		case "p":
			l.Previous = !l.Previous
			if l.Previous {
				l.Follow = false
			}
			act.RestartStream = true
			return act, nil
		case "c":
			if len(l.Containers) > 1 {
				l.ContainerIdx++
				if l.ContainerIdx >= len(l.Containers) {
					l.ContainerIdx = -1
				}
				act.RestartStream = true
				return act, nil
			}
		case "0", "1", "2", "3", "4", "5":
			idx := int(kp.String()[0] - '0')
			if idx >= 0 && idx < len(sincePresets) {
				l.SinceIdx = idx
				act.RestartStream = true
				return act, nil
			}
		case "ctrl+s":
			act.SaveLogs = true
			return act, nil
		case "y":
			act.CopyAll = true
			return act, nil
		case "g":
			l.Follow = false
			l.Viewport.GotoTop()
			return act, nil
		case "G":
			l.Viewport.GotoBottom()
			return act, nil
		case "up", "k", "pgup", "ctrl+u":
			l.Follow = false
		}
	}

	var cmd tea.Cmd
	l.Viewport, cmd = l.Viewport.Update(msg)
	return act, cmd
}

func (l *LogViewer) RawText() string {
	var sb strings.Builder
	for _, ln := range l.RawLines {
		sb.WriteString(ln.Text + "\n")
	}
	return sb.String()
}

func (l *LogViewer) FooterHints() []layout.KeyHint {
	return []layout.KeyHint{
		{Key: "esc", Desc: "back"},
		{Key: "f", Desc: "follow"},
		{Key: "t", Desc: "time"},
		{Key: "w", Desc: "wrap"},
		{Key: "j", Desc: "json"},
		{Key: "p", Desc: "prev"},
		{Key: "c", Desc: "container"},
		{Key: "/", Desc: "filter"},
		{Key: "0-5", Desc: "since"},
		{Key: "ctrl+s", Desc: "save"},
	}
}

func (l *LogViewer) View(th *theme.Theme) string {
	pill := func(key, label string, on bool) string {
		if on {
			return th.TabActive.Render(key + ":" + label)
		}
		return th.TabInactive.Render(key + ":" + label)
	}

	ctrLabel := "all"
	if l.CurrentContainer() != "" {
		ctrLabel = l.CurrentContainer()
	}
	toggles := strings.Join([]string{
		pill("f", "follow", l.Follow),
		pill("t", "time", l.Timestamps),
		pill("w", "wrap", l.Wrap),
		pill("j", "json", l.PrettyJSON),
		pill("p", "prev", l.Previous),
		th.NamespaceBadge.Render("since:" + sincePresets[l.SinceIdx].label),
		th.ContextBadge.Render("ctr:" + ctrLabel),
	}, " ")

	div := lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", max(4, l.Width-2)))
	body := " " + toggles + "\n" + div + "\n" + l.Viewport.View()

	topLeft := th.PanelTitle.Render("Logs: ") + th.BoldText.Render(l.Pod) + " " + th.DimText.Render("("+l.Namespace+")")
	topRight := th.MutedText.Render(fmt.Sprintf("%d lines", len(l.RawLines)))
	if l.FilterQuery != "" {
		topRight = th.FilterMatch.Render("/"+l.FilterQuery) + " · " + topRight
	}

	bottomLeft := ""
	if l.Searching {
		bottomLeft = l.SearchInput.View()
	} else if l.Follow {
		bottomLeft = th.SuccessText.Render("● streaming live")
	} else {
		bottomLeft = th.WarningText.Render("⏸ paused (press f to follow)")
	}
	bottomRight := th.MutedText.Render(fmt.Sprintf("%3.0f%%", l.Viewport.ScrollPercent()*100))

	return layout.RenderPanel(topLeft, topRight, bottomLeft, bottomRight, body, l.Width, l.Height, true, th)
}

func truncateStr(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(r[:maxLen-1]) + "…"
}
