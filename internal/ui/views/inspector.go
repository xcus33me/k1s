package views

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
	"k1s/internal/ui/components"
	"k1s/internal/ui/layout"
)

// InspectorTab enumerates the 4 tabs inside the Split Inspector Drawer.
type InspectorTab int

const (
	TabSummary InspectorTab = iota
	TabYAML
	TabLogs
	TabEvents
)

// InspectorDrawer renders a live side/bottom preview pane alongside the resource table.
type InspectorDrawer struct {
	Open       bool
	Focused    bool
	Tab        InspectorTab
	Resource   *k8s.Row
	Summary    *k8s.ResourceSummary
	RawYAML    string
	LogLines   []k8s.LogLine
	Loading    bool
	Err        string
	Viewport   viewport.Model
	Width      int
	Height     int
	lastRender string
}

func NewInspectorDrawer() *InspectorDrawer {
	vp := viewport.New()
	vp.SoftWrap = true
	vp.MouseWheelEnabled = true
	return &InspectorDrawer{
		Viewport: vp,
	}
}

func (d *InspectorDrawer) SetSize(w, h int) {
	d.Width = w
	d.Height = h
	innerW := max(10, w-4)
	innerH := max(3, h-4) // borders(2) + tabs(1) + divider(1)
	d.Viewport.SetWidth(innerW)
	d.Viewport.SetHeight(innerH)
}

func (d *InspectorDrawer) SetTab(tab InspectorTab, th *theme.Theme) {
	d.Tab = tab
	d.RefreshContent(th)
	d.Viewport.GotoTop()
}

func (d *InspectorDrawer) NextTab(th *theme.Theme) {
	d.SetTab((d.Tab+1)%4, th)
}

func (d *InspectorDrawer) PrevTab(th *theme.Theme) {
	d.SetTab((d.Tab+3)%4, th)
}

func (d *InspectorDrawer) SetTarget(row *k8s.Row) {
	if row == nil {
		d.Resource = nil
		d.Summary = nil
		d.RawYAML = ""
		d.LogLines = nil
		return
	}
	if d.Resource != nil && d.Resource.UID == row.UID {
		return
	}
	cp := *row
	d.Resource = &cp
	d.Summary = nil
	d.RawYAML = ""
	d.LogLines = nil
	d.Loading = true
	d.Err = ""
}

func (d *InspectorDrawer) AppendLog(line k8s.LogLine, th *theme.Theme) {
	d.LogLines = append(d.LogLines, line)
	if len(d.LogLines) > 250 {
		d.LogLines = d.LogLines[len(d.LogLines)-250:]
	}
	if d.Tab == TabLogs {
		atBot := d.Viewport.AtBottom()
		d.RefreshContent(th)
		if atBot {
			d.Viewport.GotoBottom()
		}
	}
}

func (d *InspectorDrawer) RefreshContent(th *theme.Theme) {
	if d.Resource == nil {
		d.Viewport.SetContent(th.MutedText.Render("Select a resource to inspect"))
		return
	}
	if d.Err != "" {
		d.Viewport.SetContent(th.ErrorText.Render("✖ " + d.Err))
		return
	}
	if d.Loading && d.Summary == nil && d.RawYAML == "" {
		d.Viewport.SetContent(th.MutedText.Render("◌ Loading details..."))
		return
	}

	switch d.Tab {
	case TabSummary:
		d.Viewport.SetContent(d.renderSummary(th))
	case TabYAML:
		if d.RawYAML == "" {
			d.Viewport.SetContent(th.MutedText.Render("◌ Loading YAML..."))
		} else {
			d.Viewport.SetContent(components.HighlightYAML(d.RawYAML, th))
		}
	case TabLogs:
		if d.Resource.GVR != k8s.GVRPods {
			d.Viewport.SetContent(th.MutedText.Render("Logs are available for Pods.\nPress Enter on a workload to drill into its Pods."))
		} else if len(d.LogLines) == 0 {
			d.Viewport.SetContent(th.MutedText.Render("◌ Waiting for pod logs..."))
		} else {
			var lines []string
			for _, ll := range d.LogLines {
				prefix := ""
				if ll.Container != "" {
					prefix = th.AccentText.Render("["+ll.Container+"] ")
				}
				lines = append(lines, prefix+components.FormatLogLine(ll.Text, true, th))
			}
			d.Viewport.SetContent(strings.Join(lines, "\n"))
		}
	case TabEvents:
		if d.Summary == nil || len(d.Summary.Events) == 0 {
			d.Viewport.SetContent(th.MutedText.Render("✓ No recent events for this resource."))
		} else {
			var sb strings.Builder
			for _, ev := range d.Summary.Events {
				icon := th.SuccessText.Render("●")
				if ev.Type == "Warning" {
					icon = th.WarningText.Render("▲")
				}
				sb.WriteString(fmt.Sprintf("%s %s %s %s\n",
					icon,
					th.DimText.Render(ev.Age),
					th.BoldText.Render(ev.Reason),
					th.DimText.Render(fmt.Sprintf("(×%d)", ev.Count)),
				))
				sb.WriteString("  " + th.KVVal.Render(ev.Message) + "\n\n")
			}
			d.Viewport.SetContent(strings.TrimRight(sb.String(), "\n"))
		}
	}
}

