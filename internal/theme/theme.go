package theme

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
)

// Palette defines all semantic design tokens for a k1s theme.
type Palette struct {
	Name        string
	DisplayName string
	IsDark      bool
	ChromaStyle string

	Bg           color.Color
	BgAlt        color.Color
	Surface      color.Color
	SelectionBg  color.Color
	Border       color.Color
	BorderActive color.Color

	Text      color.Color
	TextMuted color.Color
	TextDim   color.Color

	Accent    color.Color
	AccentAlt color.Color
	AccentFg  color.Color

	Success     color.Color
	Warning     color.Color
	Error       color.Color
	Info        color.Color
	Completed   color.Color
	Terminating color.Color

	ProdBg color.Color
	ProdFg color.Color

	KeycapBg color.Color
	KeycapFg color.Color

	// Distinct container gutter colors for multi-container log streaming
	ContainerColors []color.Color
}

// Theme wraps a Palette together with precomputed Lip Gloss v2 styles.
type Theme struct {
	Palette Palette

	// Top bar
	BrandBadge     lipgloss.Style
	ContextBadge   lipgloss.Style
	ProdBadge      lipgloss.Style
	DemoBadge      lipgloss.Style
	ReadOnlyBadge  lipgloss.Style
	NamespaceBadge lipgloss.Style
	TopBarMeta     lipgloss.Style
	TopBarSep      lipgloss.Style
	BreadcrumbItem lipgloss.Style
	BreadcrumbCur  lipgloss.Style
	FavNsPill      lipgloss.Style
	FavNsActive    lipgloss.Style

	// Panels & frames
	PanelBorder       lipgloss.Style
	PanelBorderActive lipgloss.Style
	PanelTitle        lipgloss.Style
	PanelTitleMuted   lipgloss.Style

	// Table
	TableHeader    lipgloss.Style
	TableRow       lipgloss.Style
	TableRowSel    lipgloss.Style
	TableRowMarked lipgloss.Style
	SelIndicator   lipgloss.Style
	MarkIndicator  lipgloss.Style

	// Inspector & Tabs
	TabActive   lipgloss.Style
	TabInactive lipgloss.Style
	SectionHead lipgloss.Style
	KVKey       lipgloss.Style
	KVVal       lipgloss.Style
	LabelPill   lipgloss.Style

	// Footer & Keys
	FooterBar    lipgloss.Style
	Keycap       lipgloss.Style
	KeyDesc      lipgloss.Style
	FilterPrompt lipgloss.Style
	FilterMatch  lipgloss.Style

	// Overlays & Modals
	ModalBox     lipgloss.Style
	ModalTitle   lipgloss.Style
	ModalDanger  lipgloss.Style
	ModalBtn     lipgloss.Style
	ModalBtnAct  lipgloss.Style
	ModalBtnDng  lipgloss.Style
	PaletteItem  lipgloss.Style
	PaletteSel   lipgloss.Style
	PaletteHint  lipgloss.Style
	ToastOK      lipgloss.Style
	ToastErr     lipgloss.Style
	ToastInfo    lipgloss.Style
	ToastWarn    lipgloss.Style
	DimText      lipgloss.Style
	MutedText    lipgloss.Style
	BoldText     lipgloss.Style
	AccentText   lipgloss.Style
	SuccessText  lipgloss.Style
	WarningText  lipgloss.Style
	ErrorText    lipgloss.Style
	InfoText     lipgloss.Style
	SearchMatch  lipgloss.Style
	SearchActive lipgloss.Style
}

var registry = map[string]Palette{}
var themeOrder = []string{
	"catppuccin-mocha",
	"tokyo-night",
	"rose-pine",
	"dracula",
	"nord",
	"gruvbox",
	"catppuccin-latte",
}

