package components

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

// ToastLevel classifies a floating notification pill.
type ToastLevel int

const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarn
	ToastError
)

// Toast is a non-blocking notification rendered in the bottom-right layer.
type Toast struct {
	ID        int
	Message   string
	Level     ToastLevel
	ExpiresAt time.Time
}

// RenderToasts formats active toast pills stacked vertically.
func RenderToasts(toasts []Toast, th *theme.Theme) string {
	if len(toasts) == 0 {
		return ""
	}
	var parts []string
	for _, ts := range toasts {
		switch ts.Level {
		case ToastSuccess:
			parts = append(parts, th.ToastOK.Render("✓ "+ts.Message))
		case ToastError:
			parts = append(parts, th.ToastErr.Render("✖ "+ts.Message))
		case ToastWarn:
			parts = append(parts, th.ToastWarn.Render("▲ "+ts.Message))
		default:
			parts = append(parts, th.ToastInfo.Render("● "+ts.Message))
		}
	}
	return strings.Join(parts, "\n")
}

// DeleteModal asks confirmation before deleting one or more resources.
type DeleteModal struct {
	Active  bool
	Rows    []k8s.Row
	IsProd  bool
	Force   bool
	Cascade bool
	Focus   int // 0=Delete, 1=Cancel
}

func NewDeleteModal(rows []k8s.Row, isProd bool) *DeleteModal {
	return &DeleteModal{
		Active:  true,
		Rows:    rows,
		IsProd:  isProd,
		Cascade: true,
		Focus:   1, // Safe default: Cancel highlighted in prod, Delete in non-prod
	}
}

func (m *DeleteModal) Update(msg tea.Msg) (confirmed bool, closed bool) {
	if !m.Active {
		return false, false
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q", "ctrl+c":
			m.Active = false
			return false, true
		case "f":
			m.Force = !m.Force
		case "c":
			m.Cascade = !m.Cascade
		case "left", "h", "right", "l", "tab":
			m.Focus = 1 - m.Focus
		case "y":
			m.Active = false
			return true, true
		case "n":
			m.Active = false
			return false, true
		case "enter":
			m.Active = false
			return m.Focus == 0, true
		}
	}
	return false, false
}

func (m *DeleteModal) View(maxW int, th *theme.Theme) string {
	boxW := min(62, max(44, maxW-10))
	var sb strings.Builder
	sb.WriteString(th.ErrorText.Bold(true).Render("✖ Confirm Delete") + "\n\n")
	if m.IsProd {
		sb.WriteString(th.ProdBadge.Render("▲ PRODUCTION CONTEXT — DESTRUCTIVE ACTION") + "\n\n")
	}
	if len(m.Rows) == 1 {
		r := m.Rows[0]
		sb.WriteString(fmt.Sprintf("Delete %s %s", th.MutedText.Render(r.Kind), th.BoldText.Render(r.Name)))
		if r.Namespace != "" {
			sb.WriteString(" in " + th.AccentText.Render(r.Namespace))
		}
		sb.WriteString("?\n\n")
	} else {
		sb.WriteString(fmt.Sprintf("Delete %s selected resources?\n", th.ErrorText.Bold(true).Render(fmt.Sprintf("%d", len(m.Rows)))))
		for i, r := range m.Rows {
			if i >= 5 {
				sb.WriteString(th.DimText.Render(fmt.Sprintf("  … and %d more\n", len(m.Rows)-5)))
				break
			}
			sb.WriteString("  • " + th.BoldText.Render(r.Name) + " " + th.DimText.Render("("+r.Namespace+")") + "\n")
		}
		sb.WriteString("\n")
	}

	chk := func(on bool, key, label string) string {
		box := "[ ]"
		if on {
			box = "[✓]"
		}
		return th.Keycap.Render(key) + " " + box + " " + label
	}
	sb.WriteString(chk(m.Force, "f", "Force (grace-period=0)") + "\n")
	sb.WriteString(chk(m.Cascade, "c", "Cascade background deletion") + "\n\n")

	delBtn := th.ModalBtn.Render("Delete")
	canBtn := th.ModalBtn.Render("Cancel")
	if m.Focus == 0 {
		delBtn = th.ModalBtnDng.Render("Delete")
	} else {
		canBtn = th.ModalBtnAct.Render("Cancel")
	}
	sb.WriteString(delBtn + "   " + canBtn + "   " + th.DimText.Render("(←/→ select · Enter confirm)"))
	return th.ModalDanger.Width(boxW).Render(sb.String())
}

