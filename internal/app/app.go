package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"k1s/internal/config"
	"k1s/internal/k8s"
	"k1s/internal/theme"
	"k1s/internal/ui/components"
	"k1s/internal/ui/layout"
	"k1s/internal/ui/views"
)

// ScreenKind identifies the active screen type on the view stack.
type ScreenKind int

const (
	ScreenTable ScreenKind = iota
	ScreenText
	ScreenLogs
	ScreenXRay
	ScreenPulse
)

// ScreenFrame is one entry in the navigation breadcrumb stack.
type ScreenFrame struct {
	Kind      ScreenKind
	Crumb     string
	GVR       k8s.GVR
	ListOpts  k8s.ListOptions
	Table     *components.ResourceTable
	TextView  *views.TextViewer
	DocGVR    k8s.GVR
	DocNS     string
	DocName   string
	LogView   *views.LogViewer
	XRayView  *views.XRayView
	PulseView *views.PulseView
}

// Options configures startup behavior from CLI flags.
type Options struct {
	InitialCommand   string
	InitialNamespace string
	ThemeOverride    string
	ReadOnly         bool
}

// Async Bubble Tea messages
type (
	clusterInfoMsg struct {
		info k8s.ClusterInfo
		err  error
	}
	tableLoadedMsg struct {
		gen  int
		data k8s.TableData
		err  error
	}
	watchPulseMsg struct {
		gen int
		ev  k8s.WatchEvent
		ch  <-chan k8s.WatchEvent
	}
	inspectorSummaryMsg struct {
		uid string
		sum k8s.ResourceSummary
		err error
	}
	inspectorYAMLMsg struct {
		uid  string
		yaml string
		err  error
	}
	docLoadedMsg struct {
		title string
		mode  views.DocMode
		gvr   k8s.GVR
		ns    string
		name  string
		body  string
		err   error
	}
	docReloadedMsg struct {
		body string
		err  error
	}
	logBatchMsg struct {
		gen   int
		lines []k8s.LogLine
		ch    <-chan k8s.LogLine
		eof   bool
	}
	logStreamStartedMsg struct {
		gen int
		ch  <-chan k8s.LogLine
		err error
	}
	containersLoadedForLogsMsg struct {
		ns        string
		pod       string
		container string
		previous  bool
		ctrs      []k8s.ContainerInfo
	}
	portsLoadedMsg struct {
		row   k8s.Row
		ports []k8s.PortInfo
	}
	xrayLoadedMsg struct {
		root *k8s.XRayNode
		err  error
	}
	pulseLoadedMsg struct {
		snap k8s.PulseSnapshot
		err  error
	}
	actionResultMsg struct {
		okMsg   string
		err     error
		refresh bool
	}
	editorFinishedMsg struct {
		gvr      k8s.GVR
		ns       string
		name     string
		tmpPath  string
		original string
		err      error
	}
	execFinishedMsg struct {
		label string
		err   error
	}
	tickMsg time.Time
)

// Model is the root Bubble Tea v2 application model for k1s.
type Model struct {
	provider k8s.Provider
	cfg      *config.Config
	theme    *theme.Theme
	opts     Options

	width  int
	height int

	info          k8s.ClusterInfo
	namespace     string
	compactHeader bool
	watchPulsing  bool

	stack []*ScreenFrame

	// Split Inspector Drawer
	inspector *views.InspectorDrawer

	// Floating overlays & inputs
	palette     *components.CommandPalette
	filterBar   *components.FilterBar
	helpModal   *components.HelpModal
	deleteModal *components.DeleteModal
	scaleModal  *components.ScaleModal
	pfModal     *components.PortForwardModal
	themeModal  *components.ThemeModal
	aliasModal  *components.AliasesModal

	// Toasts
	toasts      []components.Toast
	nextToastID int

	// Background stream lifecycles
	tableGen    int
	watchGen    int
	watchCancel context.CancelFunc
	logGen      int
	logCancel   context.CancelFunc

	// Mouse double-click tracking
	lastClickAt  time.Time
	lastClickRow int
}

// New creates the root k1s application model.
func New(provider k8s.Provider, cfg *config.Config, opts Options) *Model {
	themeName := cfg.Theme
	if opts.ThemeOverride != "" {
		themeName = opts.ThemeOverride
	}
	th := theme.ByName(themeName)
	if themeName == "auto" {
		th = theme.Auto(true)
	}

	initNS := opts.InitialNamespace
	if initNS == "" {
		if provider.IsDemo() {
			initNS = "payments"
		} else {
			initNS = "all"
		}
	}

	initGVR := k8s.GVRPods
	if opts.InitialCommand != "" {
		if meta, ok := provider.ResolveResource(opts.InitialCommand); ok {
			initGVR = meta.GVR
		}
	}

	pal := components.NewCommandPalette()
	pal.SetCatalog(provider.Resources(), cfg.Aliases)

	inspector := views.NewInspectorDrawer()
	inspector.Open = cfg.InspectorOpen

	m := &Model{
		provider:      provider,
		cfg:           cfg,
		theme:         th,
		opts:          opts,
		width:         120,
		height:        36,
		namespace:     initNS,
		compactHeader: cfg.CompactHeader,
		inspector:     inspector,
		palette:       pal,
		filterBar:     components.NewFilterBar(),
		helpModal:     &components.HelpModal{},
		lastClickRow:  -1,
	}

	m.stack = []*ScreenFrame{
		{
			Kind:     ScreenTable,
			Crumb:    initGVR.Resource,
			GVR:      initGVR,
			ListOpts: k8s.ListOptions{Namespace: initNS},
			Table:    components.NewResourceTable(),
		},
	}

	return m
}

func (m *Model) top() *ScreenFrame {
	if len(m.stack) == 0 {
		return nil
	}
	return m.stack[len(m.stack)-1]
}

// Init kicks off cluster telemetry, initial resource listing, watch stream, and background tick.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{
		m.fetchClusterInfoCmd(),
		m.loadTopScreenCmd(),
		m.startWatchCmd(),
		m.tickCmd(),
	}
	if m.cfg.Theme == "auto" && m.opts.ThemeOverride == "" {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	return tea.Batch(cmds...)
}

func (m *Model) tickCmd() tea.Cmd {
	d := time.Duration(max(1000, m.cfg.RefreshIntervalMs)) * time.Millisecond
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *Model) addToast(level components.ToastLevel, msg string) {
	m.nextToastID++
	m.toasts = append(m.toasts, components.Toast{
		ID:        m.nextToastID,
		Message:   msg,
		Level:     level,
		ExpiresAt: time.Now().Add(3500 * time.Millisecond),
	})
	if len(m.toasts) > 3 {
		m.toasts = m.toasts[len(m.toasts)-3:]
	}
}

func (m *Model) pruneToasts() {
	now := time.Now()
	var kept []components.Toast
	for _, ts := range m.toasts {
		if now.Before(ts.ExpiresAt) {
			kept = append(kept, ts)
		}
	}
	m.toasts = kept
}

func (m *Model) headerHeight() int {
	if m.compactHeader {
		return 1
	}
	return 2
}

func (m *Model) bodyHeight() int {
	// header + footer(1)
	h := m.height - m.headerHeight() - 1
	if h < 6 {
		h = 6
	}
	return h
}

func (m *Model) layoutActiveSizes() {
	bh := m.bodyHeight()
	fr := m.top()
	if fr == nil {
		return
	}
	switch fr.Kind {
	case ScreenTable:
		if m.inspector.Open && m.width >= 110 {
			tableW := int(float64(m.width) * 0.58)
			inspW := m.width - tableW
			fr.Table.Width = max(20, tableW-2)
			fr.Table.Height = max(4, bh-2)
			m.inspector.SetSize(inspW, bh)
		} else if m.inspector.Open {
			tableH := int(float64(bh) * 0.55)
			inspH := bh - tableH
			fr.Table.Width = max(20, m.width-2)
			fr.Table.Height = max(4, tableH-2)
			m.inspector.SetSize(m.width, inspH)
		} else {
			fr.Table.Width = max(20, m.width-2)
			fr.Table.Height = max(4, bh-2)
		}
	case ScreenText:
		if fr.TextView != nil {
			fr.TextView.SetSize(m.width, bh)
		}
	case ScreenLogs:
		if fr.LogView != nil {
			fr.LogView.SetSize(m.width, bh)
		}
	case ScreenXRay:
		if fr.XRayView != nil {
			fr.XRayView.SetSize(m.width, bh)
		}
	case ScreenPulse:
		if fr.PulseView != nil {
			fr.PulseView.SetSize(m.width, bh)
		}
	}
}