func (d *InspectorDrawer) renderSummary(th *theme.Theme) string {
	if d.Summary == nil {
		return th.MutedText.Render("◌ Loading summary...")
	}
	s := d.Summary
	var sb strings.Builder

	// Status banner
	sb.WriteString(th.KVKey.Render("Status:  ") + th.RenderStatus(s.StatusLevel, s.Status, false) + "\n")
	if s.StatusReason != "" {
		sb.WriteString(th.KVKey.Render("Reason:  ") + th.ErrorText.Render(s.StatusReason) + "\n")
	}
	if s.Namespace != "" {
		sb.WriteString(th.KVKey.Render("NS:      ") + th.InfoText.Render(s.Namespace) + "  " + th.KVKey.Render("Age: ") + th.KVVal.Render(s.Age) + "\n")
	}
	for _, kv := range s.Metadata {
		sb.WriteString(th.KVKey.Render(fmt.Sprintf("%-9s", kv.Key+":")) + th.KVVal.Render(kv.Value) + "\n")
	}

	if len(s.Containers) > 0 {
		sb.WriteString("\n" + th.SectionHead.Render("Containers") + "\n")
		for _, c := range s.Containers {
			st := c.State
			if c.Reason != "" {
				st = c.Reason
			}
			sb.WriteString(fmt.Sprintf(" %s  %s\n",
				th.RenderStatus(c.StatusLevel, c.Name, false),
				th.DimText.Render(st),
			))
			sb.WriteString(fmt.Sprintf("   %s  %s\n",
				th.DimText.Render(c.Image),
				th.MutedText.Render(fmt.Sprintf("CPU %s · MEM %s", c.CPU, c.MEM)),
			))
		}
	}

	if len(s.Conditions) > 0 {
		sb.WriteString("\n" + th.SectionHead.Render("Conditions") + "\n")
		for _, c := range s.Conditions {
			badge := th.SuccessText.Render("✓")
			if !strings.EqualFold(c.Status, "true") {
				badge = th.WarningText.Render("◐")
			}
			line := fmt.Sprintf(" %s %-14s %s", badge, c.Type, th.DimText.Render(c.Reason))
			sb.WriteString(line + "\n")
		}
	}

	if len(s.Labels) > 0 {
		sb.WriteString("\n" + th.SectionHead.Render("Labels") + "\n")
		keys := make([]string, 0, len(s.Labels))
		for k := range s.Labels {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sb.WriteString(" " + th.LabelPill.Render(k+"="+s.Labels[k]) + "\n")
		}
	}

	if len(s.Events) > 0 {
		sb.WriteString("\n" + th.SectionHead.Render(fmt.Sprintf("Recent Events (%d)", len(s.Events))) + "\n")
		for i, ev := range s.Events {
			if i >= 4 {
				break
			}
			icon := th.SuccessText.Render("●")
			if ev.Type == "Warning" {
				icon = th.WarningText.Render("▲")
			}
			sb.WriteString(fmt.Sprintf(" %s %s %s: %s\n", icon, th.DimText.Render(ev.Age), th.BoldText.Render(ev.Reason), ev.Message))
		}
	}

	return strings.TrimRight(sb.String(), "\n")
}

func (d *InspectorDrawer) Update(msg tea.Msg, th *theme.Theme) tea.Cmd {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "[":
			d.PrevTab(th)
			return nil
		case "]":
			d.NextTab(th)
			return nil
		case "1":
			d.SetTab(TabSummary, th)
			return nil
		case "2":
			d.SetTab(TabYAML, th)
			return nil
		case "3":
			d.SetTab(TabLogs, th)
			return nil
		case "4":
			d.SetTab(TabEvents, th)
			return nil
		case "g":
			d.Viewport.GotoTop()
			return nil
		case "G":
			d.Viewport.GotoBottom()
			return nil
		}
	}
	var cmd tea.Cmd
	d.Viewport, cmd = d.Viewport.Update(msg)
	return cmd
}

func (d *InspectorDrawer) View(th *theme.Theme) string {
	tabs := []struct {
		id    InspectorTab
		label string
	}{
		{TabSummary, "Summary"},
		{TabYAML, "YAML"},
		{TabLogs, "Logs"},
		{TabEvents, "Events"},
	}

	var tabParts []string
	for _, tb := range tabs {
		if tb.id == d.Tab {
			tabParts = append(tabParts, th.TabActive.Render(tb.label))
		} else {
			tabParts = append(tabParts, th.TabInactive.Render(tb.label))
		}
	}
	tabLine := " " + strings.Join(tabParts, " ")
	div := lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", max(4, d.Width-2)))
	vpBody := lipgloss.NewStyle().Padding(0, 1).Render(d.Viewport.View())
	body := tabLine + "\n" + div + "\n" + vpBody

	title := th.PanelTitle.Render("Inspector")
	if d.Resource != nil {
		title = th.PanelTitle.Render("Inspector: ") + th.BoldText.Render(d.Resource.Name)
	}
	pct := fmt.Sprintf("%3.0f%%", d.Viewport.ScrollPercent()*100)
	bottomL := th.DimText.Render("[ / ] tabs · Tab hide · y YAML · l logs")
	bottomR := th.DimText.Render(pct)

	return layout.RenderPanel(title, "", bottomL, bottomR, body, d.Width, d.Height, d.Focused, th)
}
