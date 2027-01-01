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

type flatTreeItem struct {
	Node     *k8s.XRayNode
	Prefix   string
	Depth    int
	HasKids  bool
	Expanded bool
}

// XRayView displays an interactive collapsible Kubernetes resource dependency tree.
type XRayView struct {
	Root      *k8s.XRayNode
	Collapsed map[string]bool
	Flat      []flatTreeItem
	Cursor    int
	Offset    int
	Width     int
	Height    int
}

func NewXRayView() *XRayView {
	return &XRayView{
		Collapsed: make(map[string]bool),
	}
}

func (x *XRayView) SetRoot(root *k8s.XRayNode) {
	x.Root = root
	x.flatten()
	if x.Cursor >= len(x.Flat) {
		x.Cursor = max(0, len(x.Flat)-1)
	}
}

func (x *XRayView) SetSize(w, h int) {
	x.Width = w
	x.Height = h
}

func (x *XRayView) SelectedNode() *k8s.XRayNode {
	if x.Cursor < 0 || x.Cursor >= len(x.Flat) {
		return nil
	}
	return x.Flat[x.Cursor].Node
}

func (x *XRayView) flatten() {
	x.Flat = nil
	if x.Root == nil {
		return
	}
	var walk func(node *k8s.XRayNode, prefix string, isLast bool, depth int)
	walk = func(node *k8s.XRayNode, prefix string, isLast bool, depth int) {
		branch := ""
		childPrefix := ""
		if depth > 0 {
			if isLast {
				branch = prefix + "╰─ "
				childPrefix = prefix + "   "
			} else {
				branch = prefix + "├─ "
				childPrefix = prefix + "│  "
			}
		}
		expanded := !x.Collapsed[node.ID]
		x.Flat = append(x.Flat, flatTreeItem{
			Node:     node,
			Prefix:   branch,
			Depth:    depth,
			HasKids:  len(node.Children) > 0,
			Expanded: expanded,
		})
		if expanded {
			for i, ch := range node.Children {
				walk(ch, childPrefix, i == len(node.Children)-1, depth+1)
			}
		}
	}
	walk(x.Root, "", true, 0)
}

func (x *XRayView) Update(msg tea.Msg) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return
	}
	switch kp.String() {
	case "j", "down":
		if x.Cursor < len(x.Flat)-1 {
			x.Cursor++
		}
	case "k", "up":
		if x.Cursor > 0 {
			x.Cursor--
		}
	case "g":
		x.Cursor = 0
		x.Offset = 0
	case "G":
		x.Cursor = max(0, len(x.Flat)-1)
	case " ", "right", "l":
		if sel := x.SelectedNode(); sel != nil && len(sel.Children) > 0 {
			if kp.String() == " " {
				x.Collapsed[sel.ID] = !x.Collapsed[sel.ID]
			} else {
				x.Collapsed[sel.ID] = false
			}
			x.flatten()
		}
	case "left", "h":
		if sel := x.SelectedNode(); sel != nil && len(sel.Children) > 0 {
			x.Collapsed[sel.ID] = true
			x.flatten()
		}
	case "c":
		// Collapse all children below root
		if x.Root != nil {
			for _, ch := range x.Root.Children {
				x.Collapsed[ch.ID] = true
			}
			x.flatten()
		}
	case "x":
		// Expand all
		clear(x.Collapsed)
		x.flatten()
	}
}

func (x *XRayView) FooterHints() []layout.KeyHint {
	return []layout.KeyHint{
		{Key: "esc", Desc: "back"},
		{Key: "space", Desc: "toggle"},
		{Key: "x/c", Desc: "expand/collapse"},
		{Key: "y", Desc: "yaml"},
		{Key: "d", Desc: "describe"},
		{Key: "L", Desc: "logs"},
		{Key: ":", Desc: "cmd"},
	}
}

func (x *XRayView) View(th *theme.Theme) string {
	innerH := max(3, x.Height-2)
	innerW := max(20, x.Width-2)

	if len(x.Flat) == 0 {
		body := "\n  " + th.MutedText.Render("◌ Building XRay dependency tree...")
		return layout.RenderPanel(th.PanelTitle.Render("XRay Tree"), "", "", "", body, x.Width, x.Height, true, th)
	}

	if x.Cursor < x.Offset {
		x.Offset = x.Cursor
	}
	if x.Cursor >= x.Offset+innerH {
		x.Offset = x.Cursor - innerH + 1
	}

	end := min(len(x.Flat), x.Offset+innerH)
	lines := make([]string, 0, innerH)
	for i := x.Offset; i < end; i++ {
		it := x.Flat[i]
		isSel := i == x.Cursor

		foldIcon := "  "
		if it.HasKids {
			if it.Expanded {
				foldIcon = "▾ "
			} else {
				foldIcon = "▸ "
			}
		}

		kindBadge := lipgloss.NewStyle().Foreground(th.Palette.AccentAlt).Render(it.Node.Kind)
		if isSel {
			kindBadge = lipgloss.NewStyle().Foreground(th.Palette.AccentAlt).Background(th.Palette.SelectionBg).Bold(true).Render(it.Node.Kind)
		}

		nameSt := lipgloss.NewStyle().Foreground(th.Palette.Text).Bold(it.Depth <= 1)
		treeSt := lipgloss.NewStyle().Foreground(th.Palette.Border)
		infoSt := lipgloss.NewStyle().Foreground(th.Palette.TextDim)
		gutter := "  "
		if isSel {
			bg := th.Palette.SelectionBg
			nameSt = nameSt.Background(bg).Bold(true)
			treeSt = treeSt.Background(bg)
			infoSt = infoSt.Background(bg)
			gutter = lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(bg).Bold(true).Render("▎ ")
		}

		sp := " "
		if isSel {
			sp = lipgloss.NewStyle().Background(th.Palette.SelectionBg).Render(" ")
		}

		line := gutter +
			treeSt.Render(it.Prefix+foldIcon) +
			kindBadge + sp +
			nameSt.Render(it.Node.Name)

		if it.Node.Status != "" {
			line += sp + sp + th.RenderStatus(it.Node.StatusLevel, it.Node.Status, isSel)
		} else {
			line += sp + th.RenderStatus(it.Node.StatusLevel, "", isSel)
		}
		if it.Node.Info != "" {
			line += sp + sp + infoSt.Render(it.Node.Info)
		}

		line = layout.PadOrTruncate(line, innerW)
		if isSel {
			// Ensure trailing bg fill
			rem := innerW - lipgloss.Width(line)
			if rem > 0 {
				line += lipgloss.NewStyle().Background(th.Palette.SelectionBg).Render(strings.Repeat(" ", rem))
			}
		}
		lines = append(lines, line)
	}

	topL := th.PanelTitle.Render("✦ XRay Dependency Tree")
	topR := th.MutedText.Render(fmt.Sprintf("%d nodes", len(x.Flat)))
	botL := th.DimText.Render("Space fold · y YAML · d describe · L pod logs")
	return layout.RenderPanel(topL, topR, botL, "", strings.Join(lines, "\n"), x.Width, x.Height, true, th)
}
