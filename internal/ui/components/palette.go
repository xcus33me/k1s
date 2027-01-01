package components

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

// CommandCandidate represents a selectable command or Kubernetes resource in the Command Palette.
type CommandCandidate struct {
	Name       string
	Aliases    string
	Group      string
	Scope      string
	ExecText   string // What gets executed when picked
	IsSpecial  bool
}

// ParsedCommand is the result of submitting the Command Palette.
type ParsedCommand struct {
	Command       string
	Args          []string
	Namespace     string
	LabelSelector string
}

// CommandPalette is a Spotlight-style floating overlay triggered by `:`.
type CommandPalette struct {
	Input      textinput.Model
	AllItems   []CommandCandidate
	Matches    []CommandCandidate
	Cursor     int
	Active     bool
	History    []string
	HistIdx    int
}

// NewCommandPalette initializes the Command Palette widget.
func NewCommandPalette() *CommandPalette {
	ti := textinput.New()
	ti.Prompt = ": "
	ti.Placeholder = "pod, deploy, svc, xray, pulse, ctx, ns, theme..."
	ti.CharLimit = 160
	ti.SetWidth(54)

	return &CommandPalette{
		Input:   ti,
		HistIdx: -1,
	}
}

// SetCatalog refreshes available resources and special k1s commands.
func (p *CommandPalette) SetCatalog(resources []k8s.ResourceMeta, customAliases map[string]string) {
	items := make([]CommandCandidate, 0, len(resources)+10)
	for _, r := range resources {
		grp := r.GVR.Group
		if grp == "" {
			grp = "v1"
		} else if grp == "_k1s" {
			grp = "k1s"
		} else {
			grp = r.GVR.Group + "/" + r.GVR.Version
		}
		scope := "Cluster"
		if r.Namespaced {
			scope = "Namespaced"
		}
		items = append(items, CommandCandidate{
			Name:     r.GVR.Resource,
			Aliases:  strings.Join(r.ShortNames, ", "),
			Group:    grp,
			Scope:    scope,
			ExecText: r.GVR.Resource,
		})
	}

	specials := []CommandCandidate{
		{Name: "xray", Aliases: "xr, tree", Group: "k1s/view", Scope: "XRay Tree", ExecText: "xray", IsSpecial: true},
		{Name: "pulse", Aliases: "pu, overview", Group: "k1s/view", Scope: "Dashboard", ExecText: "pulse", IsSpecial: true},
		{Name: "theme", Aliases: "skin, colors", Group: "k1s/ui", Scope: "Themes", ExecText: "theme", IsSpecial: true},
		{Name: "aliases", Aliases: "alias", Group: "k1s/ui", Scope: "Modal", ExecText: "aliases", IsSpecial: true},
		{Name: "readonly", Aliases: "ro", Group: "k1s/mode", Scope: "Toggle RO", ExecText: "readonly", IsSpecial: true},
		{Name: "quit", Aliases: "q, exit", Group: "k1s/app", Scope: "Exit", ExecText: "quit", IsSpecial: true},
	}
	items = append(items, specials...)

	// Append user custom aliases not already present
	for alias, target := range customAliases {
		exists := false
		for _, it := range items {
			if it.Name == alias {
				exists = true
				break
			}
		}
		if !exists {
			// Skip if already listed in shortnames
			inShort := false
			for _, it := range items {
				if it.Name == target {
					inShort = true
					break
				}
			}
			if !inShort {
				items = append(items, CommandCandidate{
					Name:     alias,
					Aliases:  "→ " + target,
					Group:    "alias",
					Scope:    "Custom",
					ExecText: target,
				})
			}
		}
	}

	p.AllItems = items
	p.filter()
}

// Open activates and focuses the Command Palette.
func (p *CommandPalette) Open(initial string) tea.Cmd {
	p.Active = true
	p.Input.SetValue(initial)
	p.Input.CursorEnd()
	p.Cursor = 0
	p.HistIdx = -1
	p.filter()
	return p.Input.Focus()
}

