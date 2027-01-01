package components

import (
	"fmt"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/theme"
)

// FilterBar renders an inline live-filter strip triggered by `/`.
type FilterBar struct {
	Input  textinput.Model
	Active bool
}

func NewFilterBar() *FilterBar {
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter (fuzzy, /regex, !invert)..."
	ti.CharLimit = 120
	ti.SetWidth(42)
	return &FilterBar{Input: ti}
}

func (f *FilterBar) Open(current string) tea.Cmd {
	f.Active = true
	f.Input.SetValue(current)
	f.Input.CursorEnd()
	return f.Input.Focus()
}

func (f *FilterBar) Close() {
	f.Active = false
	f.Input.Blur()
}

func (f *FilterBar) Value() string {
	return f.Input.Value()
}

// Update handles filter typing. Returns (query, submitted, canceled, cmd).
func (f *FilterBar) Update(msg tea.Msg) (string, bool, bool, tea.Cmd) {
	if !f.Active {
		return f.Input.Value(), false, false, nil
	}
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc":
			f.Input.SetValue("")
			f.Close()
			return "", false, true, nil
		case "enter":
			f.Close()
			return f.Input.Value(), true, false, nil
		}
	}
	var cmd tea.Cmd
	f.Input, cmd = f.Input.Update(msg)
	return f.Input.Value(), false, false, cmd
}

func (f *FilterBar) View(matched, total, width int, th *theme.Theme) string {
	styles := f.Input.Styles()
	styles.Focused.Prompt = th.FilterPrompt
	styles.Focused.Text = lipgloss.NewStyle().Foreground(th.Palette.Text)
	styles.Focused.Placeholder = lipgloss.NewStyle().Foreground(th.Palette.TextDim)
	f.Input.SetStyles(styles)
	f.Input.SetWidth(max(16, width-36))

	count := th.FilterMatch.Render(fmt.Sprintf("%d / %d matches", matched, total))
	hint := th.DimText.Render("Enter lock · Esc clear")
	return fmt.Sprintf(" %s   %s  %s", f.Input.View(), count, hint)
}
