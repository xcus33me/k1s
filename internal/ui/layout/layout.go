package layout

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

// KeyHint represents one keybinding pill rendered in the bottom footer.
type KeyHint struct {
	Key  string
	Desc string
}

// TopBarState carries all live data rendered in the k1s header.
type TopBarState struct {
	Info          k8s.ClusterInfo
	Namespace     string
	IsProd        bool
	Compact       bool
	Breadcrumbs   []string
	FavoriteNs    []string
	ActivePFCount int
	WatchPulsing  bool
}

// RenderTopBar draws the sleek 2-row (or 1-row Zen Mode) top chrome.
func RenderTopBar(st TopBarState, width int, th *theme.Theme) string {
	if width < 20 {
		width = 20
	}

	// Row 1: Brand + Context + Namespace + Flags + Gauges + Live dot
	brand := th.BrandBadge.Render("k1s")

	ctxLabel := st.Info.Context
	if ctxLabel == "" {
		ctxLabel = "disconnected"
	}
	var ctxBadge string
	if st.IsProd {
		ctxBadge = th.ProdBadge.Render("▲ " + ctxLabel)
	} else {
		ctxBadge = th.ContextBadge.Render("◈ " + ctxLabel)
	}

	nsName := st.Namespace
	if nsName == "" || nsName == "all" {
		nsName = "all"
	}
	nsBadge := th.NamespaceBadge.Render("ns:" + nsName)

	sep := th.TopBarSep.Render(" │ ")

	leftParts := []string{brand, ctxBadge, nsBadge}
	if st.Info.IsDemo {
		leftParts = append(leftParts, th.DemoBadge.Render("DEMO"))
	}
	if st.Info.ReadOnly {
		leftParts = append(leftParts, th.ReadOnlyBadge.Render("RO"))
	}
	if st.ActivePFCount > 0 {
		pfBadge := lipgloss.NewStyle().
			Bold(true).
			Foreground(th.Palette.AccentFg).
			Background(th.Palette.Info).
			Padding(0, 1).
			Render(fmt.Sprintf("⇄ %d PF", st.ActivePFCount))
		leftParts = append(leftParts, pfBadge)
	}
	if st.Info.K8sVersion != "" && width >= 95 {
		leftParts = append(leftParts, th.TopBarMeta.Render(st.Info.K8sVersion))
	}

	leftRow1 := strings.Join(leftParts, " ")

	// Right side of Row 1: Gauges + live status
	var rightParts []string
	if width >= 115 && (st.Info.CPUPercent >= 0 || st.Info.MEMPercent >= 0) {
		barW := 6
		if width >= 145 {
			barW = 8
		}
		rightParts = append(rightParts,
			th.RenderGauge("CPU", st.Info.CPUPercent, barW),
			th.RenderGauge("MEM", st.Info.MEMPercent, barW),
		)
	} else if width >= 88 && st.Info.PodsTotal > 0 {
		rightParts = append(rightParts, th.TopBarMeta.Render(
			fmt.Sprintf("pods %d/%d", st.Info.PodsRunning, st.Info.PodsTotal),
		))
	}

	var statusDot string
	if !st.Info.Connected {
		statusDot = th.ErrorText.Render("✖ offline")
	} else if st.WatchPulsing {
		statusDot = th.InfoText.Render("◉ sync")
	} else {
		statusDot = th.SuccessText.Render("● live")
	}
	rightParts = append(rightParts, statusDot)
	rightRow1 := strings.Join(rightParts, sep)

	row1 := joinLeftRight(leftRow1, rightRow1, width)
	if st.Compact {
		return row1
	}

	// Row 2: Breadcrumbs on left, favorite namespace quick-pills on right
	var crumbs []string
	for i, c := range st.Breadcrumbs {
		if i == len(st.Breadcrumbs)-1 {
			crumbs = append(crumbs, th.BreadcrumbCur.Render(c))
		} else {
			crumbs = append(crumbs, th.BreadcrumbItem.Render(c))
		}
	}
	crumbSep := th.TopBarSep.Render(" › ")
	leftRow2 := " " + strings.Join(crumbs, crumbSep)

	var favPills []string
	if width >= 90 {
		allLabel := "[0] all"
		if nsName == "all" {
			favPills = append(favPills, th.FavNsActive.Render(allLabel))
		} else {
			favPills = append(favPills, th.FavNsPill.Render(allLabel))
		}
		maxFavs := 4
		if width >= 135 {
			maxFavs = 6
		}
		for i, fn := range st.FavoriteNs {
			if i >= maxFavs {
				break
			}
			label := fmt.Sprintf("[%d] %s", i+1, truncatePlain(fn, 14))
			if fn == nsName {
				favPills = append(favPills, th.FavNsActive.Render(label))
			} else {
				favPills = append(favPills, th.FavNsPill.Render(label))
			}
		}
	}
	rightRow2 := strings.Join(favPills, " ")
	row2 := joinLeftRight(leftRow2, rightRow2, width)

	return row1 + "\n" + row2
}

