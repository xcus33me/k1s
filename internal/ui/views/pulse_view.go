package views

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
	"k1s/internal/ui/layout"
)

// PulseView renders a modern cluster health & telemetry dashboard (:pulse).
type PulseView struct {
	Snapshot k8s.PulseSnapshot
	Cursor   int
	Width    int
	Height   int
	Loaded   bool
}

func NewPulseView() *PulseView {
	return &PulseView{}
}

func (p *PulseView) SetSnapshot(snap k8s.PulseSnapshot) {
	p.Snapshot = snap
	p.Loaded = true
	if p.Cursor >= len(snap.Workloads) {
		p.Cursor = max(0, len(snap.Workloads)-1)
	}
}

func (p *PulseView) SetSize(w, h int) {
	p.Width = w
	p.Height = h
}

// Update handles selecting a workload card. Returns the selected GVR when Enter is pressed.
func (p *PulseView) Update(msg tea.Msg) *k8s.GVR {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok || len(p.Snapshot.Workloads) == 0 {
		return nil
	}
	switch kp.String() {
	case "right", "l", "tab":
		p.Cursor = (p.Cursor + 1) % len(p.Snapshot.Workloads)
	case "left", "h", "shift+tab":
		p.Cursor = (p.Cursor - 1 + len(p.Snapshot.Workloads)) % len(p.Snapshot.Workloads)
	case "enter":
		gvr := p.Snapshot.Workloads[p.Cursor].GVR
		return &gvr
	}
	return nil
}

func (p *PulseView) FooterHints() []layout.KeyHint {
	return []layout.KeyHint{
		{Key: "esc", Desc: "back"},
		{Key: "←/→", Desc: "select card"},
		{Key: "enter", Desc: "open view"},
		{Key: "R", Desc: "refresh"},
		{Key: ":", Desc: "cmd"},
	}
}

