package views

import (
	"fmt"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/theme"
	"k1s/internal/ui/components"
	"k1s/internal/ui/layout"
)

// DocMode selects how TextViewer highlights its content.
type DocMode int

const (
	DocYAML DocMode = iota
	DocDescribe
	DocSecret
)

// TextViewer is a full-screen syntax-highlighted document viewer for YAML (`y`), Describe (`d`), and Decoded Secrets (`x`).
type TextViewer struct {
	Title             string
	Mode              DocMode
	RawContent        string
	ShowLineNumbers   bool
	ShowManagedFields bool
	Wrap              bool
	Viewport          viewport.Model
	SearchInput       textinput.Model
	Searching         bool
	SearchQuery       string
	MatchCount        int
	Width             int
	Height            int
}

func NewTextViewer(title string, mode DocMode, raw string, th *theme.Theme) *TextViewer {
	vp := viewport.New()
	vp.SoftWrap = true
	vp.MouseWheelEnabled = true

	si := textinput.New()
	si.Prompt = "/ "
	si.Placeholder = "search..."
	si.CharLimit = 80

	tv := &TextViewer{
		Title:           title,
		Mode:            mode,
		RawContent:      raw,
		ShowLineNumbers: true,
		Wrap:            true,
		Viewport:        vp,
		SearchInput:     si,
	}
	tv.applyThemeAndContent(th)
	return tv
}

func (v *TextViewer) SetContent(raw string, th *theme.Theme) {
	v.RawContent = raw
	v.applyThemeAndContent(th)
}

func (v *TextViewer) SetSize(w, h int) {
	v.Width = w
	v.Height = h
	v.Viewport.SetWidth(max(10, w-2))
	v.Viewport.SetHeight(max(3, h-2))
}

func (v *TextViewer) applyThemeAndContent(th *theme.Theme) {
	v.Viewport.SoftWrap = v.Wrap
	v.Viewport.HighlightStyle = th.SearchMatch
	v.Viewport.SelectedHighlightStyle = th.SearchActive

	if v.ShowLineNumbers {
		dim := th.DimText
		sep := th.TopBarSep
		v.Viewport.LeftGutterFunc = func(ctx viewport.GutterContext) string {
			if ctx.Soft {
				return dim.Render("     ") + sep.Render("│ ")
			}
			if ctx.Index >= ctx.TotalLines {
				return dim.Render("   ~ ") + sep.Render("│ ")
			}
			return dim.Render(fmt.Sprintf("%4d ", ctx.Index+1)) + sep.Render("│ ")
		}
	} else {
		v.Viewport.LeftGutterFunc = nil
	}

	var styled string
	switch v.Mode {
	case DocYAML:
		styled = components.HighlightYAML(v.RawContent, th)
	case DocDescribe, DocSecret:
		styled = components.HighlightDescribe(v.RawContent, th)
	default:
		styled = v.RawContent
	}
	v.Viewport.SetContent(styled)
	v.applySearch()
}

func (v *TextViewer) applySearch() {
	if v.SearchQuery == "" {
		v.Viewport.ClearHighlights()
		v.MatchCount = 0
		return
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(v.SearchQuery))
	if err != nil {
		return
	}
	matches := re.FindAllStringIndex(v.Viewport.GetContent(), -1)
	v.MatchCount = len(matches)
	v.Viewport.SetHighlights(matches)
}