func (m *Model) hasActiveModal() bool {
	return m.palette.Active ||
		m.helpModal.Active ||
		(m.deleteModal != nil && m.deleteModal.Active) ||
		(m.scaleModal != nil && m.scaleModal.Active) ||
		(m.pfModal != nil && m.pfModal.Active) ||
		(m.themeModal != nil && m.themeModal.Active) ||
		(m.aliasModal != nil && m.aliasModal.Active)
}

// Update processes all Bubble Tea events, keypresses, mouse events, and async backend messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.layoutActiveSizes()
		return m, nil

	case tea.BackgroundColorMsg:
		if m.cfg.Theme == "auto" && m.opts.ThemeOverride == "" {
			m.theme = theme.Auto(msg.IsDark())
			m.reapplyTheme()
		}
		return m, nil

	case tickMsg:
		m.pruneToasts()
		m.watchPulsing = false
		cmds := []tea.Cmd{m.tickCmd(), m.fetchClusterInfoCmd()}
		// Keep catalog fresh after background discovery completes
		m.palette.SetCatalog(m.provider.Resources(), m.cfg.Aliases)
		if fr := m.top(); fr != nil && fr.Kind == ScreenPulse {
			cmds = append(cmds, m.loadPulseCmd())
		}
		return m, tea.Batch(cmds...)

	case clusterInfoMsg:
		if msg.err == nil {
			m.info = msg.info
			m.cfg.RecordFavoriteNamespace(m.info.Context, m.namespace)
		} else {
			m.info.Connected = false
			m.info.Error = msg.err.Error()
		}
		return m, nil

	case tableLoadedMsg:
		if msg.gen != m.tableGen {
			return m, nil
		}
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		if fr := m.top(); fr != nil && fr.Kind == ScreenTable && fr.Table != nil {
			fr.Table.SetData(msg.data)
			m.layoutActiveSizes()
			if m.inspector.Open {
				return m, m.syncInspectorCmd()
			}
		}
		return m, nil

	case watchPulseMsg:
		if msg.gen != m.watchGen {
			return m, nil
		}
		m.watchPulsing = true
		var cmds []tea.Cmd
		if msg.ch != nil {
			cmds = append(cmds, waitWatchCmd(msg.gen, msg.ch))
		}
		if fr := m.top(); fr != nil && fr.Kind == ScreenTable {
			cmds = append(cmds, m.loadTopScreenCmd())
		}
		return m, tea.Batch(cmds...)

	case inspectorSummaryMsg:
		if m.inspector.Resource != nil && m.inspector.Resource.UID == msg.uid {
			m.inspector.Loading = false
			if msg.err != nil {
				m.inspector.Err = msg.err.Error()
			} else {
				cp := msg.sum
				m.inspector.Summary = &cp
				m.inspector.Err = ""
			}
			m.inspector.RefreshContent(m.theme)
		}
		return m, nil

	case inspectorYAMLMsg:
		if m.inspector.Resource != nil && m.inspector.Resource.UID == msg.uid {
			if msg.err == nil {
				m.inspector.RawYAML = msg.yaml
				m.inspector.RefreshContent(m.theme)
			}
		}
		return m, nil

	case docLoadedMsg:
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		tv := views.NewTextViewer(msg.title, msg.mode, msg.body, m.theme)
		m.stack = append(m.stack, &ScreenFrame{
			Kind:     ScreenText,
			Crumb:    msg.name,
			TextView: tv,
			DocGVR:   msg.gvr,
			DocNS:    msg.ns,
			DocName:  msg.name,
		})
		m.layoutActiveSizes()
		return m, nil

	case docReloadedMsg:
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		if fr := m.top(); fr != nil && fr.Kind == ScreenText && fr.TextView != nil {
			fr.TextView.SetContent(msg.body, m.theme)
		}
		return m, nil

	case containersLoadedForLogsMsg:
		lv := views.NewLogViewer(msg.ns, msg.pod, msg.container, msg.ctrs, msg.previous, m.cfg.LogBufferSize)
		m.stack = append(m.stack, &ScreenFrame{
			Kind:    ScreenLogs,
			Crumb:   "logs:" + msg.pod,
			LogView: lv,
		})
		m.layoutActiveSizes()
		return m, m.startLogStreamCmd(lv.Options())

	case logStreamStartedMsg:
		if msg.gen != m.logGen {
			return m, nil
		}
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		return m, readLogBatchCmd(msg.gen, msg.ch)

	case logBatchMsg:
		if msg.gen != m.logGen {
			return m, nil
		}
		if len(msg.lines) > 0 {
			if fr := m.top(); fr != nil && fr.Kind == ScreenLogs && fr.LogView != nil {
				fr.LogView.AppendLines(msg.lines, m.theme)
			} else if m.inspector.Open && m.inspector.Tab == views.TabLogs {
				for _, ln := range msg.lines {
					m.inspector.AppendLog(ln, m.theme)
				}
			}
		}
		if !msg.eof && msg.ch != nil {
			return m, readLogBatchCmd(msg.gen, msg.ch)
		}
		return m, nil

	case portsLoadedMsg:
		m.pfModal = components.NewPortForwardModal(msg.row, msg.ports)
		return m, nil

	case xrayLoadedMsg:
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		if fr := m.top(); fr != nil && fr.Kind == ScreenXRay && fr.XRayView != nil {
			fr.XRayView.SetRoot(msg.root)
		}
		return m, nil

	case pulseLoadedMsg:
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
			return m, nil
		}
		if fr := m.top(); fr != nil && fr.Kind == ScreenPulse && fr.PulseView != nil {
			fr.PulseView.SetSnapshot(msg.snap)
		}
		return m, nil

	case actionResultMsg:
		if msg.err != nil {
			m.addToast(components.ToastError, msg.err.Error())
		} else if msg.okMsg != "" {
			m.addToast(components.ToastSuccess, msg.okMsg)
		}
		if msg.refresh {
			return m, tea.Batch(m.loadTopScreenCmd(), m.fetchClusterInfoCmd())
		}
		return m, nil

	case editorFinishedMsg:
		defer os.Remove(msg.tmpPath)
		if msg.err != nil {
			m.addToast(components.ToastError, "editor failed: "+msg.err.Error())
			return m, nil
		}
		edited, err := os.ReadFile(msg.tmpPath)
		if err != nil {
			m.addToast(components.ToastError, err.Error())
			return m, nil
		}
		if string(edited) == msg.original {
			m.addToast(components.ToastInfo, "No changes made")
			return m, nil
		}
		return m, func() tea.Msg {
			err := m.provider.ApplyYAML(context.Background(), msg.gvr, msg.ns, msg.name, string(edited))
			return actionResultMsg{okMsg: "Applied changes to " + msg.name, err: err, refresh: true}
		}

	case execFinishedMsg:
		if msg.err != nil {
			m.addToast(components.ToastWarn, msg.label+": "+msg.err.Error())
		} else {
			m.addToast(components.ToastInfo, "Returned from "+msg.label)
		}
		return m, m.loadTopScreenCmd()

	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	// Pass cursor blink / misc msgs to active inputs
	if m.palette.Active {
		_, _, cmd := m.palette.Update(msg)
		return m, cmd
	}
	if m.filterBar.Active {
		_, _, _, cmd := m.filterBar.Update(msg)
		return m, cmd
	}
	if m.scaleModal != nil && m.scaleModal.Active {
		_, _, _, cmd := m.scaleModal.Update(msg)
		return m, cmd
	}
	if m.pfModal != nil && m.pfModal.Active {
		_, _, cmd := m.pfModal.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleKey(kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()

	// Global hard exit
	if key == "ctrl+c" && !m.hasActiveModal() && !m.filterBar.Active {
		m.cleanup()
		return m, tea.Quit
	}

	// 1. Active modals capture input first
	if m.palette.Active {
		parsed, _, cmd := m.palette.Update(kp)
		if parsed != nil {
			return m, m.executeCommand(parsed)
		}
		return m, cmd
	}

	if m.helpModal.Active {
		if key == "esc" || key == "?" || key == "q" || key == "ctrl+c" {
			m.helpModal.Active = false
		}
		return m, nil
	}

	if m.deleteModal != nil && m.deleteModal.Active {
		confirmed, closed := m.deleteModal.Update(kp)
		if closed && confirmed {
			rows := m.deleteModal.Rows
			opts := k8s.DeleteOptions{Force: m.deleteModal.Force, Cascade: m.deleteModal.Cascade}
			if fr := m.top(); fr != nil && fr.Table != nil {
				fr.Table.ClearMarks()
			}
			return m, m.deleteRowsCmd(rows, opts)
		}
		return m, nil
	}

	if m.scaleModal != nil && m.scaleModal.Active {
		replicas, confirmed, closed, cmd := m.scaleModal.Update(kp)
		if closed && confirmed {
			row := m.scaleModal.Row
			return m, func() tea.Msg {
				err := m.provider.Scale(context.Background(), row.GVR, row.Namespace, row.Name, replicas)
				return actionResultMsg{
					okMsg:   fmt.Sprintf("Scaled %s/%s → %d replicas", row.Kind, row.Name, replicas),
					err:     err,
					refresh: true,
				}
			}
		}
		return m, cmd
	}

	if m.pfModal != nil && m.pfModal.Active {
		spec, closed, cmd := m.pfModal.Update(kp)
		if closed && spec != nil {
			return m, func() tea.Msg {
				sess, err := m.provider.StartPortForward(context.Background(), *spec)
				if err != nil {
					return actionResultMsg{err: err}
				}
				return actionResultMsg{
					okMsg:   fmt.Sprintf("Port-forward %s:%d → %s:%d", sess.Address, sess.LocalPort, sess.ResourceName, sess.RemotePort),
					refresh: true,
				}
			}
		}
		return m, cmd
	}

	if m.themeModal != nil && m.themeModal.Active {
		preview, confirmed, canceled := m.themeModal.Update(kp)
		if preview != "" {
			m.theme = theme.ByName(preview)
			m.reapplyTheme()
		}
		if confirmed {
			m.cfg.Theme = preview
			_ = m.cfg.Save()
			m.addToast(components.ToastSuccess, "Theme set to "+m.theme.Palette.DisplayName)
		} else if canceled {
			m.addToast(components.ToastInfo, "Reverted theme")
		}
		return m, nil
	}

	if m.aliasModal != nil && m.aliasModal.Active {
		picked, _ := m.aliasModal.Update(kp)
		if picked != nil {
			return m, m.openResourceView(picked.GVR, m.namespace, "")
		}
		return m, nil
	}

	// 2. Active inline filter bar
	if m.filterBar.Active {
		q, _, _, cmd := m.filterBar.Update(kp)
		if fr := m.top(); fr != nil && fr.Kind == ScreenTable && fr.Table != nil {
			fr.Table.SetFilter(q)
			if m.inspector.Open {
				return m, tea.Batch(cmd, m.syncInspectorCmd())
			}
		}
		return m, cmd
	}

	// 3. Global shortcuts available across views (when not typing in a text search)
	fr := m.top()
	inSubSearch := (fr != nil && fr.Kind == ScreenText && fr.TextView != nil && fr.TextView.Searching) ||
		(fr != nil && fr.Kind == ScreenLogs && fr.LogView != nil && fr.LogView.Searching)

	if !inSubSearch {
		switch key {
		case ":":
			return m, m.palette.Open("")
		case "?":
			m.helpModal.Active = true
			return m, nil
		case "ctrl+e":
			m.compactHeader = !m.compactHeader
			m.layoutActiveSizes()
			return m, nil
		case "ctrl+a":
			m.aliasModal = components.NewAliasesModal(m.provider.Resources())
			return m, nil
		}
	}

	if fr == nil {
		return m, nil
	}

	// 4. Screen-specific handling
	switch fr.Kind {
	case ScreenText:
		return m.handleTextKey(fr, kp)
	case ScreenLogs:
		return m.handleLogsKey(fr, kp)
	case ScreenXRay:
		return m.handleXRayKey(fr, kp)
	case ScreenPulse:
		return m.handlePulseKey(fr, kp)
	default:
		return m.handleTableKey(fr, kp)
	}
}

func (m *Model) handleTableKey(fr *ScreenFrame, kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()

	// If Inspector Drawer is focused, route scroll/tab keys there first
	if m.inspector.Open && m.inspector.Focused {
		switch key {
		case "esc", "shift+tab":
			m.inspector.Focused = false
			return m, nil
		case "tab":
			m.inspector.Open = false
			m.inspector.Focused = false
			m.stopLogStream()
			m.layoutActiveSizes()
			return m, nil
		case "[", "]", "1", "2", "3", "4":
			cmd := m.inspector.Update(kp, m.theme)
			if m.inspector.Tab == views.TabLogs {
				return m, tea.Batch(cmd, m.syncInspectorLogsCmd())
			}
			return m, cmd
		case "j", "k", "up", "down", "pgup", "pgdown", "g", "G":
			return m, m.inspector.Update(kp, m.theme)
		}
	}

	switch key {
	case "esc":
		if fr.Table.FilterQuery != "" {
			fr.Table.SetFilter("")
			m.filterBar.Input.SetValue("")
			return m, nil
		}
		if fr.Table.MarkedCount() > 0 {
			fr.Table.ClearMarks()
			return m, nil
		}
		if len(m.stack) > 1 {
			return m, m.popScreen()
		}
		return m, nil

	case "/":
		return m, m.filterBar.Open(fr.Table.FilterQuery)

	case "tab":
		m.inspector.Open = !m.inspector.Open
		if !m.inspector.Open {
			m.inspector.Focused = false
			m.stopLogStream()
		}
		m.layoutActiveSizes()
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil

	case "shift+tab":
		if m.inspector.Open {
			m.inspector.Focused = !m.inspector.Focused
		}
		return m, nil

	case "[":
		if m.inspector.Open {
			m.inspector.PrevTab(m.theme)
			if m.inspector.Tab == views.TabLogs {
				return m, m.syncInspectorLogsCmd()
			}
		}
		return m, nil

	case "]":
		if m.inspector.Open {
			m.inspector.NextTab(m.theme)
			if m.inspector.Tab == views.TabLogs {
				return m, m.syncInspectorLogsCmd()
			}
		}
		return m, nil

	case "j", "down":
		fr.Table.Move(1)
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "k", "up":
		fr.Table.Move(-1)
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "pgdown", "ctrl+f":
		fr.Table.Move(max(1, fr.Table.Height-3))
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "pgup", "ctrl+b":
		fr.Table.Move(-max(1, fr.Table.Height-3))
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "ctrl+u":
		fr.Table.Move(-max(1, fr.Table.Height/2))
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "g":
		fr.Table.GotoTop()
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil
	case "G":
		fr.Table.GotoBottom()
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
		return m, nil

	case " ":
		fr.Table.ToggleMark()
		return m, nil

	case "ctrl+w":
		on := fr.Table.ToggleWide()
		if on {
			m.addToast(components.ToastInfo, "Wide columns enabled")
		} else {
			m.addToast(components.ToastInfo, "Wide columns disabled")
		}
		return m, nil

	case "ctrl+z":
		on := fr.Table.ToggleUnhealthy()
		if on {
			m.addToast(components.ToastWarn, "Showing unhealthy resources only")
		} else {
			m.addToast(components.ToastInfo, "Showing all resources")
		}
		return m, nil

	// Sorting shortcuts (k9s compatible!)
	case "N":
		fr.Table.SetSort("name")
		return m, nil
	case "A":
		fr.Table.SetSort("age")
		return m, nil
	case "S":
		fr.Table.SetSort("status")
		return m, nil
	case "C":
		fr.Table.SetSort("cpu")
		return m, nil
	case "M":
		fr.Table.SetSort("mem")
		return m, nil
	case "R":
		fr.Table.SetSort("restarts")
		return m, nil

	// Favorite namespace hotkeys 0..9
	case "0":
		return m, m.switchNamespace("all")
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(key[0] - '1')
		favs := m.cfg.FavoritesForContext(m.info.Context)
		if idx < len(favs) {
			return m, m.switchNamespace(favs[idx])
		}
		return m, nil

	case "enter":
		return m, m.drillDownSelected(fr)

	case "y":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.openYAMLDoc(row, false)
		}
	case "d":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.openDescribeDoc(row)
		}
	case "x":
		if row := fr.Table.SelectedRow(); row != nil && row.GVR == k8s.GVRSecrets {
			return m, m.openDecodedSecret(row)
		}
	case "l":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.openLogsForRow(row, false)
		}
	case "p":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.openLogsForRow(row, true)
		}
	case "e":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.editRowCmd(row)
		}
	case "s":
		if row := fr.Table.SelectedRow(); row != nil {
			return m, m.smartSAction(row)
		}
	case "a":
		if row := fr.Table.SelectedRow(); row != nil && (row.GVR == k8s.GVRPods || row.GVR == k8s.GVRContainers) {
			return m, m.attachRowCmd(row)
		}
	case "r":
		if row := fr.Table.SelectedRow(); row != nil {
			if row.GVR == k8s.GVRDeployments || row.GVR == k8s.GVRStatefulSets || row.GVR == k8s.GVRDaemonSets {
				return m, m.rolloutRestartCmd(row)
			}
		}
	case "t":
		if row := fr.Table.SelectedRow(); row != nil && row.GVR == k8s.GVRCronJobs {
			return m, m.triggerCronJobCmd(row)
		}
	case "c":
		if row := fr.Table.SelectedRow(); row != nil && row.GVR == k8s.GVRNodes {
			return m, m.cordonNodeCmd(row.Name, true)
		}
	case "u":
		if row := fr.Table.SelectedRow(); row != nil && row.GVR == k8s.GVRNodes {
			return m, m.cordonNodeCmd(row.Name, false)
		}
	case "D":
		if row := fr.Table.SelectedRow(); row != nil && row.GVR == k8s.GVRNodes {
			return m, m.drainNodeCmd(row.Name)
		}
	case "ctrl+d":
		rows := fr.Table.MarkedOrCurrent()
		if len(rows) > 0 {
			if m.provider.IsReadOnly() {
				m.addToast(components.ToastWarn, "Read-only mode: deletion disabled")
				return m, nil
			}
			m.deleteModal = components.NewDeleteModal(rows, m.cfg.IsProdContext(m.info.Context))
		}
		return m, nil
	case "ctrl+k":
		rows := fr.Table.MarkedOrCurrent()
		if len(rows) > 0 {
			if m.provider.IsReadOnly() {
				m.addToast(components.ToastWarn, "Read-only mode: kill disabled")
				return m, nil
			}
			fr.Table.ClearMarks()
			return m, m.deleteRowsCmd(rows, k8s.DeleteOptions{Force: true, Cascade: true})
		}
		return m, nil
	case "F":
		if row := fr.Table.SelectedRow(); row != nil && (row.GVR == k8s.GVRPods || row.GVR == k8s.GVRServices) {
			return m, m.loadPortsForModalCmd(*row)
		}
	}

	return m, nil
}