// ScaleModal lets the user adjust workload replicas smoothly.
type ScaleModal struct {
	Active  bool
	Row     k8s.Row
	Current int32
	Target  int32
	Input   textinput.Model
}

func NewScaleModal(row k8s.Row, current int32) *ScaleModal {
	ti := textinput.New()
	ti.Prompt = "Replicas: "
	ti.SetValue(fmt.Sprintf("%d", current))
	ti.CharLimit = 4
	ti.SetWidth(12)
	ti.Focus()
	return &ScaleModal{
		Active:  true,
		Row:     row,
		Current: current,
		Target:  current,
		Input:   ti,
	}
}

func (m *ScaleModal) Update(msg tea.Msg) (replicas int32, confirmed bool, closed bool, cmd tea.Cmd) {
	if !m.Active {
		return 0, false, false, nil
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "ctrl+c":
			m.Active = false
			return 0, false, true, nil
		case "up", "right", "+":
			m.Target++
			m.Input.SetValue(strconv.Itoa(int(m.Target)))
			m.Input.CursorEnd()
			return m.Target, false, false, nil
		case "down", "left", "-":
			if m.Target > 0 {
				m.Target--
				m.Input.SetValue(strconv.Itoa(int(m.Target)))
				m.Input.CursorEnd()
			}
			return m.Target, false, false, nil
		case "enter":
			if v, err := strconv.Atoi(strings.TrimSpace(m.Input.Value())); err == nil && v >= 0 {
				m.Target = int32(v)
				m.Active = false
				return m.Target, true, true, nil
			}
			return m.Target, false, false, nil
		}
	}
	m.Input, cmd = m.Input.Update(msg)
	if v, err := strconv.Atoi(strings.TrimSpace(m.Input.Value())); err == nil && v >= 0 {
		m.Target = int32(v)
	}
	return m.Target, false, false, cmd
}

func (m *ScaleModal) View(maxW int, th *theme.Theme) string {
	boxW := min(54, max(40, maxW-10))
	var sb strings.Builder
	sb.WriteString(th.ModalTitle.Render("⇵ Scale Workload") + "\n\n")
	sb.WriteString(fmt.Sprintf("%s %s (%s)\n\n",
		th.MutedText.Render(m.Row.Kind),
		th.BoldText.Render(m.Row.Name),
		th.AccentText.Render(m.Row.Namespace),
	))
	diff := fmt.Sprintf("Current: %s  →  Target: %s",
		th.MutedText.Render(fmt.Sprintf("%d", m.Current)),
		th.SuccessText.Bold(true).Render(fmt.Sprintf("%d", m.Target)),
	)
	sb.WriteString(diff + "\n\n")
	sb.WriteString(m.Input.View() + "\n\n")
	sb.WriteString(th.DimText.Render("↑/↓ or +/- adjust · Enter apply · Esc cancel"))
	return th.ModalBox.Width(boxW).Render(sb.String())
}

// PortForwardModal allows picking container/service port and local port.
type PortForwardModal struct {
	Active     bool
	Row        k8s.Row
	Ports      []k8s.PortInfo
	PortIdx    int
	LocalInput textinput.Model
	AddrInput  textinput.Model
	FocusField int // 0=Port select, 1=LocalPort, 2=Address
}

func NewPortForwardModal(row k8s.Row, ports []k8s.PortInfo) *PortForwardModal {
	if len(ports) == 0 {
		ports = []k8s.PortInfo{{Name: "http", Protocol: "TCP", Port: 8080}}
	}
	li := textinput.New()
	li.Prompt = "Local Port: "
	li.SetValue(fmt.Sprintf("%d", ports[0].Port))
	li.CharLimit = 5
	li.SetWidth(16)
	li.Focus()

	ai := textinput.New()
	ai.Prompt = "Address:    "
	ai.SetValue("127.0.0.1")
	ai.CharLimit = 40
	ai.SetWidth(24)

	return &PortForwardModal{
		Active:     true,
		Row:        row,
		Ports:      ports,
		PortIdx:    0,
		LocalInput: li,
		AddrInput:  ai,
		FocusField: 1,
	}
}