// Update handles navigation, search, wrap, line-numbers, copy, and managedFields toggles.
// Returns (requestReloadManagedFields, copyText, cmd).
func (v *TextViewer) Update(msg tea.Msg, th *theme.Theme) (bool, string, tea.Cmd) {
	if v.Searching {
		if kp, ok := msg.(tea.KeyPressMsg); ok {
			switch kp.String() {
			case "esc":
				v.Searching = false
				v.SearchInput.Blur()
				v.SearchQuery = ""
				v.applySearch()
				return false, "", nil
			case "enter":
				v.Searching = false
				v.SearchInput.Blur()
				v.SearchQuery = v.SearchInput.Value()
				v.applySearch()
				return false, "", nil
			}
		}
		var cmd tea.Cmd
		v.SearchInput, cmd = v.SearchInput.Update(msg)
		v.SearchQuery = v.SearchInput.Value()
		v.applySearch()
		return false, "", cmd
	}

	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "/":
			v.Searching = true
			v.SearchInput.SetValue(v.SearchQuery)
			v.SearchInput.CursorEnd()
			return false, "", v.SearchInput.Focus()
		case "n":
			if v.MatchCount > 0 {
				v.Viewport.HighlightNext()
			}
			return false, "", nil
		case "N":
			if v.MatchCount > 0 {
				v.Viewport.HighlightPrevious()
			}
			return false, "", nil
		case "w":
			v.Wrap = !v.Wrap
			v.applyThemeAndContent(th)
			return false, "", nil
		case "#":
			v.ShowLineNumbers = !v.ShowLineNumbers
			v.applyThemeAndContent(th)
			return false, "", nil
		case "m":
			if v.Mode == DocYAML {
				v.ShowManagedFields = !v.ShowManagedFields
				return true, "", nil
			}
		case "c":
			return false, v.RawContent, nil
		case "g":
			v.Viewport.GotoTop()
			return false, "", nil
		case "G":
			v.Viewport.GotoBottom()
			return false, "", nil
		case "ctrl+d":
			v.Viewport.HalfPageDown()
			return false, "", nil
		case "ctrl+u":
			v.Viewport.HalfPageUp()
			return false, "", nil
		}
	}

	var cmd tea.Cmd
	v.Viewport, cmd = v.Viewport.Update(msg)
	return false, "", cmd
}

func (v *TextViewer) FooterHints() []layout.KeyHint {
	hints := []layout.KeyHint{
		{Key: "esc", Desc: "back"},
		{Key: "/", Desc: "search"},
		{Key: "n/N", Desc: "next/prev"},
		{Key: "w", Desc: "wrap"},
		{Key: "#", Desc: "lines"},
		{Key: "c", Desc: "copy"},
	}
	if v.Mode == DocYAML {
		hints = append(hints, layout.KeyHint{Key: "m", Desc: "managedFields"}, layout.KeyHint{Key: "e", Desc: "edit"})
	}
	return hints
}

func (v *TextViewer) View(th *theme.Theme) string {
	var pills []string
	if v.Wrap {
		pills = append(pills, th.AccentText.Render("wrap:on"))
	} else {
		pills = append(pills, th.DimText.Render("wrap:off"))
	}
	if v.Mode == DocYAML {
		if v.ShowManagedFields {
			pills = append(pills, th.WarningText.Render("managedFields:on"))
		} else {
			pills = append(pills, th.DimText.Render("managedFields:off"))
		}
	}
	if v.SearchQuery != "" {
		pills = append(pills, th.FilterMatch.Render(fmt.Sprintf("/%s (%d)", v.SearchQuery, v.MatchCount)))
	}

	topLeft := th.PanelTitle.Render(v.Title)
	topRight := strings.Join(pills, th.TopBarSep.Render(" · "))

	bottomLeft := ""
	if v.Searching {
		bottomLeft = v.SearchInput.View()
	} else {
		bottomLeft = th.DimText.Render(fmt.Sprintf("%d lines", v.Viewport.TotalLineCount()))
	}
	bottomRight := th.MutedText.Render(fmt.Sprintf("%3.0f%%", v.Viewport.ScrollPercent()*100))

	body := v.Viewport.View()
	return layout.RenderPanel(topLeft, topRight, bottomLeft, bottomRight, body, v.Width, v.Height, true, th)
}

// ReapplyTheme updates syntax highlighting after a live theme change.
func (v *TextViewer) ReapplyTheme(th *theme.Theme) {
	v.applyThemeAndContent(th)
}

// Unused import safeguard if needed
var _ = lipgloss.NewStyle