func (m *Model) handleTextKey(fr *ScreenFrame, kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()
	if !fr.TextView.Searching {
		if key == "esc" || key == "q" {
			return m, m.popScreen()
		}
		if key == "e" && fr.TextView.Mode == views.DocYAML {
			row := &k8s.Row{GVR: fr.DocGVR, Namespace: fr.DocNS, Name: fr.DocName}
			return m, m.editRowCmd(row)
		}
	}
	reloadManaged, copyText, cmd := fr.TextView.Update(kp, m.theme)
	if copyText != "" {
		m.addToast(components.ToastSuccess, "Copied to clipboard (OSC52)")
		return m, tea.Batch(cmd, tea.SetClipboard(copyText))
	}
	if reloadManaged {
		return m, tea.Batch(cmd, func() tea.Msg {
			body, err := m.provider.YAML(context.Background(), fr.DocGVR, fr.DocNS, fr.DocName, fr.TextView.ShowManagedFields)
			return docReloadedMsg{body: body, err: err}
		})
	}
	return m, cmd
}

func (m *Model) handleLogsKey(fr *ScreenFrame, kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()
	if !fr.LogView.Searching && (key == "esc" || key == "q") {
		m.stopLogStream()
		return m, m.popScreen()
	}
	act, cmd := fr.LogView.Update(kp, m.theme)
	var cmds []tea.Cmd
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	if act.RestartStream {
		fr.LogView.Clear(m.theme)
		cmds = append(cmds, m.startLogStreamCmd(fr.LogView.Options()))
	}
	if act.SaveLogs {
		path, err := fr.LogView.SaveToFile()
		if err != nil {
			m.addToast(components.ToastError, "Save failed: "+err.Error())
		} else {
			m.addToast(components.ToastSuccess, "Saved logs → "+path)
		}
	}
	if act.CopyAll {
		m.addToast(components.ToastSuccess, "Copied logs to clipboard (OSC52)")
		cmds = append(cmds, tea.SetClipboard(fr.LogView.RawText()))
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) handleXRayKey(fr *ScreenFrame, kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()
	switch key {
	case "esc", "q":
		return m, m.popScreen()
	case "y":
		if n := fr.XRayView.SelectedNode(); n != nil && n.GVR.Resource != "" && n.GVR != k8s.GVRContainers {
			return m, m.openYAMLDoc(&k8s.Row{GVR: n.GVR, Namespace: n.Namespace, Name: n.Name, Kind: n.Kind}, false)
		}
	case "d":
		if n := fr.XRayView.SelectedNode(); n != nil && n.GVR.Resource != "" && n.GVR != k8s.GVRContainers {
			return m, m.openDescribeDoc(&k8s.Row{GVR: n.GVR, Namespace: n.Namespace, Name: n.Name, Kind: n.Kind})
		}
	case "L":
		if n := fr.XRayView.SelectedNode(); n != nil && n.GVR == k8s.GVRPods {
			return m, m.openLogsForRow(&k8s.Row{GVR: n.GVR, Namespace: n.Namespace, Name: n.Name, Kind: n.Kind}, false)
		}
	default:
		fr.XRayView.Update(kp)
	}
	return m, nil
}

func (m *Model) handlePulseKey(fr *ScreenFrame, kp tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := kp.String()
	switch key {
	case "esc", "q":
		return m, m.popScreen()
	case "R":
		m.addToast(components.ToastInfo, "Refreshing Pulse...")
		return m, m.loadPulseCmd()
	default:
		if gvr := fr.PulseView.Update(kp); gvr != nil {
			return m, m.openResourceView(*gvr, m.namespace, "")
		}
	}
	return m, nil
}

func (m *Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if !m.cfg.MouseEnabled || m.hasActiveModal() {
		return m, nil
	}
	fr := m.top()
	if fr == nil {
		return m, nil
	}
	me := msg.Mouse()
	delta := 3
	if me.Button == tea.MouseWheelUp {
		delta = -3
	}

	switch fr.Kind {
	case ScreenTable:
		if m.inspector.Open && m.width >= 110 && me.X >= int(float64(m.width)*0.58) {
			if delta < 0 {
				m.inspector.Viewport.ScrollUp(3)
			} else {
				m.inspector.Viewport.ScrollDown(3)
			}
			return m, nil
		}
		fr.Table.Move(delta)
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
	case ScreenText:
		if delta < 0 {
			fr.TextView.Viewport.ScrollUp(3)
		} else {
			fr.TextView.Viewport.ScrollDown(3)
		}
	case ScreenLogs:
		if delta < 0 {
			fr.LogView.Follow = false
			fr.LogView.Viewport.ScrollUp(3)
		} else {
			fr.LogView.Viewport.ScrollDown(3)
		}
	}
	return m, nil
}

func (m *Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if !m.cfg.MouseEnabled || m.hasActiveModal() {
		return m, nil
	}
	me := msg.Mouse()
	if me.Button != tea.MouseLeft {
		return m, nil
	}
	fr := m.top()
	if fr == nil || fr.Kind != ScreenTable || fr.Table == nil {
		return m, nil
	}

	// Row click inside table panel: headerHeight + topBorder(1) + colHeader(1) + divider(1)
	tableTopY := m.headerHeight() + 3
	if m.inspector.Open && m.width >= 110 && me.X >= int(float64(m.width)*0.58) {
		m.inspector.Focused = true
		return m, nil
	}
	m.inspector.Focused = false

	visRow := me.Y - tableTopY
	if visRow >= 0 && fr.Table.ClickRow(visRow) {
		now := time.Now()
		if fr.Table.Cursor == m.lastClickRow && now.Sub(m.lastClickAt) < 400*time.Millisecond {
			m.lastClickAt = time.Time{}
			return m, m.drillDownSelected(fr)
		}
		m.lastClickAt = now
		m.lastClickRow = fr.Table.Cursor
		if m.inspector.Open {
			return m, m.syncInspectorCmd()
		}
	}
	return m, nil
}

// --- Command Execution & Navigation ---

func (m *Model) executeCommand(pc *components.ParsedCommand) tea.Cmd {
	if pc == nil {
		return nil
	}
	cmd := pc.Command
	if target, ok := m.cfg.Aliases[cmd]; ok {
		cmd = target
	}

	switch cmd {
	case "q", "quit", "exit":
		m.cleanup()
		return tea.Quit
	case "theme", "skin", "colors":
		if len(pc.Args) > 0 {
			m.theme = theme.ByName(pc.Args[0])
			m.cfg.Theme = m.theme.Palette.Name
			_ = m.cfg.Save()
			m.reapplyTheme()
			m.addToast(components.ToastSuccess, "Theme: "+m.theme.Palette.DisplayName)
			return nil
		}
		m.themeModal = components.NewThemeModal(m.theme.Palette.Name)
		return nil
	case "aliases", "alias":
		m.aliasModal = components.NewAliasesModal(m.provider.Resources())
		return nil
	case "xray", "xr", "tree":
		ns := m.namespace
		if pc.Namespace != "" {
			ns = pc.Namespace
		}
		xv := views.NewXRayView()
		m.stack = append(m.stack, &ScreenFrame{Kind: ScreenXRay, Crumb: "xray", XRayView: xv})
		m.layoutActiveSizes()
		return m.loadXRayCmd(k8s.GVRDeployments, ns)
	case "pulse", "pu", "overview":
		pv := views.NewPulseView()
		m.stack = append(m.stack, &ScreenFrame{Kind: ScreenPulse, Crumb: "pulse", PulseView: pv})
		m.layoutActiveSizes()
		return m.loadPulseCmd()
	}

	if meta, ok := m.provider.ResolveResource(cmd); ok {
		ns := m.namespace
		if pc.Namespace != "" {
			ns = pc.Namespace
			m.namespace = ns
			m.cfg.RecordFavoriteNamespace(m.info.Context, ns)
		}
		return m.openResourceView(meta.GVR, ns, pc.LabelSelector)
	}

	m.addToast(components.ToastWarn, "Unknown command or resource: "+pc.Command)
	return nil
}

func (m *Model) openResourceView(gvr k8s.GVR, ns, labelSelector string) tea.Cmd {
	m.stopLogStream()
	tbl := components.NewResourceTable()
	frame := &ScreenFrame{
		Kind:     ScreenTable,
		Crumb:    gvr.Resource,
		GVR:      gvr,
		ListOpts: k8s.ListOptions{Namespace: ns, LabelSelector: labelSelector},
		Table:    tbl,
	}
	// Replace root when switching top-level resource via Command Palette
	m.stack = []*ScreenFrame{frame}
	m.layoutActiveSizes()
	return tea.Batch(m.loadTopScreenCmd(), m.startWatchCmd())
}

func (m *Model) pushTableScreen(crumb string, gvr k8s.GVR, opts k8s.ListOptions) tea.Cmd {
	m.stopLogStream()
	frame := &ScreenFrame{
		Kind:     ScreenTable,
		Crumb:    crumb,
		GVR:      gvr,
		ListOpts: opts,
		Table:    components.NewResourceTable(),
	}
	m.stack = append(m.stack, frame)
	m.layoutActiveSizes()
	return tea.Batch(m.loadTopScreenCmd(), m.startWatchCmd())
}

func (m *Model) popScreen() tea.Cmd {
	if len(m.stack) <= 1 {
		return nil
	}
	m.stack = m.stack[:len(m.stack)-1]
	m.layoutActiveSizes()
	if fr := m.top(); fr != nil && fr.Kind == ScreenTable {
		return tea.Batch(m.loadTopScreenCmd(), m.startWatchCmd())
	}
	return nil
}

func (m *Model) switchNamespace(ns string) tea.Cmd {
	m.namespace = ns
	m.cfg.RecordFavoriteNamespace(m.info.Context, ns)
	if fr := m.top(); fr != nil && fr.Kind == ScreenTable {
		fr.ListOpts.Namespace = ns
		return tea.Batch(m.loadTopScreenCmd(), m.startWatchCmd())
	}
	return nil
}

func (m *Model) drillDownSelected(fr *ScreenFrame) tea.Cmd {
	row := fr.Table.SelectedRow()
	if row == nil {
		return nil
	}

	switch row.GVR {
	case k8s.GVRContexts:
		ctxName := row.Name
		return func() tea.Msg {
			err := m.provider.SwitchContext(context.Background(), ctxName)
			if err != nil {
				return actionResultMsg{err: err}
			}
			return actionResultMsg{okMsg: "Switched context → " + ctxName, refresh: true}
		}

	case k8s.GVRNamespaces:
		m.namespace = row.Name
		m.cfg.RecordFavoriteNamespace(m.info.Context, row.Name)
		m.addToast(components.ToastInfo, "Namespace → "+row.Name)
		return m.openResourceView(k8s.GVRPods, row.Name, "")

	case k8s.GVRDeployments, k8s.GVRStatefulSets, k8s.GVRDaemonSets, k8s.GVRReplicaSets, k8s.GVRJobs:
		return m.pushTableScreen(row.Name+" › pods", k8s.GVRPods, k8s.ListOptions{
			Namespace: row.Namespace,
			OwnerKind: row.Kind,
			OwnerName: row.Name,
		})

	case k8s.GVRCronJobs:
		return m.pushTableScreen(row.Name+" › jobs", k8s.GVRJobs, k8s.ListOptions{
			Namespace: row.Namespace,
			OwnerKind: "CronJob",
			OwnerName: row.Name,
		})

	case k8s.GVRNodes:
		return m.pushTableScreen(row.Name+" › pods", k8s.GVRPods, k8s.ListOptions{
			Namespace: "all",
			NodeName:  row.Name,
		})

	case k8s.GVRServices:
		var selParts []string
		for k, v := range row.Labels {
			selParts = append(selParts, k+"="+v)
		}
		if len(selParts) > 0 {
			return m.pushTableScreen(row.Name+" › pods", k8s.GVRPods, k8s.ListOptions{
				Namespace:     row.Namespace,
				LabelSelector: strings.Join(selParts, ","),
			})
		}
		return m.openYAMLDoc(row, false)

	case k8s.GVRPods:
		return m.pushTableScreen(row.Name+" › containers", k8s.GVRContainers, k8s.ListOptions{
			Namespace: row.Namespace,
			PodName:   row.Name,
		})

	case k8s.GVRContainers:
		return m.openLogsForRow(row, false)

	case k8s.GVRSecrets:
		return m.openDecodedSecret(row)

	default:
		return m.openYAMLDoc(row, false)
	}
}

// --- Async Commands ---

func (m *Model) fetchClusterInfoCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		info, err := m.provider.ClusterInfo(ctx)
		return clusterInfoMsg{info: info, err: err}
	}
}

