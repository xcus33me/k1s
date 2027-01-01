package components

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

// SortDir indicates ascending or descending column sort.
type SortDir int

const (
	SortAsc SortDir = iota
	SortDesc
)

// ResourceTable is a high-performance virtualized Kubernetes table with semantic status badges,
// responsive column priority, sorting, filtering, and multi-select.
type ResourceTable struct {
	Data          k8s.TableData
	Filtered      []k8s.Row
	Cursor        int
	Offset        int
	SelectedUIDs  map[string]bool
	SortKey       string
	SortDir       SortDir
	FilterQuery   string
	UnhealthyOnly bool
	Wide          bool
	Width         int
	Height        int
}

// NewResourceTable constructs an empty ResourceTable with sane defaults.
func NewResourceTable() *ResourceTable {
	return &ResourceTable{
		SelectedUIDs: make(map[string]bool),
		SortKey:      "name",
		SortDir:      SortAsc,
	}
}

// SetData updates rows while preserving cursor stability by UID/Name whenever possible.
func (t *ResourceTable) SetData(data k8s.TableData) {
	var prevUID string
	if sel := t.SelectedRow(); sel != nil {
		prevUID = sel.UID
	}
	t.Data = data
	t.recompute()

	if prevUID != "" {
		for i, r := range t.Filtered {
			if r.UID == prevUID {
				t.Cursor = i
				t.ensureVisible()
				return
			}
		}
	}
	t.clampCursor()
}

// SetFilter applies a live filter expression (substring, fuzzy, /regex, !invert).
func (t *ResourceTable) SetFilter(query string) {
	t.FilterQuery = strings.TrimSpace(query)
	t.recompute()
	t.clampCursor()
}

// ToggleUnhealthy switches the Ctrl-z unhealthy-only filter.
func (t *ResourceTable) ToggleUnhealthy() bool {
	t.UnhealthyOnly = !t.UnhealthyOnly
	t.recompute()
	t.clampCursor()
	return t.UnhealthyOnly
}

// ToggleWide switches Ctrl-w wide columns.
func (t *ResourceTable) ToggleWide() bool {
	t.Wide = !t.Wide
	return t.Wide
}

// SetSort changes or toggles the sort column.
func (t *ResourceTable) SetSort(key string) {
	if t.SortKey == key {
		if t.SortDir == SortAsc {
			t.SortDir = SortDesc
		} else {
			t.SortDir = SortAsc
		}
	} else {
		t.SortKey = key
		if key == "restarts" || key == "cpu" || key == "mem" || key == "age" {
			t.SortDir = SortDesc
		} else {
			t.SortDir = SortAsc
		}
	}
	t.recompute()
	t.clampCursor()
}

// SortLabel returns a compact label like "NAME ▲" or "CPU ▼".
func (t *ResourceTable) SortLabel() string {
	arrow := "▲"
	if t.SortDir == SortDesc {
		arrow = "▼"
	}
	return strings.ToUpper(t.SortKey) + " " + arrow
}

// Move moves the cursor by delta lines.
func (t *ResourceTable) Move(delta int) {
	if len(t.Filtered) == 0 {
		t.Cursor = 0
		t.Offset = 0
		return
	}
	t.Cursor += delta
	t.clampCursor()
}

// GotoTop moves to the first row.
func (t *ResourceTable) GotoTop() {
	t.Cursor = 0
	t.Offset = 0
}

// GotoBottom moves to the last row.
func (t *ResourceTable) GotoBottom() {
	if len(t.Filtered) == 0 {
		return
	}
	t.Cursor = len(t.Filtered) - 1
	t.ensureVisible()
}

// ClickRow selects the row at visible row index (0-based relative to first data row).
func (t *ResourceTable) ClickRow(visRow int) bool {
	idx := t.Offset + visRow
	if idx < 0 || idx >= len(t.Filtered) {
		return false
	}
	t.Cursor = idx
	t.ensureVisible()
	return true
}

// ToggleMark toggles multi-selection on the current row and advances cursor.
func (t *ResourceTable) ToggleMark() {
	row := t.SelectedRow()
	if row == nil {
		return
	}
	if t.SelectedUIDs[row.UID] {
		delete(t.SelectedUIDs, row.UID)
	} else {
		t.SelectedUIDs[row.UID] = true
	}
	t.Move(1)
}

// ClearMarks clears all multi-selected rows.
func (t *ResourceTable) ClearMarks() {
	clear(t.SelectedUIDs)
}

// MarkedCount returns how many rows are currently marked via Space.
func (t *ResourceTable) MarkedCount() int {
	return len(t.SelectedUIDs)
}

