package app

import (
	"context"
	"fmt"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"k1s/internal/config"
	"k1s/internal/k8s"
	"k1s/internal/k8s/mock"
	"k1s/internal/ui/components"
)

func TestVisualFrames(t *testing.T) {
	if os.Getenv("K1S_DUMP_PREVIEW") == "" {
		t.Skip("set K1S_DUMP_PREVIEW=1 to print rendered TUI frames")
	}

	prov := mock.New(false)
	defer prov.Close()
	cfg := config.Default()
	m := New(prov, cfg, Options{InitialNamespace: "payments"})

	_, _ = m.Update(tea.WindowSizeMsg{Width: 132, Height: 30})
	info, _ := prov.ClusterInfo(context.Background())
	_, _ = m.Update(clusterInfoMsg{info: info})
	data, _ := prov.List(context.Background(), k8s.GVRPods, k8s.ListOptions{Namespace: "payments"})
	_, _ = m.Update(tableLoadedMsg{gen: m.tableGen, data: data})

	dump := func(label string) {
		fmt.Printf("\n================ %s ================\n%s\n", label, ansi.Strip(m.View().Content))
	}

	// Move cursor to CrashLoopBackOff pod for rich preview
	_, _ = m.Update(keyMsg("j"))
	dump("MAIN TABLE (PODS)")

	// Open Split Inspector Drawer
	_, cmd := m.Update(keyMsg("tab"))
	runSyncCmd(m, cmd)
	dump("PODS + SPLIT INSPECTOR DRAWER")

	// Open Floating Command Palette over split view
	_, _ = m.Update(keyMsg(":"))
	for _, r := range "dep" {
		_, _ = m.Update(keyMsg(string(r)))
	}
	dump("FLOATING COMMAND PALETTE")
	_, _ = m.Update(keyMsg("esc"))
	_, _ = m.Update(keyMsg("tab"))

	// Open Pulse Dashboard
	cmd = m.executeCommand(components.ParseCommandLine("pulse"))
	runSyncCmd(m, cmd)
	dump("CLUSTER PULSE DASHBOARD")
	_, _ = m.Update(keyMsg("esc"))

	// Open XRay Tree
	cmd = m.executeCommand(components.ParseCommandLine("xray"))
	runSyncCmd(m, cmd)
	dump("XRAY DEPENDENCY TREE")
}