func (m *Model) loadTopScreenCmd() tea.Cmd {
	fr := m.top()
	if fr == nil || fr.Kind != ScreenTable {
		return nil
	}
	m.tableGen++
	gen := m.tableGen
	gvr := fr.GVR
	opts := fr.ListOpts
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		data, err := m.provider.List(ctx, gvr, opts)
		return tableLoadedMsg{gen: gen, data: data, err: err}
	}
}

func (m *Model) startWatchCmd() tea.Cmd {
	if m.watchCancel != nil {
		m.watchCancel()
		m.watchCancel = nil
	}
	fr := m.top()
	if fr == nil || fr.Kind != ScreenTable {
		return nil
	}
	m.watchGen++
	gen := m.watchGen
	gvr := fr.GVR
	ns := fr.ListOpts.Namespace

	ctx, cancel := context.WithCancel(context.Background())
	m.watchCancel = cancel

	return func() tea.Msg {
		ch, err := m.provider.Watch(ctx, gvr, ns)
		if err != nil || ch == nil {
			return nil
		}
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return watchPulseMsg{gen: gen, ev: ev, ch: ch}
	}
}

func waitWatchCmd(gen int, ch <-chan k8s.WatchEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return watchPulseMsg{gen: gen, ev: ev, ch: ch}
	}
}

