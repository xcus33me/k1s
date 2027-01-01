package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"k1s/internal/config"
	"k1s/internal/k8s"
	"k1s/internal/k8s/mock"
	"k1s/internal/ui/components"
)

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "ctrl+d":
		return tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	case "ctrl+e":
		return tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}
	case "ctrl+z":
		return tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl}
	default:
		r := []rune(s)
		return tea.KeyPressMsg{Code: r[0], Text: s}
	}
}

func runSyncCmd(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			runSyncCmd(m, c)
		}
		return
	}
	// Skip blocking watch/tick/log-loop commands in synchronous unit tests
	switch msg.(type) {
	case watchPulseMsg, tickMsg:
		return
	}
	_, next := m.Update(msg)
	if next != nil {
		// Only resolve immediate non-blocking commands (table/doc/summary/pulse/xray)
		switch msg.(type) {
		case tableLoadedMsg, inspectorSummaryMsg, inspectorYAMLMsg, docLoadedMsg, xrayLoadedMsg, pulseLoadedMsg, actionResultMsg:
			return
		}
	}
}

func TestAppEndToEndWorkflows(t *testing.T) {
	prov := mock.New(false)
	defer prov.Close()
	cfg := config.Default()
	m := New(prov, cfg, Options{InitialNamespace: "payments"})

	// 1. Resize & initial load
	_, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 38})
	info, _ := prov.ClusterInfo(context.Background())
	_, _ = m.Update(clusterInfoMsg{info: info})
	data, _ := prov.List(context.Background(), k8s.GVRPods, k8s.ListOptions{Namespace: "payments"})
	_, _ = m.Update(tableLoadedMsg{gen: m.tableGen, data: data})

	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, "k1s") || !strings.Contains(plain, "prod-eu-west") || !strings.Contains(plain, "billing-api") {
		t.Fatalf("main screen missing expected content:\n%s", plain)
	}
	if h := lipgloss.Height(m.View().Content); h != 38 {
		t.Errorf("expected exact screen height 38, got %d", h)
	}

	// 2. Toggle Split Inspector Drawer (Tab)
	_, cmd := m.Update(keyMsg("tab"))
	runSyncCmd(m, cmd)
	if !m.inspector.Open {
		t.Fatal("expected Inspector Drawer to open on Tab")
	}
	plainInsp := ansi.Strip(m.View().Content)
	if !strings.Contains(plainInsp, "Inspector:") || !strings.Contains(plainInsp, "Summary") {
		t.Fatalf("inspector drawer not rendered:\n%s", plainInsp)
	}

	// Close inspector before modal tests
	_, _ = m.Update(keyMsg("tab"))

	// 3. Open YAML view (y) and pop back (Esc)
	_, cmd = m.Update(keyMsg("y"))
	runSyncCmd(m, cmd)
	if m.top().Kind != ScreenText {
		t.Fatalf("expected ScreenText after pressing y, got %v", m.top().Kind)
	}
	plainYAML := ansi.Strip(m.View().Content)
	if !strings.Contains(plainYAML, "apiVersion: v1") || !strings.Contains(plainYAML, "YAML") {
		t.Fatalf("YAML viewer missing manifest content:\n%s", plainYAML)
	}
	_, _ = m.Update(keyMsg("esc"))
	if m.top().Kind != ScreenTable {
		t.Fatalf("expected Esc to return to ScreenTable, got %v", m.top().Kind)
	}

	// 4. Floating Command Palette (:) -> :pulse -> check dashboard
	_, _ = m.Update(keyMsg(":"))
	if !m.palette.Active {
		t.Fatal("expected Command Palette to open on ':'")
	}
	palPlain := ansi.Strip(m.View().Content)
	if !strings.Contains(palPlain, "Command Palette") {
		t.Fatalf("Command Palette overlay not composited:\n%s", palPlain)
	}
	for _, ch := range "pulse" {
		_, _ = m.Update(keyMsg(string(ch)))
	}
	_, cmd = m.Update(keyMsg("enter"))
	runSyncCmd(m, cmd)
	if m.top().Kind != ScreenPulse {
		t.Fatalf("expected ScreenPulse after :pulse, got %v", m.top().Kind)
	}
	pulsePlain := ansi.Strip(m.View().Content)
	if !strings.Contains(pulsePlain, "Cluster Pulse") || !strings.Contains(pulsePlain, "Top CPU Consumers") {
		t.Fatalf("Pulse dashboard missing expected sections:\n%s", pulsePlain)
	}
	_, _ = m.Update(keyMsg("esc"))

	// 5. XRay tree (:xray)
	cmd = m.executeCommand(components.ParseCommandLine("xray"))
	runSyncCmd(m, cmd)
	if m.top().Kind != ScreenXRay {
		t.Fatalf("expected ScreenXRay, got %v", m.top().Kind)
	}
	xrayPlain := ansi.Strip(m.View().Content)
	if !strings.Contains(xrayPlain, "XRay Dependency Tree") || !strings.Contains(xrayPlain, "billing-api") {
		t.Fatalf("XRay tree missing expected nodes:\n%s", xrayPlain)
	}
	_, _ = m.Update(keyMsg("esc"))

	// 6. Delete Modal shows PRODUCTION warning in prod-eu-west
	_, _ = m.Update(keyMsg("ctrl+d"))
	if m.deleteModal == nil || !m.deleteModal.Active {
		t.Fatal("expected DeleteModal to open on ctrl+d")
	}
	delPlain := ansi.Strip(m.View().Content)
	if !strings.Contains(delPlain, "PRODUCTION CONTEXT") {
		t.Fatalf("Delete modal missing prod safety warning:\n%s", delPlain)
	}
	_, _ = m.Update(keyMsg("esc"))

	// 7. Live Theme Switcher (:theme -> down -> enter)
	cmd = m.executeCommand(components.ParseCommandLine("theme"))
	runSyncCmd(m, cmd)
	if m.themeModal == nil || !m.themeModal.Active {
		t.Fatal("expected ThemeModal to open")
	}
	_, _ = m.Update(keyMsg("down"))
	if m.theme.Palette.Name != "tokyo-night" {
		t.Errorf("expected live preview to switch to tokyo-night, got %s", m.theme.Palette.Name)
	}
	_, _ = m.Update(keyMsg("esc"))
	if m.theme.Palette.Name != "catppuccin-mocha" {
		t.Errorf("expected Esc to revert theme to catppuccin-mocha, got %s", m.theme.Palette.Name)
	}

	// 8. Responsive rendering check across compact 80x24 and ultrawide 180x48
	for _, sz := range [][2]int{{80, 24}, {120, 36}, {180, 48}} {
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		view := m.View().Content
		if gotH := lipgloss.Height(view); gotH != sz[1] {
			t.Errorf("size %dx%d: rendered height %d != %d", sz[0], sz[1], gotH, sz[1])
		}
	}
}