// MarkedOrCurrent returns all marked rows, or the single highlighted row if none are marked.
func (t *ResourceTable) MarkedOrCurrent() []k8s.Row {
	if len(t.SelectedUIDs) > 0 {
		var out []k8s.Row
		for _, r := range t.Filtered {
			if t.SelectedUIDs[r.UID] {
				out = append(out, r)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if cur := t.SelectedRow(); cur != nil {
		return []k8s.Row{*cur}
	}
	return nil
}

// SelectedRow returns the currently highlighted row, or nil if empty.
func (t *ResourceTable) SelectedRow() *k8s.Row {
	if t.Cursor < 0 || t.Cursor >= len(t.Filtered) {
		return nil
	}
	return &t.Filtered[t.Cursor]
}

func (t *ResourceTable) bodyHeight() int {
	// 1 header row + 1 divider line
	h := t.Height - 2
	if h < 1 {
		return 1
	}
	return h
}

func (t *ResourceTable) clampCursor() {
	if len(t.Filtered) == 0 {
		t.Cursor = 0
		t.Offset = 0
		return
	}
	if t.Cursor < 0 {
		t.Cursor = 0
	}
	if t.Cursor >= len(t.Filtered) {
		t.Cursor = len(t.Filtered) - 1
	}
	t.ensureVisible()
}

func (t *ResourceTable) ensureVisible() {
	bh := t.bodyHeight()
	if t.Cursor < t.Offset {
		t.Offset = t.Cursor
	}
	if t.Cursor >= t.Offset+bh {
		t.Offset = t.Cursor - bh + 1
	}
	maxOff := max(0, len(t.Filtered)-bh)
	if t.Offset > maxOff {
		t.Offset = maxOff
	}
	if t.Offset < 0 {
		t.Offset = 0
	}
}

func (t *ResourceTable) recompute() {
	rows := make([]k8s.Row, 0, len(t.Data.Rows))
	q := t.FilterQuery
	invert := false
	if strings.HasPrefix(q, "!") && len(q) > 1 {
		invert = true
		q = q[1:]
	}

	var re *regexp.Regexp
	if strings.HasPrefix(q, "/") && len(q) > 1 {
		re, _ = regexp.Compile("(?i)" + strings.TrimSuffix(q[1:], "/"))
	}
	lowerQ := strings.ToLower(q)

	for _, r := range t.Data.Rows {
		if t.UnhealthyOnly {
			if r.Status == k8s.StatusOK || r.Status == k8s.StatusCompleted {
				continue
			}
		}
		if q != "" {
			matched := rowMatches(r, lowerQ, re)
			if invert {
				matched = !matched
			}
			if !matched {
				continue
			}
		}
		rows = append(rows, r)
	}

	key := t.SortKey
	desc := t.SortDir == SortDesc
	slices.SortStableFunc(rows, func(a, b k8s.Row) int {
		res := compareRows(a, b, key)
		if res == 0 {
			res = strings.Compare(a.Name, b.Name)
		}
		if desc {
			return -res
		}
		return res
	})
	t.Filtered = rows
}

func rowMatches(r k8s.Row, lowerQ string, re *regexp.Regexp) bool {
	if re != nil {
		if re.MatchString(r.Name) || re.MatchString(r.Namespace) || re.MatchString(r.StatusText) {
			return true
		}
		for _, c := range r.Cells {
			if re.MatchString(c) {
				return true
			}
		}
		return false
	}
	if strings.Contains(strings.ToLower(r.Name), lowerQ) ||
		strings.Contains(strings.ToLower(r.Namespace), lowerQ) ||
		strings.Contains(strings.ToLower(r.StatusText), lowerQ) {
		return true
	}
	for _, c := range r.Cells {
		if strings.Contains(strings.ToLower(c), lowerQ) {
			return true
		}
	}
	for k, v := range r.Labels {
		if strings.Contains(strings.ToLower(k+"="+v), lowerQ) {
			return true
		}
	}
	// Fuzzy fallback on Name
	return fuzzyMatch(strings.ToLower(r.Name), lowerQ)
}

func fuzzyMatch(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	hi := 0
	for _, nr := range needle {
		found := false
		for hi < len(haystack) {
			if rune(haystack[hi]) == nr {
				hi++
				found = true
				break
			}
			hi++
		}
		if !found {
			return false
		}
	}
	return true
}

func compareRows(a, b k8s.Row, key string) int {
	va, oka := a.SortValues[key]
	vb, okb := b.SortValues[key]
	if oka && okb {
		switch av := va.(type) {
		case int64:
			if bv, ok := vb.(int64); ok {
				return cmp.Compare(av, bv)
			}
		case float64:
			if bv, ok := vb.(float64); ok {
				return cmp.Compare(av, bv)
			}
		case string:
			if bv, ok := vb.(string); ok {
				return strings.Compare(strings.ToLower(av), strings.ToLower(bv))
			}
		}
	}
	if key == "age" {
		return cmp.Compare(int64(a.Age), int64(b.Age))
	}
	return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
}

type visibleCol struct {
	idx   int
	def   k8s.ColumnDef
	width int
}

func (t *ResourceTable) computeColumns(availW int) []visibleCol {
	cols := t.Data.Columns
	if len(cols) == 0 {
		return nil
	}
	// Reserve 3 chars for left gutter (" ▎ " or " ◆ ") + 1 char right breathing margin
	contentW := availW - 4
	if contentW < 10 {
		contentW = 10
	}

	// Select columns by priority & Wide flag
	maxPrio := 3
	if contentW < 85 {
		maxPrio = 1
	} else if contentW < 115 {
		maxPrio = 2
	}

	var vis []visibleCol
	for i, c := range cols {
		if c.WideOnly && !t.Wide {
			continue
		}
		if !t.Wide && c.Priority > maxPrio {
			continue
		}
		w := max(c.MinWidth, len(c.Name))
		if c.IsStatus {
			w = max(w, 14) // accommodate icon + space + status
		}
		vis = append(vis, visibleCol{idx: i, def: c, width: w})
	}
	if len(vis) == 0 {
		vis = append(vis, visibleCol{idx: 0, def: cols[0], width: contentW})
	}

	// Drop lowest priority columns if total minimum exceeds contentW
	gapTotal := func(n int) int {
		if n <= 1 {
			return 0
		}
		return (n - 1) * 2
	}
	sumW := func(vs []visibleCol) int {
		s := gapTotal(len(vs))
		for _, v := range vs {
			s += v.width
		}
		return s
	}

	for len(vis) > 2 && sumW(vis) > contentW {
		// Drop the rightmost column with highest priority number (>1)
		dropIdx := -1
		worstPrio := 1
		for i := len(vis) - 1; i >= 0; i-- {
			if vis[i].def.Priority > worstPrio {
				worstPrio = vis[i].def.Priority
				dropIdx = i
			}
		}
		if dropIdx == -1 {
			break
		}
		vis = append(vis[:dropIdx], vis[dropIdx+1:]...)
	}

	// Adjust widths to fit contentW nicely (expand flexible text columns like NAME/MESSAGE/IMAGE)
	total := sumW(vis)
	if total < contentW {
		extra := contentW - total
		var flexIdx []int
		for i, v := range vis {
			if !v.def.RightAlign && !v.def.IsStatus {
				flexIdx = append(flexIdx, i)
			}
		}
		if len(flexIdx) == 0 {
			flexIdx = []int{0}
		}
		// Give 60% of slack to first flexible column (typically NAME) or MESSAGE
		for i, fi := range flexIdx {
			share := extra / len(flexIdx)
			if i == 0 {
				share += extra % len(flexIdx)
			}
			vis[fi].width += share
		}
	} else if total > contentW {
		// Shrink widest non-status columns proportionally
		excess := total - contentW
		for excess > 0 {
			widest := 0
			for i := 1; i < len(vis); i++ {
				if vis[i].width > vis[widest].width {
					widest = i
				}
			}
			if vis[widest].width <= 5 {
				break
			}
			vis[widest].width--
			excess--
		}
	}

	return vis
}

// View renders the table body (without outer border, ready to embed inside layout.RenderPanel).
func (t *ResourceTable) View(th *theme.Theme) string {
	if t.Width <= 0 || t.Height <= 0 {
		return ""
	}
	vis := t.computeColumns(t.Width)
	if len(vis) == 0 {
		return th.MutedText.Render("  Loading resources...")
	}

	// 1. Header row
	var hCells []string
	for _, vc := range vis {
		label := vc.def.Name
		if vc.def.SortKey != "" && vc.def.SortKey == t.SortKey {
			if t.SortDir == SortAsc {
				label += " ▲"
			} else {
				label += " ▼"
			}
		}
		hCells = append(hCells, alignPlain(label, vc.width, vc.def.RightAlign))
	}
	headerLine := th.TableHeader.Render("   " + strings.Join(hCells, "  "))

	// 2. Subtle hairline divider
	divLine := lipgloss.NewStyle().Foreground(th.Palette.Border).Render(strings.Repeat("─", t.Width))

	lines := []string{headerLine, divLine}

	// 3. Empty state
	bh := t.bodyHeight()
	if len(t.Filtered) == 0 {
		msg := "  No resources found"
		if t.FilterQuery != "" {
			msg = fmt.Sprintf("  No resources matching %q (press Esc to clear filter)", t.FilterQuery)
		} else if t.UnhealthyOnly {
			msg = "  ✓ All resources are healthy! (press Ctrl-z to show all)"
		}
		lines = append(lines, "")
		lines = append(lines, th.MutedText.Render(msg))
		return strings.Join(lines, "\n")
	}

	// 4. Virtualized rows
	t.ensureVisible()
	end := min(len(t.Filtered), t.Offset+bh)

	for i := t.Offset; i < end; i++ {
		r := t.Filtered[i]
		isSel := i == t.Cursor
		isMarked := t.SelectedUIDs[r.UID]

		var gutter string
		switch {
		case isSel && isMarked:
			gutter = lipgloss.NewStyle().Foreground(th.Palette.AccentAlt).Background(th.Palette.SelectionBg).Bold(true).Render("▎◆ ")
		case isSel:
			gutter = lipgloss.NewStyle().Foreground(th.Palette.Accent).Background(th.Palette.SelectionBg).Bold(true).Render("▎  ")
		case isMarked:
			gutter = th.MarkIndicator.Render(" ◆ ")
		default:
			gutter = "   "
		}

		gapStr := "  "
		if isSel {
			gapStr = lipgloss.NewStyle().Background(th.Palette.SelectionBg).Render("  ")
		}

		var cellStrs []string
		for _, vc := range vis {
			raw := ""
			if vc.idx < len(r.Cells) {
				raw = r.Cells[vc.idx]
			}
			cellStrs = append(cellStrs, t.renderCell(r, vc, raw, isSel, isMarked, th))
		}

		rowStr := gutter + strings.Join(cellStrs, gapStr)
		// Pad trailing background on selected row so highlight spans full width cleanly
		if isSel {
			rem := t.Width - lipgloss.Width(rowStr)
			if rem > 0 {
				rowStr += lipgloss.NewStyle().Background(th.Palette.SelectionBg).Render(strings.Repeat(" ", rem))
			}
		}
		lines = append(lines, rowStr)
	}

	return strings.Join(lines, "\n")
}

func (t *ResourceTable) renderCell(r k8s.Row, vc visibleCol, raw string, isSel, isMarked bool, th *theme.Theme) string {
	baseSt := lipgloss.NewStyle().Foreground(th.Palette.Text)
	if isMarked {
		baseSt = baseSt.Foreground(th.Palette.AccentAlt)
	}
	if isSel {
		baseSt = baseSt.Background(th.Palette.SelectionBg).Bold(true)
	}

	// Semantic status badge column
	if vc.def.IsStatus {
		badge := th.RenderStatus(r.Status, raw, isSel)
		return fitStyled(badge, vc.width, false, isSel, th)
	}

	colUpper := strings.ToUpper(vc.def.Name)
	switch colUpper {
	case "NAMESPACE":
		st := baseSt.Foreground(th.Palette.Info)
		return st.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	case "AGE", "LAST SEEN", "UPDATED":
		st := baseSt.Foreground(th.Palette.TextMuted)
		return st.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	case "RESTARTS":
		n, err := strconv.Atoi(strings.Fields(raw)[0])
		st := baseSt.Foreground(th.Palette.TextMuted)
		if err == nil {
			if n >= 5 {
				st = baseSt.Foreground(th.Palette.Error).Bold(true)
			} else if n > 0 {
				st = baseSt.Foreground(th.Palette.Warning).Bold(true)
			}
		}
		return st.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	case "READY":
		parts := strings.Split(raw, "/")
		st := baseSt
		if len(parts) == 2 {
			a, errA := strconv.Atoi(parts[0])
			b, errB := strconv.Atoi(parts[1])
			if errA == nil && errB == nil {
				switch {
				case b == 0:
					st = baseSt.Foreground(th.Palette.TextMuted)
				case a == b:
					st = baseSt.Foreground(th.Palette.Success)
				case a == 0:
					st = baseSt.Foreground(th.Palette.Error).Bold(true)
				default:
					st = baseSt.Foreground(th.Palette.Warning).Bold(true)
				}
			}
		}
		return st.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	case "CPU", "MEM":
		st := baseSt.Foreground(th.Palette.TextMuted)
		if raw != "0m" && raw != "0B" && raw != "n/a" {
			st = baseSt.Foreground(th.Palette.Text)
		}
		return st.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	default:
		return baseSt.Render(alignPlain(raw, vc.width, vc.def.RightAlign))
	}
}

func alignPlain(s string, width int, right bool) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "…")
		w = lipgloss.Width(s)
	}
	pad := width - w
	if pad <= 0 {
		return s
	}
	if right {
		return strings.Repeat(" ", pad) + s
	}
	return s + strings.Repeat(" ", pad)
}

func fitStyled(s string, width int, right bool, isSel bool, th *theme.Theme) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "…")
		w = lipgloss.Width(s)
	}
	pad := width - w
	if pad <= 0 {
		return s
	}
	sp := strings.Repeat(" ", pad)
	if isSel {
		sp = lipgloss.NewStyle().Background(th.Palette.SelectionBg).Render(sp)
	}
	if right {
		return sp + s
	}
	return s + sp
}