func (p *PulseView) View(th *theme.Theme) string {
	if !p.Loaded {
		body := "\n  " + th.MutedText.Render("◌ Gathering cluster telemetry...")
		return layout.RenderPanel(th.PanelTitle.Render("♥ Cluster Pulse"), "", "", "", body, p.Width, p.Height, true, th)
	}

	innerW := max(40, p.Width-4)
	info := p.Snapshot.Cluster
	barW := min(26, max(10, innerW/4))

	// 1. Cluster Telemetry Header Strip
	cpuDetail := info.CPUUsage
	if cpuDetail == "" {
		cpuDetail = "metrics server n/a"
	}
	memDetail := info.MEMUsage
	if memDetail == "" {
		memDetail = "metrics server n/a"
	}

	telemetry := fmt.Sprintf("  %s  %s     %s  %s\n  %s %s   │   %s %s  %s  %s",
		th.RenderGauge("CPU", info.CPUPercent, barW),
		th.DimText.Render("("+cpuDetail+")"),
		th.RenderGauge("MEM", info.MEMPercent, barW),
		th.DimText.Render("("+memDetail+")"),
		th.KVKey.Render("Nodes:"),
		th.SuccessText.Bold(true).Render(fmt.Sprintf("%d/%d ready", info.NodesReady, info.NodesTotal)),
		th.KVKey.Render("Pods:"),
		th.SuccessText.Render(fmt.Sprintf("● %d running", info.PodsRunning)),
		th.WarningText.Render(fmt.Sprintf("◐ %d pending", info.PodsPending)),
		th.ErrorText.Render(fmt.Sprintf("✖ %d failed", info.PodsFailed)),
	)

	// 2. Interactive Workload Health Cards
	nCards := len(p.Snapshot.Workloads)
	cardW := max(15, (innerW-(max(1, nCards)-1))/max(1, nCards))
	if cardW > 22 {
		cardW = 22
	}
	var cards []string
	for i, w := range p.Snapshot.Workloads {
		isSel := i == p.Cursor
		border := th.Palette.Border
		if isSel {
			border = th.Palette.BorderActive
		}
		cardSt := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(border).
			Width(cardW).
			Padding(0, 1).
			MarginRight(1)

		title := th.BoldText.Render(w.Name)
		if isSel {
			title = th.AccentText.Bold(true).Render("▸ " + w.Name)
		}
		counts := fmt.Sprintf("%s %s %s",
			th.SuccessText.Render(fmt.Sprintf("●%d", w.Healthy)),
			th.WarningText.Render(fmt.Sprintf("▲%d", w.Warning)),
			th.ErrorText.Render(fmt.Sprintf("✖%d", w.Failed)),
		)
		tot := th.DimText.Render(fmt.Sprintf("total %d", w.Total))
		cards = append(cards, cardSt.Render(title+"\n"+counts+"\n"+tot))
	}
	cardRow := lipgloss.NewStyle().PaddingLeft(1).Render(lipgloss.JoinHorizontal(lipgloss.Top, cards...))

	// 3. Bottom Two-Column Split: Top Consumers | Warning Events
	leftW := max(24, (innerW-4)/2)
	rightW := max(24, innerW-leftW-4)

	var consSB strings.Builder
	consSB.WriteString(th.SectionHead.Render("Top CPU Consumers") + "\n")
	if len(p.Snapshot.TopCPU) == 0 {
		consSB.WriteString(th.DimText.Render("  metrics unavailable\n"))
	} else {
		for _, it := range p.Snapshot.TopCPU {
			consSB.WriteString(fmt.Sprintf("  %-22s %s %s\n",
				truncateStr(it.Name, 22),
				th.RenderGauge("", it.Percent, 8),
				th.BoldText.Render(it.Value),
			))
		}
	}
	consSB.WriteString("\n" + th.SectionHead.Render("Top Memory Consumers") + "\n")
	if len(p.Snapshot.TopMEM) == 0 {
		consSB.WriteString(th.DimText.Render("  metrics unavailable\n"))
	} else {
		for _, it := range p.Snapshot.TopMEM {
			consSB.WriteString(fmt.Sprintf("  %-22s %s %s\n",
				truncateStr(it.Name, 22),
				th.RenderGauge("", it.Percent, 8),
				th.BoldText.Render(it.Value),
			))
		}
	}

	var evSB strings.Builder
	evSB.WriteString(th.SectionHead.Render("Recent Warning Events") + "\n")
	if len(p.Snapshot.RecentWarnings) == 0 {
		evSB.WriteString(th.SuccessText.Render("  ✓ No warning events — cluster looks healthy!\n"))
	} else {
		for _, ev := range p.Snapshot.RecentWarnings {
			evSB.WriteString(fmt.Sprintf("  %s %s %s %s\n",
				th.WarningText.Render("▲"),
				th.DimText.Render(ev.Age),
				th.BoldText.Render(ev.Reason),
				th.InfoText.Render(truncateStr(ev.Object, max(12, rightW-24))),
			))
			evSB.WriteString("    " + th.MutedText.Render(truncateStr(ev.Message, max(16, rightW-8))) + "\n")
		}
	}

	leftBox := lipgloss.NewStyle().Width(leftW).Render(consSB.String())
	rightBox := lipgloss.NewStyle().Width(rightW).Render(evSB.String())
	div := lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", max(4, p.Width-2)))

	body := telemetry + "\n" + div + "\n" + cardRow + "\n\n" +
		lipgloss.JoinHorizontal(lipgloss.Top, " ", leftBox, "  ", rightBox)

	topL := th.PanelTitle.Render("♥ Cluster Pulse") + " " + th.DimText.Render("("+info.Context+")")
	topR := th.DimText.Render("updated " + p.Snapshot.UpdatedAt.Format("15:04:05"))
	botL := th.DimText.Render("←/→ select workload · Enter inspect · R refresh")
	return layout.RenderPanel(topL, topR, botL, "", body, p.Width, p.Height, true, th)
}