func (m *Model) syncInspectorCmd() tea.Cmd {
	fr := m.top()
	if fr == nil || fr.Kind != ScreenTable || fr.Table == nil {
		return nil
	}
	row := fr.Table.SelectedRow()
	if row == nil {
		m.inspector.SetTarget(nil)
		m.inspector.RefreshContent(m.theme)
		return nil
	}
	prevUID := ""
	if m.inspector.Resource != nil {
		prevUID = m.inspector.Resource.UID
	}
	if prevUID == row.UID && m.inspector.Summary != nil {
		return nil
	}

	m.inspector.SetTarget(row)
	m.inspector.RefreshContent(m.theme)

	uid, gvr, ns, name := row.UID, row.GVR, row.Namespace, row.Name
	cmds := []tea.Cmd{
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			sum, err := m.provider.Summary(ctx, gvr, ns, name)
			return inspectorSummaryMsg{uid: uid, sum: sum, err: err}
		},
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			y, err := m.provider.YAML(ctx, gvr, ns, name, false)
			return inspectorYAMLMsg{uid: uid, yaml: y, err: err}
		},
	}
	if m.inspector.Tab == views.TabLogs && gvr == k8s.GVRPods {
		cmds = append(cmds, m.syncInspectorLogsCmd())
	}
	return tea.Batch(cmds...)
}