func init() {
	register(Palette{
		Name:        "catppuccin-mocha",
		DisplayName: "Catppuccin Mocha",
		IsDark:      true,
		ChromaStyle: "catppuccin-mocha",
		Bg:          lipgloss.Color("#1e1e2e"),
		BgAlt:       lipgloss.Color("#181825"),
		Surface:     lipgloss.Color("#313244"),
		SelectionBg: lipgloss.Color("#313244"),
		Border:      lipgloss.Color("#45475a"),
		BorderActive: lipgloss.Color("#89b4fa"),
		Text:        lipgloss.Color("#cdd6f4"),
		TextMuted:   lipgloss.Color("#a6adc8"),
		TextDim:     lipgloss.Color("#6c7086"),
		Accent:      lipgloss.Color("#89b4fa"),
		AccentAlt:   lipgloss.Color("#cba6f7"),
		AccentFg:    lipgloss.Color("#11111b"),
		Success:     lipgloss.Color("#a6e3a1"),
		Warning:     lipgloss.Color("#f9e2af"),
		Error:       lipgloss.Color("#f38ba8"),
		Info:        lipgloss.Color("#89dceb"),
		Completed:   lipgloss.Color("#74c7ec"),
		Terminating: lipgloss.Color("#fab387"),
		ProdBg:      lipgloss.Color("#f38ba8"),
		ProdFg:      lipgloss.Color("#11111b"),
		KeycapBg:    lipgloss.Color("#313244"),
		KeycapFg:    lipgloss.Color("#cdd6f4"),
		ContainerColors: []color.Color{
			lipgloss.Color("#89b4fa"),
			lipgloss.Color("#cba6f7"),
			lipgloss.Color("#94e2d5"),
			lipgloss.Color("#fab387"),
			lipgloss.Color("#f5c2e7"),
			lipgloss.Color("#a6e3a1"),
		},
	})

	register(Palette{
		Name:        "tokyo-night",
		DisplayName: "Tokyo Night",
		IsDark:      true,
		ChromaStyle: "tokyonight-night",
		Bg:          lipgloss.Color("#1a1b26"),
		BgAlt:       lipgloss.Color("#16161e"),
		Surface:     lipgloss.Color("#292e42"),
		SelectionBg: lipgloss.Color("#283457"),
		Border:      lipgloss.Color("#3b4261"),
		BorderActive: lipgloss.Color("#7aa2f7"),
		Text:        lipgloss.Color("#c0caf5"),
		TextMuted:   lipgloss.Color("#9aa5ce"),
		TextDim:     lipgloss.Color("#565f89"),
		Accent:      lipgloss.Color("#7aa2f7"),
		AccentAlt:   lipgloss.Color("#bb9af7"),
		AccentFg:    lipgloss.Color("#15161e"),
		Success:     lipgloss.Color("#9ece6a"),
		Warning:     lipgloss.Color("#e0af68"),
		Error:       lipgloss.Color("#f7768e"),
		Info:        lipgloss.Color("#7dcfff"),
		Completed:   lipgloss.Color("#2ac3de"),
		Terminating: lipgloss.Color("#ff9e64"),
		ProdBg:      lipgloss.Color("#f7768e"),
		ProdFg:      lipgloss.Color("#15161e"),
		KeycapBg:    lipgloss.Color("#292e42"),
		KeycapFg:    lipgloss.Color("#c0caf5"),
		ContainerColors: []color.Color{
			lipgloss.Color("#7aa2f7"),
			lipgloss.Color("#bb9af7"),
			lipgloss.Color("#7dcfff"),
			lipgloss.Color("#ff9e64"),
			lipgloss.Color("#9ece6a"),
			lipgloss.Color("#f7768e"),
		},
	})

	register(Palette{
		Name:        "rose-pine",
		DisplayName: "Rosé Pine",
		IsDark:      true,
		ChromaStyle: "rose-pine",
		Bg:          lipgloss.Color("#191724"),
		BgAlt:       lipgloss.Color("#1f1d2e"),
		Surface:     lipgloss.Color("#26233a"),
		SelectionBg: lipgloss.Color("#2a273f"),
		Border:      lipgloss.Color("#403d52"),
		BorderActive: lipgloss.Color("#c4a7e7"),
		Text:        lipgloss.Color("#e0def4"),
		TextMuted:   lipgloss.Color("#908caa"),
		TextDim:     lipgloss.Color("#6e6a86"),
		Accent:      lipgloss.Color("#c4a7e7"),
		AccentAlt:   lipgloss.Color("#ebbcba"),
		AccentFg:    lipgloss.Color("#191724"),
		Success:     lipgloss.Color("#9ccfd8"),
		Warning:     lipgloss.Color("#f6c177"),
		Error:       lipgloss.Color("#eb6f92"),
		Info:        lipgloss.Color("#31748f"),
		Completed:   lipgloss.Color("#9ccfd8"),
		Terminating: lipgloss.Color("#f6c177"),
		ProdBg:      lipgloss.Color("#eb6f92"),
		ProdFg:      lipgloss.Color("#191724"),
		KeycapBg:    lipgloss.Color("#26233a"),
		KeycapFg:    lipgloss.Color("#e0def4"),
		ContainerColors: []color.Color{
			lipgloss.Color("#c4a7e7"),
			lipgloss.Color("#9ccfd8"),
			lipgloss.Color("#ebbcba"),
			lipgloss.Color("#f6c177"),
			lipgloss.Color("#eb6f92"),
		},
	})

	register(Palette{
		Name:        "dracula",
		DisplayName: "Dracula",
		IsDark:      true,
		ChromaStyle: "dracula",
		Bg:          lipgloss.Color("#282a36"),
		BgAlt:       lipgloss.Color("#21222c"),
		Surface:     lipgloss.Color("#44475a"),
		SelectionBg: lipgloss.Color("#44475a"),
		Border:      lipgloss.Color("#6272a4"),
		BorderActive: lipgloss.Color("#bd93f9"),
		Text:        lipgloss.Color("#f8f8f2"),
		TextMuted:   lipgloss.Color("#bfc7e5"),
		TextDim:     lipgloss.Color("#6272a4"),
		Accent:      lipgloss.Color("#bd93f9"),
		AccentAlt:   lipgloss.Color("#ff79c6"),
		AccentFg:    lipgloss.Color("#21222c"),
		Success:     lipgloss.Color("#50fa7b"),
		Warning:     lipgloss.Color("#f1fa8c"),
		Error:       lipgloss.Color("#ff5555"),
		Info:        lipgloss.Color("#8be9fd"),
		Completed:   lipgloss.Color("#8be9fd"),
		Terminating: lipgloss.Color("#ffb86c"),
		ProdBg:      lipgloss.Color("#ff5555"),
		ProdFg:      lipgloss.Color("#f8f8f2"),
		KeycapBg:    lipgloss.Color("#44475a"),
		KeycapFg:    lipgloss.Color("#f8f8f2"),
		ContainerColors: []color.Color{
			lipgloss.Color("#bd93f9"),
			lipgloss.Color("#8be9fd"),
			lipgloss.Color("#ff79c6"),
			lipgloss.Color("#50fa7b"),
			lipgloss.Color("#ffb86c"),
		},
	})

	register(Palette{
		Name:        "nord",
		DisplayName: "Nord",
		IsDark:      true,
		ChromaStyle: "nord",
		Bg:          lipgloss.Color("#2e3440"),
		BgAlt:       lipgloss.Color("#272c36"),
		Surface:     lipgloss.Color("#3b4252"),
		SelectionBg: lipgloss.Color("#434c5e"),
		Border:      lipgloss.Color("#4c566a"),
		BorderActive: lipgloss.Color("#88c0d0"),
		Text:        lipgloss.Color("#eceff4"),
		TextMuted:   lipgloss.Color("#d8dee9"),
		TextDim:     lipgloss.Color("#7b88a1"),
		Accent:      lipgloss.Color("#88c0d0"),
		AccentAlt:   lipgloss.Color("#81a1c1"),
		AccentFg:    lipgloss.Color("#2e3440"),
		Success:     lipgloss.Color("#a3be8c"),
		Warning:     lipgloss.Color("#ebcb8b"),
		Error:       lipgloss.Color("#bf616a"),
		Info:        lipgloss.Color("#88c0d0"),
		Completed:   lipgloss.Color("#8fbcbb"),
		Terminating: lipgloss.Color("#d08770"),
		ProdBg:      lipgloss.Color("#bf616a"),
		ProdFg:      lipgloss.Color("#eceff4"),
		KeycapBg:    lipgloss.Color("#3b4252"),
		KeycapFg:    lipgloss.Color("#eceff4"),
		ContainerColors: []color.Color{
			lipgloss.Color("#88c0d0"),
			lipgloss.Color("#a3be8c"),
			lipgloss.Color("#ebcb8b"),
			lipgloss.Color("#b48ead"),
			lipgloss.Color("#d08770"),
		},
	})

	register(Palette{
		Name:        "gruvbox",
		DisplayName: "Gruvbox Dark",
		IsDark:      true,
		ChromaStyle: "gruvbox",
		Bg:          lipgloss.Color("#282828"),
		BgAlt:       lipgloss.Color("#1d2021"),
		Surface:     lipgloss.Color("#3c3836"),
		SelectionBg: lipgloss.Color("#504945"),
		Border:      lipgloss.Color("#665c54"),
		BorderActive: lipgloss.Color("#fabd2f"),
		Text:        lipgloss.Color("#ebdbb2"),
		TextMuted:   lipgloss.Color("#d5c4a1"),
		TextDim:     lipgloss.Color("#928374"),
		Accent:      lipgloss.Color("#fabd2f"),
		AccentAlt:   lipgloss.Color("#fe8019"),
		AccentFg:    lipgloss.Color("#1d2021"),
		Success:     lipgloss.Color("#b8bb26"),
		Warning:     lipgloss.Color("#fabd2f"),
		Error:       lipgloss.Color("#fb4934"),
		Info:        lipgloss.Color("#83a598"),
		Completed:   lipgloss.Color("#8ec07c"),
		Terminating: lipgloss.Color("#fe8019"),
		ProdBg:      lipgloss.Color("#fb4934"),
		ProdFg:      lipgloss.Color("#1d2021"),
		KeycapBg:    lipgloss.Color("#3c3836"),
		KeycapFg:    lipgloss.Color("#ebdbb2"),
		ContainerColors: []color.Color{
			lipgloss.Color("#83a598"),
			lipgloss.Color("#b8bb26"),
			lipgloss.Color("#fabd2f"),
			lipgloss.Color("#d3869b"),
			lipgloss.Color("#fe8019"),
		},
	})

	register(Palette{
		Name:        "catppuccin-latte",
		DisplayName: "Catppuccin Latte (Light)",
		IsDark:      false,
		ChromaStyle: "catppuccin-latte",
		Bg:          lipgloss.Color("#eff1f5"),
		BgAlt:       lipgloss.Color("#e6e9ef"),
		Surface:     lipgloss.Color("#ccd0da"),
		SelectionBg: lipgloss.Color("#dce0e8"),
		Border:      lipgloss.Color("#bcc0cc"),
		BorderActive: lipgloss.Color("#1e66f5"),
		Text:        lipgloss.Color("#4c4f69"),
		TextMuted:   lipgloss.Color("#6c6f85"),
		TextDim:     lipgloss.Color("#8c8fa1"),
		Accent:      lipgloss.Color("#1e66f5"),
		AccentAlt:   lipgloss.Color("#8839ef"),
		AccentFg:    lipgloss.Color("#eff1f5"),
		Success:     lipgloss.Color("#40a02b"),
		Warning:     lipgloss.Color("#df8e1d"),
		Error:       lipgloss.Color("#d20f39"),
		Info:        lipgloss.Color("#04a5e5"),
		Completed:   lipgloss.Color("#179299"),
		Terminating: lipgloss.Color("#fe640b"),
		ProdBg:      lipgloss.Color("#d20f39"),
		ProdFg:      lipgloss.Color("#eff1f5"),
		KeycapBg:    lipgloss.Color("#ccd0da"),
		KeycapFg:    lipgloss.Color("#4c4f69"),
		ContainerColors: []color.Color{
			lipgloss.Color("#1e66f5"),
			lipgloss.Color("#8839ef"),
			lipgloss.Color("#179299"),
			lipgloss.Color("#fe640b"),
			lipgloss.Color("#40a02b"),
		},
	})
}