// Close hides the Command Palette.
func (p *CommandPalette) Close() {
	p.Active = false
	p.Input.Blur()
}

// Update handles keypresses when the palette is open.
// Returns (submittedCommand, handled, tea.Cmd).
func (p *CommandPalette) Update(msg tea.Msg) (*ParsedCommand, bool, tea.Cmd) {
	if !p.Active {
		return nil, false, nil
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "ctrl+c":
			p.Close()
			return nil, true, nil
		case "down", "ctrl+n":
			if len(p.Matches) > 0 {
				p.Cursor = (p.Cursor + 1) % len(p.Matches)
			}
			return nil, true, nil
		case "up", "ctrl+p":
			if len(p.Matches) > 0 {
				p.Cursor = (p.Cursor - 1 + len(p.Matches)) % len(p.Matches)
			}
			return nil, true, nil
		case "tab":
			if p.Cursor >= 0 && p.Cursor < len(p.Matches) {
				p.Input.SetValue(p.Matches[p.Cursor].ExecText)
				p.Input.CursorEnd()
				p.filter()
			}
			return nil, true, nil
		case "enter":
			raw := strings.TrimSpace(p.Input.Value())
			// If user typed a single prefix that doesn't have arguments and highlighted a match, use it if not exact
			fields := strings.Fields(raw)
			if len(fields) == 0 && len(p.Matches) > 0 {
				raw = p.Matches[p.Cursor].ExecText
			} else if len(fields) == 1 && len(p.Matches) > 0 {
				// Use highlighted candidate unless user typed exact shortname of another match
				exact := false
				for _, m := range p.Matches {
					if strings.EqualFold(m.Name, raw) || hasShortName(m.Aliases, raw) {
						exact = true
						break
					}
				}
				if !exact && p.Cursor < len(p.Matches) {
					raw = p.Matches[p.Cursor].ExecText
				}
			}
			if raw != "" {
				p.History = append(p.History, raw)
			}
			p.Close()
			return ParseCommandLine(raw), true, nil
		}
	}

	var cmd tea.Cmd
	p.Input, cmd = p.Input.Update(msg)
	p.filter()
	return nil, true, cmd
}

func hasShortName(aliases, token string) bool {
	tok := strings.ToLower(token)
	for _, a := range strings.Split(aliases, ",") {
		if strings.ToLower(strings.TrimSpace(a)) == tok {
			return true
		}
	}
	return false
}

// ParseCommandLine parses k9s-style command inputs:
// ":po kube-system", ":po -A", ":po -l app=web", ":xray deploy", ":theme tokyo-night".
func ParseCommandLine(raw string) *ParsedCommand {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, ":"))
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return nil
	}
	pc := &ParsedCommand{Command: strings.ToLower(fields[0])}
	rest := fields[1:]
	for i := 0; i < len(rest); i++ {
		tok := rest[i]
		switch {
		case tok == "-A" || tok == "--all-namespaces":
			pc.Namespace = "all"
		case tok == "-l" && i+1 < len(rest):
			pc.LabelSelector = rest[i+1]
			i++
		case strings.HasPrefix(tok, "-l="):
			pc.LabelSelector = strings.TrimPrefix(tok, "-l=")
		case strings.Contains(tok, "=") && pc.Command != "theme":
			pc.LabelSelector = tok
		default:
			if pc.Namespace == "" && pc.Command != "xray" && pc.Command != "theme" {
				pc.Namespace = tok
			} else {
				pc.Args = append(pc.Args, tok)
			}
		}
	}
	return pc
}