func (m *Model) syncInspectorLogsCmd() tea.Cmd {
	if m.inspector.Resource == nil || m.inspector.Resource.GVR != k8s.GVRPods {
		return nil
	}
	return m.startLogStreamCmd(k8s.LogOptions{
		Namespace: m.inspector.Resource.Namespace,
		Pod:       m.inspector.Resource.Name,
		Follow:    true,
		TailLines: 60,
	})
}

func (m *Model) openYAMLDoc(row *k8s.Row, managed bool) tea.Cmd {
	gvr, ns, name := row.GVR, row.Namespace, row.Name
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		body, err := m.provider.YAML(ctx, gvr, ns, name, managed)
		return docLoadedMsg{
			title: fmt.Sprintf("YAML · %s/%s (%s)", row.Kind, name, ns),
			mode:  views.DocYAML,
			gvr:   gvr, ns: ns, name: name, body: body, err: err,
		}
	}
}

func (m *Model) openDescribeDoc(row *k8s.Row) tea.Cmd {
	gvr, ns, name := row.GVR, row.Namespace, row.Name
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		body, err := m.provider.Describe(ctx, gvr, ns, name)
		return docLoadedMsg{
			title: fmt.Sprintf("Describe · %s/%s (%s)", row.Kind, name, ns),
			mode:  views.DocDescribe,
			gvr:   gvr, ns: ns, name: name, body: body, err: err,
		}
	}
}

func (m *Model) openDecodedSecret(row *k8s.Row) tea.Cmd {
	ns, name := row.Namespace, row.Name
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		kvs, err := m.provider.DecodeSecret(ctx, ns, name)
		if err != nil {
			return docLoadedMsg{err: err}
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Secret: %s (namespace: %s)\n\n", name, ns))
		for _, kv := range kvs {
			sb.WriteString(fmt.Sprintf("%s:\n  %s\n\n", kv.Key, strings.ReplaceAll(kv.Value, "\n", "\n  ")))
		}
		return docLoadedMsg{
			title: fmt.Sprintf("Decoded Secret · %s (%s)", name, ns),
			mode:  views.DocSecret,
			gvr:   k8s.GVRSecrets, ns: ns, name: name, body: sb.String(),
		}
	}
}

func (m *Model) openLogsForRow(row *k8s.Row, previous bool) tea.Cmd {
	podName := row.Name
	ctrName := ""
	if row.GVR == k8s.GVRContainers {
		ctrName = row.Name
		if p, ok := row.Extra["pod"].(string); ok {
			podName = p
		}
	} else if row.GVR != k8s.GVRPods {
		m.addToast(components.ToastInfo, "Press Enter to drill into Pods first to view logs")
		return nil
	}
	ns := row.Namespace
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ctrs, _ := m.provider.PodContainers(ctx, ns, podName)
		return containersLoadedForLogsMsg{ns: ns, pod: podName, container: ctrName, previous: previous, ctrs: ctrs}
	}
}

func (m *Model) startLogStreamCmd(opts k8s.LogOptions) tea.Cmd {
	m.stopLogStream()
	m.logGen++
	gen := m.logGen
	ctx, cancel := context.WithCancel(context.Background())
	m.logCancel = cancel

	return func() tea.Msg {
		ch, err := m.provider.StreamLogs(ctx, opts)
		return logStreamStartedMsg{gen: gen, ch: ch, err: err}
	}
}

func (m *Model) stopLogStream() {
	if m.logCancel != nil {
		m.logCancel()
		m.logCancel = nil
	}
}

func readLogBatchCmd(gen int, ch <-chan k8s.LogLine) tea.Cmd {
	return func() tea.Msg {
		first, ok := <-ch
		if !ok {
			return logBatchMsg{gen: gen, eof: true}
		}
		batch := []k8s.LogLine{first}
		timer := time.NewTimer(45 * time.Millisecond)
		defer timer.Stop()
		for len(batch) < 60 {
			select {
			case line, ok := <-ch:
				if !ok {
					return logBatchMsg{gen: gen, lines: batch, eof: true}
				}
				batch = append(batch, line)
			case <-timer.C:
				return logBatchMsg{gen: gen, lines: batch, ch: ch}
			}
		}
		return logBatchMsg{gen: gen, lines: batch, ch: ch}
	}
}