func register(p Palette) {
	registry[p.Name] = p
}

// Names returns all built-in theme identifiers in display order.
func Names() []string {
	return append([]string(nil), themeOrder...)
}

// All returns metadata for every built-in theme.
func All() []Palette {
	out := make([]Palette, 0, len(themeOrder))
	for _, n := range themeOrder {
		out = append(out, registry[n])
	}
	return out
}

// ByName returns a compiled Theme by name, falling back to catppuccin-mocha.
func ByName(name string) *Theme {
	key := strings.ToLower(strings.TrimSpace(name))
	if p, ok := registry[key]; ok {
		return New(p)
	}
	return New(registry["catppuccin-mocha"])
}

// Auto selects Catppuccin Mocha for dark terminals or Catppuccin Latte for light terminals.
func Auto(isDark bool) *Theme {
	if !isDark {
		return ByName("catppuccin-latte")
	}
	return ByName("catppuccin-mocha")
}

// New compiles Lip Gloss styles for a Palette.
func New(p Palette) *Theme {
	t := &Theme{Palette: p}

	t.BrandBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.Accent).
		Padding(0, 1)

	t.ContextBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Text).
		Background(p.Surface).
		Padding(0, 1)

	t.ProdBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.ProdFg).
		Background(p.ProdBg).
		Padding(0, 1)

	t.DemoBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.AccentAlt).
		Padding(0, 1)

	t.ReadOnlyBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.Warning).
		Padding(0, 1)

	t.NamespaceBadge = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Accent).
		Background(p.Surface).
		Padding(0, 1)

	t.TopBarMeta = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.TopBarSep = lipgloss.NewStyle().
		Foreground(p.Border)

	t.BreadcrumbItem = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.BreadcrumbCur = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Accent)

	t.FavNsPill = lipgloss.NewStyle().
		Foreground(p.TextMuted).
		Padding(0, 1)

	t.FavNsActive = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.Accent).
		Padding(0, 1)

	t.PanelBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Border)

	t.PanelBorderActive = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.BorderActive)

	t.PanelTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Accent)

	t.PanelTitleMuted = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.TableHeader = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.TextMuted)

	t.TableRow = lipgloss.NewStyle().
		Foreground(p.Text)

	t.TableRowSel = lipgloss.NewStyle().
		Foreground(p.Text).
		Background(p.SelectionBg).
		Bold(true)

	t.TableRowMarked = lipgloss.NewStyle().
		Foreground(p.AccentAlt).
		Bold(true)

	t.SelIndicator = lipgloss.NewStyle().
		Foreground(p.Accent).
		Bold(true)

	t.MarkIndicator = lipgloss.NewStyle().
		Foreground(p.AccentAlt).
		Bold(true)

	t.TabActive = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.Accent).
		Padding(0, 1)

	t.TabInactive = lipgloss.NewStyle().
		Foreground(p.TextMuted).
		Padding(0, 1)

	t.SectionHead = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentAlt)

	t.KVKey = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.KVVal = lipgloss.NewStyle().
		Foreground(p.Text)

	t.LabelPill = lipgloss.NewStyle().
		Foreground(p.Info).
		Background(p.Surface).
		Padding(0, 1)

	t.FooterBar = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.Keycap = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.KeycapFg).
		Background(p.KeycapBg).
		Padding(0, 1)

	t.KeyDesc = lipgloss.NewStyle().
		Foreground(p.TextMuted)

	t.FilterPrompt = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Accent)

	t.FilterMatch = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Warning)

	t.ModalBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.BorderActive).
		Background(p.BgAlt).
		Foreground(p.Text).
		Padding(1, 2)

	t.ModalDanger = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Error).
		Background(p.BgAlt).
		Foreground(p.Text).
		Padding(1, 2)

	t.ModalTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Accent)

	t.ModalBtn = lipgloss.NewStyle().
		Foreground(p.TextMuted).
		Background(p.Surface).
		Padding(0, 2)

	t.ModalBtnAct = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.AccentFg).
		Background(p.Accent).
		Padding(0, 2)

	t.ModalBtnDng = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.ProdFg).
		Background(p.Error).
		Padding(0, 2)

	t.PaletteItem = lipgloss.NewStyle().
		Foreground(p.Text).
		Background(p.BgAlt)

	t.PaletteSel = lipgloss.NewStyle().
		Bold(true).
		Foreground(p.Text).
		Background(p.SelectionBg)

	t.PaletteHint = lipgloss.NewStyle().
		Foreground(p.TextDim).
		Background(p.BgAlt)

	t.ToastOK = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Success).
		Background(p.BgAlt).
		Foreground(p.Success).
		Padding(0, 1)

	t.ToastErr = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Error).
		Background(p.BgAlt).
		Foreground(p.Error).
		Padding(0, 1)

	t.ToastInfo = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Info).
		Background(p.BgAlt).
		Foreground(p.Info).
		Padding(0, 1)

	t.ToastWarn = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Warning).
		Background(p.BgAlt).
		Foreground(p.Warning).
		Padding(0, 1)

	t.DimText = lipgloss.NewStyle().Foreground(p.TextDim)
	t.MutedText = lipgloss.NewStyle().Foreground(p.TextMuted)
	t.BoldText = lipgloss.NewStyle().Bold(true).Foreground(p.Text)
	t.AccentText = lipgloss.NewStyle().Foreground(p.Accent)
	t.SuccessText = lipgloss.NewStyle().Foreground(p.Success)
	t.WarningText = lipgloss.NewStyle().Foreground(p.Warning)
	t.ErrorText = lipgloss.NewStyle().Foreground(p.Error)
	t.InfoText = lipgloss.NewStyle().Foreground(p.Info)

	t.SearchMatch = lipgloss.NewStyle().
		Background(p.Surface).
		Foreground(p.Warning).
		Bold(true)

	t.SearchActive = lipgloss.NewStyle().
		Background(p.Warning).
		Foreground(p.AccentFg).
		Bold(true)

	return t
}