func (p *CommandPalette) filter() {
	raw := strings.TrimSpace(p.Input.Value())
	firstTok := ""
	if fields := strings.Fields(raw); len(fields) > 0 {
		firstTok = strings.ToLower(fields[0])
	}

	if firstTok == "" {
		limit := min(10, len(p.AllItems))
		p.Matches = p.AllItems[:limit]
		p.Cursor = 0
		return
	}

	var exact, prefix, sub []CommandCandidate
	for _, it := range p.AllItems {
		nameL := strings.ToLower(it.Name)
		aliasL := strings.ToLower(it.Aliases)
		switch {
		case nameL == firstTok || hasShortName(aliasL, firstTok):
			exact = append(exact, it)
		case strings.HasPrefix(nameL, firstTok) || strings.HasPrefix(aliasL, firstTok):
			prefix = append(prefix, it)
		case strings.Contains(nameL, firstTok) || strings.Contains(aliasL, firstTok) || fuzzyMatch(nameL, firstTok):
			sub = append(sub, it)
		}
	}
	out := append(exact, prefix...)
	out = append(out, sub...)
	if len(out) > 10 {
		out = out[:10]
	}
	p.Matches = out
	if p.Cursor >= len(p.Matches) {
		p.Cursor = 0
	}
}

// View renders the floating Spotlight-style Command Palette modal.
func (p *CommandPalette) View(maxWidth int, th *theme.Theme) string {
	boxW := min(72, max(44, maxWidth-8))
	innerW := boxW - 6
	p.Input.SetWidth(innerW - 4)

	styles := p.Input.Styles()
	styles.Focused.Prompt = lipgloss.NewStyle().Bold(true).Foreground(th.Palette.Accent)
	styles.Focused.Text = lipgloss.NewStyle().Foreground(th.Palette.Text)
	styles.Focused.Placeholder = lipgloss.NewStyle().Foreground(th.Palette.TextDim)
	p.Input.SetStyles(styles)

	var sb strings.Builder
	title := th.ModalTitle.Render("⌘ Command Palette") + "  " + th.DimText.Render("Tab autocomplete · Enter run · Esc close")
	sb.WriteString(title + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", innerW)) + "\n")
	sb.WriteString(p.Input.View() + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", innerW)) + "\n")

	if len(p.Matches) == 0 {
		sb.WriteString(th.MutedText.Render("  No matching commands or resources") + "\n")
	} else {
		for i, m := range p.Matches {
			isSel := i == p.Cursor
			prefix := "  "
			if isSel {
				prefix = lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(th.Palette.SelectionBg).Bold(true).Render("▎ ")
			}

			nameW := 22
			aliasW := max(10, innerW-nameW-22)
			grpW := 16

			nameStr := alignPlain(m.Name, nameW, false)
			aliasStr := alignPlain(m.Aliases, aliasW, false)
			grpStr := alignPlain(m.Group, grpW, true)

			var line string
			if isSel {
				bg := th.Palette.SelectionBg
				line = prefix +
					lipgloss.NewStyle().Bold(true).Foreground(th.Palette.Text).Background(bg).Render(nameStr) +
					lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(bg).Render(aliasStr) +
					lipgloss.NewStyle().Foreground(th.Palette.TextMuted).Background(bg).Render(grpStr)
			} else {
				nameCol := th.Palette.Text
				if m.IsSpecial {
					nameCol = th.Palette.AccentAlt
				}
				line = prefix +
					lipgloss.NewStyle().Foreground(nameCol).Background(th.Palette.BgAlt).Render(nameStr) +
					lipgloss.NewStyle().Foreground(th.Palette.TextDim).Background(th.Palette.BgAlt).Render(aliasStr) +
					lipgloss.NewStyle().Foreground(th.Palette.TextDim).Background(th.Palette.BgAlt).Render(grpStr)
			}
			sb.WriteString(line + "\n")
		}
	}

	sb.WriteString(lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", innerW)) + "\n")
	tip := fmt.Sprintf("Tip: :po kube-system · :po -A · :po -l app=billing-api · :xray · :pulse")
	sb.WriteString(th.DimText.Render(alignPlain(tip, innerW, false)))

	return th.ModalBox.Width(boxW).Render(sb.String())
}