func (m *Model) smartSAction(row *k8s.Row) tea.Cmd {
	switch row.GVR {
	case k8s.GVRPods, k8s.GVRContainers:
		pod := row.Name
		ctr := ""
		if row.GVR == k8s.GVRContainers {
			ctr = row.Name
			if p, ok := row.Extra["pod"].(string); ok {
				pod = p
			}
		}
		cmd, err := m.provider.ShellCmd(row.Namespace, pod, ctr)
		if err != nil {
			m.addToast(components.ToastError, err.Error())
			return nil
		}
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return execFinishedMsg{label: "shell " + pod, err: err}
		})

	case k8s.GVRNodes:
		cmd, err := m.provider.NodeShellCmd(row.Name)
		if err != nil {
			m.addToast(components.ToastError, err.Error())
			return nil
		}
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return execFinishedMsg{label: "node shell " + row.Name, err: err}
		})

	case k8s.GVRDeployments, k8s.GVRStatefulSets, k8s.GVRReplicaSets:
		if m.provider.IsReadOnly() {
			m.addToast(components.ToastWarn, "Read-only mode: scaling disabled")
			return nil
		}
		var cur int32 = 1
		if v, ok := row.Extra["replicas"].(int32); ok {
			cur = v
		}
		m.scaleModal = components.NewScaleModal(*row, cur)
		return nil
	}
	return nil
}

func (m *Model) attachRowCmd(row *k8s.Row) tea.Cmd {
	pod := row.Name
	ctr := ""
	if row.GVR == k8s.GVRContainers {
		ctr = row.Name
		if p, ok := row.Extra["pod"].(string); ok {
			pod = p
		}
	}
	cmd, err := m.provider.AttachCmd(row.Namespace, pod, ctr)
	if err != nil {
		m.addToast(components.ToastError, err.Error())
		return nil
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execFinishedMsg{label: "attach " + pod, err: err}
	})
}

func (m *Model) editRowCmd(row *k8s.Row) tea.Cmd {
	if m.provider.IsReadOnly() {
		m.addToast(components.ToastWarn, "Read-only mode: editing disabled")
		return nil
	}
	raw, err := m.provider.YAML(context.Background(), row.GVR, row.Namespace, row.Name, false)
	if err != nil {
		m.addToast(components.ToastError, err.Error())
		return nil
	}
	tmp, err := os.CreateTemp("", "k1s-edit-*.yaml")
	if err != nil {
		m.addToast(components.ToastError, err.Error())
		return nil
	}
	_, _ = tmp.WriteString(raw)
	_ = tmp.Close()

	editor := os.Getenv("KUBE_EDITOR")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	args := append(parts[1:], tmp.Name())
	c := exec.Command(parts[0], args...)

	gvr, ns, name, tmpPath := row.GVR, row.Namespace, row.Name, tmp.Name()
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{gvr: gvr, ns: ns, name: name, tmpPath: tmpPath, original: raw, err: err}
	})
}

func (m *Model) deleteRowsCmd(rows []k8s.Row, opts k8s.DeleteOptions) tea.Cmd {
	return func() tea.Msg {
		var errs []string
		for _, r := range rows {
			id := r.Name
			if r.GVR == k8s.GVRPortForwards {
				id = r.UID
			}
			if err := m.provider.Delete(context.Background(), r.GVR, r.Namespace, id, opts); err != nil {
				errs = append(errs, r.Name+": "+err.Error())
			}
		}
		if len(errs) > 0 {
			return actionResultMsg{err: fmt.Errorf("%s", strings.Join(errs, "; ")), refresh: true}
		}
		if len(rows) == 1 {
			return actionResultMsg{okMsg: "Deleted " + rows[0].Kind + "/" + rows[0].Name, refresh: true}
		}
		return actionResultMsg{okMsg: fmt.Sprintf("Deleted %d resources", len(rows)), refresh: true}
	}
}

func (m *Model) rolloutRestartCmd(row *k8s.Row) tea.Cmd {
	if m.provider.IsReadOnly() {
		m.addToast(components.ToastWarn, "Read-only mode: restart disabled")
		return nil
	}
	gvr, ns, name, kind := row.GVR, row.Namespace, row.Name, row.Kind
	return func() tea.Msg {
		err := m.provider.RolloutRestart(context.Background(), gvr, ns, name)
		return actionResultMsg{okMsg: fmt.Sprintf("Rollout restarted %s/%s", kind, name), err: err, refresh: true}
	}
}

func (m *Model) triggerCronJobCmd(row *k8s.Row) tea.Cmd {
	if m.provider.IsReadOnly() {
		m.addToast(components.ToastWarn, "Read-only mode: trigger disabled")
		return nil
	}
	ns, name := row.Namespace, row.Name
	return func() tea.Msg {
		jobName, err := m.provider.TriggerCronJob(context.Background(), ns, name)
		return actionResultMsg{okMsg: "Triggered job " + jobName, err: err, refresh: true}
	}
}

func (m *Model) cordonNodeCmd(name string, cordon bool) tea.Cmd {
	if m.provider.IsReadOnly() {
		m.addToast(components.ToastWarn, "Read-only mode: cordon disabled")
		return nil
	}
	return func() tea.Msg {
		err := m.provider.CordonNode(context.Background(), name, cordon)
		verb := "Cordoned"
		if !cordon {
			verb = "Uncordoned"
		}
		return actionResultMsg{okMsg: verb + " node " + name, err: err, refresh: true}
	}
}

func (m *Model) drainNodeCmd(name string) tea.Cmd {
	if m.provider.IsReadOnly() {
		m.addToast(components.ToastWarn, "Read-only mode: drain disabled")
		return nil
	}
	return func() tea.Msg {
		evicted, err := m.provider.DrainNode(context.Background(), name)
		return actionResultMsg{okMsg: fmt.Sprintf("Drained node %s (%d pods evicted)", name, evicted), err: err, refresh: true}
	}
}

func (m *Model) loadPortsForModalCmd(row k8s.Row) tea.Cmd {
	return func() tea.Msg {
		ports, _ := m.provider.ResourcePorts(context.Background(), row.GVR, row.Namespace, row.Name)
		return portsLoadedMsg{row: row, ports: ports}
	}
}

func (m *Model) loadXRayCmd(gvr k8s.GVR, ns string) tea.Cmd {
	return func() tea.Msg {
		root, err := m.provider.XRay(context.Background(), gvr, ns)
		return xrayLoadedMsg{root: root, err: err}
	}
}

func (m *Model) loadPulseCmd() tea.Cmd {
	ns := m.namespace
	return func() tea.Msg {
		snap, err := m.provider.Pulse(context.Background(), ns)
		return pulseLoadedMsg{snap: snap, err: err}
	}
}

func (m *Model) reapplyTheme() {
	if fr := m.top(); fr != nil {
		if fr.Kind == ScreenText && fr.TextView != nil {
			fr.TextView.ReapplyTheme(m.theme)
		}
		if fr.Kind == ScreenLogs && fr.LogView != nil {
			fr.LogView.Rebuild(m.theme)
		}
	}
	if m.inspector.Open {
		m.inspector.RefreshContent(m.theme)
	}
}

func (m *Model) cleanup() {
	m.stopLogStream()
	if m.watchCancel != nil {
		m.watchCancel()
	}
	_ = m.provider.Close()
}

// --- Rendering ---

func (m *Model) breadcrumbs() []string {
	crumbs := make([]string, 0, len(m.stack)+1)
	if m.info.Context != "" {
		crumbs = append(crumbs, m.info.Context)
	}
	for _, fr := range m.stack {
		crumbs = append(crumbs, fr.Crumb)
	}
	return crumbs
}