func (m *PortForwardModal) Update(msg tea.Msg) (spec *k8s.PortForwardSpec, closed bool, cmd tea.Cmd) {
	if !m.Active {
		return nil, false, nil
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "ctrl+c":
			m.Active = false
			return nil, true, nil
		case "tab":
			m.FocusField = (m.FocusField + 1) % 3
			m.LocalInput.Blur()
			m.AddrInput.Blur()
			if m.FocusField == 1 {
				m.LocalInput.Focus()
			} else if m.FocusField == 2 {
				m.AddrInput.Focus()
			}
			return nil, false, nil
		case "up":
			if m.FocusField == 0 && len(m.Ports) > 0 {
				m.PortIdx = (m.PortIdx - 1 + len(m.Ports)) % len(m.Ports)
				m.LocalInput.SetValue(fmt.Sprintf("%d", m.Ports[m.PortIdx].Port))
				return nil, false, nil
			}
		case "down":
			if m.FocusField == 0 && len(m.Ports) > 0 {
				m.PortIdx = (m.PortIdx + 1) % len(m.Ports)
				m.LocalInput.SetValue(fmt.Sprintf("%d", m.Ports[m.PortIdx].Port))
				return nil, false, nil
			}
		case "enter":
			lp, err := strconv.Atoi(strings.TrimSpace(m.LocalInput.Value()))
			if err != nil || lp <= 0 || lp > 65535 {
				lp = int(m.Ports[m.PortIdx].Port)
			}
			addr := strings.TrimSpace(m.AddrInput.Value())
			if addr == "" {
				addr = "127.0.0.1"
			}
			m.Active = false
			return &k8s.PortForwardSpec{
				Namespace:    m.Row.Namespace,
				ResourceKind: m.Row.Kind,
				ResourceName: m.Row.Name,
				Container:    m.Ports[m.PortIdx].ContainerName,
				Address:      addr,
				LocalPort:    lp,
				RemotePort:   int(m.Ports[m.PortIdx].Port),
			}, true, nil
		}
	}
	if m.FocusField == 1 {
		m.LocalInput, cmd = m.LocalInput.Update(msg)
	} else if m.FocusField == 2 {
		m.AddrInput, cmd = m.AddrInput.Update(msg)
	}
	return nil, false, cmd
}

func (m *PortForwardModal) View(maxW int, th *theme.Theme) string {
	boxW := min(60, max(44, maxW-10))
	var sb strings.Builder
	sb.WriteString(th.ModalTitle.Render("⇄ Port Forward") + "\n\n")
	sb.WriteString(fmt.Sprintf("%s/%s %s\n\n",
		th.MutedText.Render(m.Row.Kind),
		th.BoldText.Render(m.Row.Name),
		th.AccentText.Render("("+m.Row.Namespace+")"),
	))

	sb.WriteString(th.SectionHead.Render("Exposed Ports (Tab to switch fields):") + "\n")
	for i, pt := range m.Ports {
		mark := "  "
		if i == m.PortIdx {
			mark = th.AccentText.Bold(true).Render("▎ ")
		}
		ctr := ""
		if pt.ContainerName != "" {
			ctr = " [" + pt.ContainerName + "]"
		}
		line := fmt.Sprintf("%s%d/%s  %s%s", mark, pt.Port, pt.Protocol, pt.Name, ctr)
		if i == m.PortIdx {
			sb.WriteString(th.BoldText.Render(line) + "\n")
		} else {
			sb.WriteString(th.MutedText.Render(line) + "\n")
		}
	}
	sb.WriteString("\n")
	sb.WriteString(m.LocalInput.View() + "\n")
	sb.WriteString(m.AddrInput.View() + "\n\n")
	sb.WriteString(th.DimText.Render("Tab next field · ↑/↓ pick port · Enter start · Esc cancel"))
	return th.ModalBox.Width(boxW).Render(sb.String())
}

// ThemeModal provides a live-preview floating theme picker.
type ThemeModal struct {
	Active       bool
	Themes       []theme.Palette
	Cursor       int
	OriginalName string
}

func NewThemeModal(currentName string) *ThemeModal {
	all := theme.All()
	cur := 0
	for i, p := range all {
		if p.Name == currentName {
			cur = i
			break
		}
	}
	return &ThemeModal{
		Active:       true,
		Themes:       all,
		Cursor:       cur,
		OriginalName: currentName,
	}
}