// StatusIconAndColor returns the semantic icon and foreground color for a status level.
func (t *Theme) StatusIconAndColor(level k8s.StatusLevel) (string, color.Color) {
	switch level {
	case k8s.StatusOK:
		return "●", t.Palette.Success
	case k8s.StatusPending:
		return "◐", t.Palette.Warning
	case k8s.StatusWarning:
		return "▲", t.Palette.Warning
	case k8s.StatusError:
		return "✖", t.Palette.Error
	case k8s.StatusCompleted:
		return "✓", t.Palette.Completed
	case k8s.StatusTerminating:
		return "⊘", t.Palette.Terminating
	default:
		return "○", t.Palette.TextMuted
	}
}

// RenderStatus formats a status value with a crisp semantic icon and color.
func (t *Theme) RenderStatus(level k8s.StatusLevel, text string, selected bool) string {
	icon, fg := t.StatusIconAndColor(level)
	st := lipgloss.NewStyle().Foreground(fg)
	if selected {
		st = st.Background(t.Palette.SelectionBg).Bold(true)
	}
	if text == "" {
		return st.Render(icon)
	}
	return st.Render(icon + " " + text)
}

// RenderGauge renders a compact Unicode progress bar with threshold coloring.
func (t *Theme) RenderGauge(label string, percent float64, width int) string {
	if percent < 0 {
		return t.DimText.Render(label + " n/a")
	}
	if percent > 100 {
		percent = 100
	}
	filled := int((percent / 100.0) * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}

	barColor := t.Palette.Success
	switch {
	case percent >= 85:
		barColor = t.Palette.Error
	case percent >= 65:
		barColor = t.Palette.Warning
	}

	filledStr := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("█", filled))
	emptyStr := lipgloss.NewStyle().Foreground(t.Palette.Border).Render(strings.Repeat("░", width-filled))
	pctStr := lipgloss.NewStyle().Foreground(barColor).Bold(percent >= 85).Render(fmt.Sprintf("%2.0f%%", percent))
	return fmt.Sprintf("%s %s%s %s", t.MutedText.Render(label), filledStr, emptyStr, pctStr)
}

// ContainerColor returns a deterministic accent color for a container name.
func (t *Theme) ContainerColor(idx int) color.Color {
	cols := t.Palette.ContainerColors
	if len(cols) == 0 {
		return t.Palette.Accent
	}
	return cols[idx%len(cols)]
}