func (m *Model) tableFooterHints(fr *ScreenFrame) []layout.KeyHint {
	switch fr.GVR {
	case k8s.GVRPods:
		return []layout.KeyHint{
			{Key: "enter", Desc: "containers"},
			{Key: "l", Desc: "logs"},
			{Key: "s", Desc: "shell"},
			{Key: "y", Desc: "yaml"},
			{Key: "d", Desc: "describe"},
			{Key: "F", Desc: "pf"},
			{Key: "tab", Desc: "inspector"},
			{Key: "/", Desc: "filter"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRDeployments, k8s.GVRStatefulSets:
		return []layout.KeyHint{
			{Key: "enter", Desc: "pods"},
			{Key: "s", Desc: "scale"},
			{Key: "r", Desc: "restart"},
			{Key: "y", Desc: "yaml"},
			{Key: "d", Desc: "describe"},
			{Key: "e", Desc: "edit"},
			{Key: "tab", Desc: "inspector"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRNodes:
		return []layout.KeyHint{
			{Key: "enter", Desc: "pods"},
			{Key: "c", Desc: "cordon"},
			{Key: "u", Desc: "uncordon"},
			{Key: "D", Desc: "drain"},
			{Key: "s", Desc: "shell"},
			{Key: "d", Desc: "describe"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRSecrets:
		return []layout.KeyHint{
			{Key: "x", Desc: "decode"},
			{Key: "y", Desc: "yaml"},
			{Key: "d", Desc: "describe"},
			{Key: "e", Desc: "edit"},
			{Key: "ctrl+d", Desc: "delete"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRCronJobs:
		return []layout.KeyHint{
			{Key: "enter", Desc: "jobs"},
			{Key: "t", Desc: "trigger"},
			{Key: "y", Desc: "yaml"},
			{Key: "d", Desc: "describe"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRContexts:
		return []layout.KeyHint{
			{Key: "enter", Desc: "switch ctx"},
			{Key: "esc", Desc: "back"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	case k8s.GVRPortForwards:
		return []layout.KeyHint{
			{Key: "ctrl+d", Desc: "stop forward"},
			{Key: "esc", Desc: "back"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	default:
		return []layout.KeyHint{
			{Key: "enter", Desc: "open"},
			{Key: "y", Desc: "yaml"},
			{Key: "d", Desc: "describe"},
			{Key: "e", Desc: "edit"},
			{Key: "ctrl+d", Desc: "delete"},
			{Key: "tab", Desc: "inspector"},
			{Key: "/", Desc: "filter"},
			{Key: ":", Desc: "cmd"},
			{Key: "?", Desc: "help"},
		}
	}
}

func (m *Model) renderTableArea(fr *ScreenFrame) string {
	tbl := fr.Table
	nsDisp := fr.ListOpts.Namespace
	if nsDisp == "" || nsDisp == "all" {
		nsDisp = "all"
	}
	title := tbl.Data.Title
	if title == "" {
		title = fr.Crumb
	}

	topLeft := m.theme.PanelTitle.Render(title) + " " +
		m.theme.DimText.Render("("+nsDisp+")") + " " +
		m.theme.BoldText.Render(fmt.Sprintf("[%d]", len(tbl.Filtered)))

	var badges []string
	badges = append(badges, m.theme.DimText.Render("Sort: "+tbl.SortLabel()))
	if tbl.FilterQuery != "" {
		badges = append(badges, m.theme.FilterMatch.Render("/"+tbl.FilterQuery))
	}
	if tbl.UnhealthyOnly {
		badges = append(badges, m.theme.WarningText.Render("unhealthy"))
	}
	if tbl.Wide {
		badges = append(badges, m.theme.InfoText.Render("wide"))
	}
	if fr.ListOpts.LabelSelector != "" {
		badges = append(badges, m.theme.AccentText.Render("-l "+fr.ListOpts.LabelSelector))
	}
	topRight := strings.Join(badges, m.theme.TopBarSep.Render(" · "))

	bottomLeft := ""
	if tbl.MarkedCount() > 0 {
		bottomLeft = m.theme.TableRowMarked.Render(fmt.Sprintf("◆ %d selected (Ctrl-d delete · Esc clear)", tbl.MarkedCount()))
	}
	bottomRight := ""
	if len(tbl.Filtered) > 0 {
		bottomRight = m.theme.DimText.Render(fmt.Sprintf("%d/%d", tbl.Cursor+1, len(tbl.Filtered)))
	}

	bh := m.bodyHeight()
	if m.inspector.Open && m.width >= 110 {
		tableW := int(float64(m.width) * 0.58)
		leftPane := layout.RenderPanel(topLeft, topRight, bottomLeft, bottomRight, tbl.View(m.theme), tableW, bh, !m.inspector.Focused, m.theme)
		rightPane := m.inspector.View(m.theme)
		return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)
	}
	if m.inspector.Open {
		tableH := int(float64(bh) * 0.55)
		topPane := layout.RenderPanel(topLeft, topRight, bottomLeft, bottomRight, tbl.View(m.theme), m.width, tableH, !m.inspector.Focused, m.theme)
		botPane := m.inspector.View(m.theme)
		return lipgloss.JoinVertical(lipgloss.Left, topPane, botPane)
	}
	return layout.RenderPanel(topLeft, topRight, bottomLeft, bottomRight, tbl.View(m.theme), m.width, bh, true, m.theme)
}

// View renders the full Bubble Tea v2 screen with declarative AltScreen, MouseMode, WindowTitle, and Lip Gloss v2 Compositor layers.
func (m *Model) View() tea.View {
	topBar := layout.RenderTopBar(layout.TopBarState{
		Info:          m.info,
		Namespace:     m.namespace,
		IsProd:        m.cfg.IsProdContext(m.info.Context),
		Compact:       m.compactHeader,
		Breadcrumbs:   m.breadcrumbs(),
		FavoriteNs:    m.cfg.FavoritesForContext(m.info.Context),
		ActivePFCount: len(m.provider.PortForwards()),
		WatchPulsing:  m.watchPulsing,
	}, m.width, m.theme)

	fr := m.top()
	var mainBody string
	var footer string

	if fr != nil {
		switch fr.Kind {
		case ScreenTable:
			mainBody = m.renderTableArea(fr)
			if m.filterBar.Active {
				footer = m.filterBar.View(len(fr.Table.Filtered), len(fr.Table.Data.Rows), m.width, m.theme)
			} else {
				footer = layout.RenderFooter(m.tableFooterHints(fr), "", m.width, m.theme)
			}
		case ScreenText:
			mainBody = fr.TextView.View(m.theme)
			footer = layout.RenderFooter(fr.TextView.FooterHints(), "", m.width, m.theme)
		case ScreenLogs:
			mainBody = fr.LogView.View(m.theme)
			footer = layout.RenderFooter(fr.LogView.FooterHints(), "", m.width, m.theme)
		case ScreenXRay:
			mainBody = fr.XRayView.View(m.theme)
			footer = layout.RenderFooter(fr.XRayView.FooterHints(), "", m.width, m.theme)
		case ScreenPulse:
			mainBody = fr.PulseView.View(m.theme)
			footer = layout.RenderFooter(fr.PulseView.FooterHints(), "", m.width, m.theme)
		}
	}

	base := topBar + "\n" + mainBody + "\n" + footer

	// Compose floating Z-ordered layers via Lip Gloss v2 Compositor
	var overlays []layout.OverlaySpec
	if m.palette.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.palette.View(m.width, m.theme),
			Position: layout.OverlayTopCenter,
		})
	}
	if m.helpModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.helpModal.View(m.width, m.height, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if m.deleteModal != nil && m.deleteModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.deleteModal.View(m.width, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if m.scaleModal != nil && m.scaleModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.scaleModal.View(m.width, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if m.pfModal != nil && m.pfModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.pfModal.View(m.width, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if m.themeModal != nil && m.themeModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.themeModal.View(m.width, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if m.aliasModal != nil && m.aliasModal.Active {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  m.aliasModal.View(m.width, m.height, m.theme),
			Position: layout.OverlayCenter,
		})
	}
	if len(m.toasts) > 0 {
		overlays = append(overlays, layout.OverlaySpec{
			Content:  components.RenderToasts(m.toasts, m.theme),
			Position: layout.OverlayBottomRight,
		})
	}

	screen := layout.ComposeLayers(base, m.width, m.height, overlays...)

	v := tea.NewView(screen)
	v.AltScreen = true
	if m.cfg.MouseEnabled {
		v.MouseMode = tea.MouseModeCellMotion
	}
	ctxTitle := m.info.Context
	if ctxTitle == "" {
		ctxTitle = "k1s"
	} else {
		ctxTitle = "k1s · " + ctxTitle
	}
	v.WindowTitle = ctxTitle
	return v
}