func (m *ThemeModal) Update(msg tea.Msg) (previewName string, confirmed bool, canceled bool) {
	if !m.Active {
		return "", false, false
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q", "ctrl+c":
			m.Active = false
			return m.OriginalName, false, true
		case "down", "j":
			m.Cursor = (m.Cursor + 1) % len(m.Themes)
			return m.Themes[m.Cursor].Name, false, false
		case "up", "k":
			m.Cursor = (m.Cursor - 1 + len(m.Themes)) % len(m.Themes)
			return m.Themes[m.Cursor].Name, false, false
		case "enter":
			m.Active = false
			return m.Themes[m.Cursor].Name, true, false
		}
	}
	return "", false, false
}

func (m *ThemeModal) View(maxW int, th *theme.Theme) string {
	boxW := min(56, max(42, maxW-10))
	var sb strings.Builder
	sb.WriteString(th.ModalTitle.Render("✦ Theme Selector (Live Preview)") + "\n\n")

	for i, p := range m.Themes {
		swatches := lipgloss.NewStyle().Foreground(p.Accent).Render("●") +
			lipgloss.NewStyle().Foreground(p.AccentAlt).Render("●") +
			lipgloss.NewStyle().Foreground(p.Success).Render("●") +
			lipgloss.NewStyle().Foreground(p.Warning).Render("●") +
			lipgloss.NewStyle().Foreground(p.Error).Render("●")

		mode := "dark"
		if !p.IsDark {
			mode = "light"
		}
		if i == m.Cursor {
			row := lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(th.Palette.SelectionBg).Bold(true).Render("▎ ") +
				lipgloss.NewStyle().Foreground(th.Palette.Text).Background(th.Palette.SelectionBg).Bold(true).Render(alignPlain(p.DisplayName, 26, false)) +
				" " + swatches + " " +
				lipgloss.NewStyle().Foreground(th.Palette.TextMuted).Background(th.Palette.SelectionBg).Render(alignPlain(mode, 6, true))
			sb.WriteString(row + "\n")
		} else {
			sb.WriteString("  " + th.TableRow.Render(alignPlain(p.DisplayName, 26, false)) + " " + swatches + " " + th.DimText.Render(alignPlain(mode, 6, true)) + "\n")
		}
	}
	sb.WriteString("\n" + th.DimText.Render("j/k preview live · Enter save theme · Esc revert"))
	return th.ModalBox.Width(boxW).Render(sb.String())
}

// HelpModal shows a clean categorized cheat sheet of all k1s shortcuts.
type HelpModal struct {
	Active bool
}

func (m *HelpModal) View(maxW, maxH int, th *theme.Theme) string {
	boxW := min(92, max(64, maxW-6))
	type item struct{ k, d string }
	sections := []struct {
		title string
		items []item
	}{
		{
			title: "Navigation & Views",
			items: []item{
				{":", "Command Palette (pods, deploy, svc, crds...)"},
				{"/", "Live Filter (fuzzy, /regex, !invert)"},
				{"Enter", "Drill down (Deploy→Pods→Containers, Node→Pods)"},
				{"Esc", "Back (breadcrumbs) / clear filter / close"},
				{"0 / 1-9", "All namespaces / Favorite namespaces"},
				{"Tab", "Toggle split Inspector Drawer (Summary/YAML/Logs)"},
				{"Ctrl-e", "Compact 1-line Zen header"},
				{"Ctrl-z", "Toggle unhealthy-only filter"},
				{"Ctrl-w", "Toggle wide columns"},
				{"Ctrl-a", "Aliases & resource shortnames"},
			},
		},
		{
			title: "Inspect, Logs & Actions",
			items: []item{
				{"y / d", "Full-screen YAML / Describe (chroma syntax)"},
				{"l / p", "Streaming Logs / Previous container logs"},
				{"e", "Edit manifest in $EDITOR"},
				{"s", "Pod Shell (exec) or Scale Workload"},
				{"a", "Attach to container"},
				{"r", "Rollout Restart (Deploy / STS / DS)"},
				{"Ctrl-d / k", "Delete (confirm modal) / Instant Kill"},
				{"Shift-F", "Port-Forward (auto port discovery)"},
				{"x / t", "Decode Secret / Trigger CronJob"},
				{"Space", "Mark rows for batch actions"},
			},
		},
		{
			title: "Sorting & Special Commands",
			items: []item{
				{"Shift-N/A", "Sort by Name / Age"},
				{"Shift-S/R", "Sort by Status / Restarts"},
				{"Shift-C/M", "Sort by CPU / Memory"},
				{":xray", "Interactive resource relationship tree"},
				{":pulse", "Cluster health & top consumers dashboard"},
				{":pf", "Active Port-Forwards manager"},
				{":ctx / :ns", "Switch Context / Namespace"},
				{":helm", "Helm v3 releases viewer"},
				{":theme", "Live theme switcher (7 built-in themes)"},
				{"?", "Toggle this Help modal"},
			},
		},
	}

	colW := (boxW - 10) / 2
	if colW < 28 {
		colW = 28
	}

	renderSec := func(idx int) string {
		sec := sections[idx]
		var sb strings.Builder
		sb.WriteString(th.SectionHead.Render(sec.title) + "\n")
		for _, it := range sec.items {
			sb.WriteString(th.Keycap.Render(alignPlain(it.k, 10, false)) + " " + th.KeyDesc.Render(alignPlain(it.d, colW-14, false)) + "\n")
		}
		return sb.String()
	}

	topCols := lipgloss.JoinHorizontal(lipgloss.Top, renderSec(0), "  ", renderSec(1))
	body := th.ModalTitle.Render("? k1s Keyboard Reference") + "  " + th.DimText.Render("(k9s muscle memory + modern UI)") + "\n\n" +
		topCols + "\n" + renderSec(2) + "\n" +
		th.DimText.Render("Press ? or Esc to close")

	return th.ModalBox.Width(boxW).MaxHeight(max(16, maxH-4)).Render(body)
}