// RenderFooter renders the 1-line contextual keycap bar + right status/clock.
func RenderFooter(hints []KeyHint, rightText string, width int, th *theme.Theme) string {
	if width < 20 {
		width = 20
	}
	if rightText == "" {
		rightText = th.DimText.Render(time.Now().Format("15:04:05"))
	}
	rightW := lipgloss.Width(rightText) + 1
	avail := width - rightW - 2

	sepStr := th.TopBarSep.Render(" · ")
	sepW := lipgloss.Width(sepStr)

	var rendered []string
	used := 1
	for _, h := range hints {
		part := th.Keycap.Render(h.Key) + " " + th.KeyDesc.Render(h.Desc)
		pw := lipgloss.Width(part)
		add := pw
		if len(rendered) > 0 {
			add += sepW
		}
		if used+add > avail && len(rendered) > 0 {
			break
		}
		rendered = append(rendered, part)
		used += add
	}
	left := " " + strings.Join(rendered, sepStr)
	return joinLeftRight(left, rightText+" ", width)
}

// RenderPanel wraps body inside a rounded border with titles embedded directly into the top/bottom border lines.
func RenderPanel(topLeft, topRight, bottomLeft, bottomRight, body string, width, height int, active bool, th *theme.Theme) string {
	if width < 6 {
		width = 6
	}
	if height < 3 {
		height = 3
	}

	bColor := th.Palette.Border
	if active {
		bColor = th.Palette.BorderActive
	}
	bStyle := lipgloss.NewStyle().Foreground(bColor)

	innerW := width - 2
	innerH := height - 2

	topBorder := buildBorderLine("╭", "─", "╮", topLeft, topRight, innerW, bStyle)
	bottomBorder := buildBorderLine("╰", "─", "╯", bottomLeft, bottomRight, innerW, bStyle)

	rawLines := strings.Split(body, "\n")
	lines := make([]string, 0, height)
	lines = append(lines, topBorder)

	vert := bStyle.Render("│")
	for i := 0; i < innerH; i++ {
		var line string
		if i < len(rawLines) {
			line = rawLines[i]
		}
		line = padOrTruncate(line, innerW)
		lines = append(lines, vert+line+vert)
	}
	lines = append(lines, bottomBorder)
	return strings.Join(lines, "\n")
}

func buildBorderLine(leftCorner, fill, rightCorner, leftTitle, rightTitle string, innerW int, bStyle lipgloss.Style) string {
	var leftSeg, rightSeg string
	if leftTitle != "" {
		leftSeg = bStyle.Render(fill) + " " + leftTitle + " "
	}
	if rightTitle != "" {
		rightSeg = " " + rightTitle + " " + bStyle.Render(fill)
	}
	lw := lipgloss.Width(leftSeg)
	rw := lipgloss.Width(rightSeg)

	if lw+rw > innerW {
		// Drop right title if tight, truncate left if needed.
		rightSeg = ""
		rw = 0
		if lw > innerW {
			leftSeg = ansi.Truncate(leftSeg, innerW, "…")
			lw = lipgloss.Width(leftSeg)
		}
	}
	mid := innerW - lw - rw
	if mid < 0 {
		mid = 0
	}
	return bStyle.Render(leftCorner) + leftSeg + bStyle.Render(strings.Repeat(fill, mid)) + rightSeg + bStyle.Render(rightCorner)
}

// OverlayPosition specifies where a floating layer is anchored.
type OverlayPosition int

const (
	OverlayCenter OverlayPosition = iota
	OverlayTopCenter
	OverlayBottomRight
)

// ComposeLayers uses Lip Gloss v2's Compositor to float overlay layers above a base screen.
func ComposeLayers(base string, screenW, screenH int, overlays ...OverlaySpec) string {
	if len(overlays) == 0 {
		return base
	}
	layers := make([]*lipgloss.Layer, 0, len(overlays)+1)
	layers = append(layers, lipgloss.NewLayer(base).X(0).Y(0).Z(0))

	for i, ov := range overlays {
		if ov.Content == "" {
			continue
		}
		ow := lipgloss.Width(ov.Content)
		oh := lipgloss.Height(ov.Content)
		var x, y int
		switch ov.Position {
		case OverlayCenter:
			x = (screenW - ow) / 2
			y = (screenH - oh) / 2
		case OverlayTopCenter:
			x = (screenW - ow) / 2
			y = 2
			if y+oh > screenH-1 {
				y = max(0, (screenH-oh)/2)
			}
		case OverlayBottomRight:
			x = screenW - ow - 2
			y = screenH - oh - 2
		}
		if x < 0 {
			x = 0
		}
		if y < 0 {
			y = 0
		}
		layers = append(layers, lipgloss.NewLayer(ov.Content).X(x).Y(y).Z(i+1))
	}

	comp := lipgloss.NewCompositor(layers...)
	return comp.Render()
}

// OverlaySpec describes one floating UI layer.
type OverlaySpec struct {
	Content  string
	Position OverlayPosition
}

// PadOrTruncate fits a potentially ANSI-styled string to an exact visible column width.
func PadOrTruncate(s string, width int) string {
	return padOrTruncate(s, width)
}

func padOrTruncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "…")
		w = lipgloss.Width(s)
	}
	if w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

func joinLeftRight(left, right string, width int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	if lw+rw+1 > width {
		avail := width - rw - 1
		if avail < 0 {
			return ansi.Truncate(left, width, "…")
		}
		left = ansi.Truncate(left, avail, "…")
		lw = lipgloss.Width(left)
	}
	gap := width - lw - rw
	if gap < 0 {
		gap = 0
	}
	return left + strings.Repeat(" ", gap) + right
}

func truncatePlain(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(r[:maxLen-1]) + "…"
}
