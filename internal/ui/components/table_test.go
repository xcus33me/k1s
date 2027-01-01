package components

import (
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

func sampleTableData() k8s.TableData {
	return k8s.TableData{
		GVR:       k8s.GVRPods,
		Title:     "Pods",
		Namespace: "payments",
		Columns: []k8s.ColumnDef{
			{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
			{Name: "READY", MinWidth: 6, RightAlign: true, Priority: 1},
			{Name: "STATUS", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
			{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
			{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2, SortKey: "cpu"},
			{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		},
		Rows: []k8s.Row{
			{
				UID: "1", Name: "billing-api-ok", Namespace: "payments", Kind: "Pod", GVR: k8s.GVRPods,
				Cells: []string{"billing-api-ok", "2/2", "Running", "0", "120m", "2d"},
				Status: k8s.StatusOK, StatusText: "Running", Age: 48 * time.Hour,
				SortValues: map[string]any{"name": "billing-api-ok", "status": "Running", "restarts": int64(0), "cpu": int64(120), "age": int64(48 * time.Hour)},
			},
			{
				UID: "2", Name: "billing-api-crash", Namespace: "payments", Kind: "Pod", GVR: k8s.GVRPods,
				Cells: []string{"billing-api-crash", "1/2", "CrashLoopBackOff", "14", "490m", "12m"},
				Status: k8s.StatusError, StatusText: "CrashLoopBackOff", Age: 12 * time.Minute,
				SortValues: map[string]any{"name": "billing-api-crash", "status": "CrashLoopBackOff", "restarts": int64(14), "cpu": int64(490), "age": int64(12 * time.Minute)},
			},
			{
				UID: "3", Name: "checkout-pending", Namespace: "payments", Kind: "Pod", GVR: k8s.GVRPods,
				Cells: []string{"checkout-pending", "0/1", "Pending", "0", "0m", "30s"},
				Status: k8s.StatusPending, StatusText: "Pending", Age: 30 * time.Second,
				SortValues: map[string]any{"name": "checkout-pending", "status": "Pending", "restarts": int64(0), "cpu": int64(0), "age": int64(30 * time.Second)},
			},
		},
	}
}

func TestResourceTableFilterAndSort(t *testing.T) {
	tbl := NewResourceTable()
	tbl.Width = 100
	tbl.Height = 20
	tbl.SetData(sampleTableData())

	if len(tbl.Filtered) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(tbl.Filtered))
	}

	// Sort by restarts (default descending)
	tbl.SetSort("restarts")
	if tbl.Filtered[0].Name != "billing-api-crash" {
		t.Fatalf("expected crash pod first when sorting by restarts, got %s", tbl.Filtered[0].Name)
	}

	// Filter substring
	tbl.SetFilter("checkout")
	if len(tbl.Filtered) != 1 || tbl.Filtered[0].Name != "checkout-pending" {
		t.Fatalf("expected checkout-pending, got %+v", tbl.Filtered)
	}

	// Inverse filter
	tbl.SetFilter("!billing")
	if len(tbl.Filtered) != 1 || tbl.Filtered[0].Name != "checkout-pending" {
		t.Fatalf("inverse filter failed, got %d rows", len(tbl.Filtered))
	}

	// Regex filter
	tbl.SetFilter("/crash|pending")
	if len(tbl.Filtered) != 2 {
		t.Fatalf("regex filter expected 2 rows, got %d", len(tbl.Filtered))
	}

	// Unhealthy only
	tbl.SetFilter("")
	tbl.ToggleUnhealthy()
	if len(tbl.Filtered) != 2 {
		t.Fatalf("unhealthy filter expected 2 rows, got %d", len(tbl.Filtered))
	}
}

func TestResourceTableResponsiveWidth(t *testing.T) {
	th := theme.ByName("catppuccin-mocha")
	for _, w := range []int{60, 80, 120, 160} {
		tbl := NewResourceTable()
		tbl.Width = w
		tbl.Height = 14
		tbl.SetData(sampleTableData())
		out := tbl.View(th)
		if got := lipgloss.Width(out); got > w {
			t.Errorf("width %d: rendered table width %d exceeds available width", w, got)
		}
	}
}

func TestParseCommandLine(t *testing.T) {
	tests := []struct {
		in     string
		cmd    string
		ns     string
		labels string
	}{
		{":po kube-system", "po", "kube-system", ""},
		{":deploy -A", "deploy", "all", ""},
		{":pod -l app=billing-api", "pod", "", "app=billing-api"},
		{"pod app=web,tier=edge", "pod", "", "app=web,tier=edge"},
		{":theme tokyo-night", "theme", "", ""},
	}
	for _, tc := range tests {
		got := ParseCommandLine(tc.in)
		if got == nil {
			t.Fatalf("%q: got nil", tc.in)
		}
		if got.Command != tc.cmd || got.Namespace != tc.ns || got.LabelSelector != tc.labels {
			t.Errorf("%q: got (%q, ns=%q, l=%q), want (%q, ns=%q, l=%q)",
				tc.in, got.Command, got.Namespace, got.LabelSelector, tc.cmd, tc.ns, tc.labels)
		}
	}
}