// AliasesModal displays all discoverable resources and shortnames; Enter jumps directly to one.
type AliasesModal struct {
	Active bool
	Items  []k8s.ResourceMeta
	Cursor int
	Offset int
}

func NewAliasesModal(items []k8s.ResourceMeta) *AliasesModal {
	return &AliasesModal{Active: true, Items: items}
}

func (m *AliasesModal) Update(msg tea.Msg) (picked *k8s.ResourceMeta, closed bool) {
	if !m.Active {
		return nil, false
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q", "ctrl+a", "ctrl+c":
			m.Active = false
			return nil, true
		case "down", "j":
			if len(m.Items) > 0 {
				m.Cursor = (m.Cursor + 1) % len(m.Items)
			}
		case "up", "k":
			if len(m.Items) > 0 {
				m.Cursor = (m.Cursor - 1 + len(m.Items)) % len(m.Items)
			}
		case "enter":
			if m.Cursor >= 0 && m.Cursor < len(m.Items) {
				p := m.Items[m.Cursor]
				m.Active = false
				return &p, true
			}
		}
	}
	return nil, false
}

func (m *AliasesModal) View(maxW, maxH int, th *theme.Theme) string {
	boxW := min(74, max(48, maxW-8))
	visH := min(16, max(6, maxH-10))
	if m.Cursor < m.Offset {
		m.Offset = m.Cursor
	}
	if m.Cursor >= m.Offset+visH {
		m.Offset = m.Cursor - visH + 1
	}

	var sb strings.Builder
	sb.WriteString(th.ModalTitle.Render("⌘ Resource Aliases & Shortnames") + "\n\n")
	end := min(len(m.Items), m.Offset+visH)
	for i := m.Offset; i < end; i++ {
		r := m.Items[i]
		shorts := strings.Join(r.ShortNames, ", ")
		grp := r.GVR.Group
		if grp == "" {
			grp = "v1"
		}
		if i == m.Cursor {
			bg := th.Palette.SelectionBg
			sb.WriteString(
				lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(bg).Bold(true).Render("▎ ") +
					lipgloss.NewStyle().Foreground(th.Palette.Text).Background(bg).Bold(true).Render(alignPlain(r.GVR.Resource, 24, false)) +
					lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(bg).Render(alignPlain(shorts, 24, false)) +
					lipgloss.NewStyle().Foreground(th.Palette.TextMuted).Background(bg).Render(alignPlain(grp, 16, true)) + "\n",
			)
		} else {
			sb.WriteString(
				"  " +
					th.TableRow.Render(alignPlain(r.GVR.Resource, 24, false)) +
					th.DimText.Render(alignPlain(shorts, 24, false)) +
					th.DimText.Render(alignPlain(grp, 16, true)) + "\n",
			)
		}
	}
	sb.WriteString("\n" + th.DimText.Render("j/k navigate · Enter open resource · Esc close"))
	return th.ModalBox.Width(boxW).Render(sb.String())
}
