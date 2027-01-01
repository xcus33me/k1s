package components

import (
	"fmt"
	"testing"
	"time"

	"k1s/internal/k8s"
	"k1s/internal/theme"
)

func makeLargePodTable(n int) k8s.TableData {
	rows := make([]k8s.Row, n)
	statuses := []struct {
		text string
		lvl  k8s.StatusLevel
	}{
		{"Running", k8s.StatusOK},
		{"Running", k8s.StatusOK},
		{"Running", k8s.StatusOK},
		{"Pending", k8s.StatusPending},
		{"CrashLoopBackOff", k8s.StatusError},
		{"Completed", k8s.StatusCompleted},
	}
	for i := 0; i < n; i++ {
		st := statuses[i%len(statuses)]
		name := fmt.Sprintf("svc-worker-%04d-7d9f4-xk%02d", i, i%99)
		ns := fmt.Sprintf("ns-%02d", i%12)
		cpu := int64((i * 17) % 1200)
		mem := int64(((i * 31) % 2048) * 1024 * 1024)
		age := time.Duration(i+1) * time.Minute
		rows[i] = k8s.Row{
			UID: fmt.Sprintf("uid-%d", i), Name: name, Namespace: ns, Kind: "Pod", GVR: k8s.GVRPods,
			Cells:  []string{ns, name, "2/2", st.text, fmt.Sprintf("%d", i%5), k8s.FormatMillicores(cpu), k8s.FormatBytes(mem), k8s.FormatAge(age)},
			Status: st.lvl, StatusText: st.text, Age: age,
			SortValues: map[string]any{"namespace": ns, "name": name, "status": st.text, "restarts": int64(i % 5), "cpu": cpu, "mem": mem, "age": int64(age)},
		}
	}
	return k8s.TableData{
		GVR: k8s.GVRPods, Title: "Pods", Namespace: "all",
		Columns: []k8s.ColumnDef{
			{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"},
			{Name: "NAME", MinWidth: 28, Priority: 1, SortKey: "name"},
			{Name: "READY", MinWidth: 6, RightAlign: true, Priority: 1},
			{Name: "STATUS", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
			{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
			{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2, SortKey: "cpu"},
			{Name: "MEM", MinWidth: 8, RightAlign: true, Priority: 2, SortKey: "mem"},
			{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		},
		Rows: rows,
	}
}

func BenchmarkResourceTableRender2000Pods(b *testing.B) {
	th := theme.ByName("catppuccin-mocha")
	tbl := NewResourceTable()
	tbl.Width = 140
	tbl.Height = 40
	tbl.SetData(makeLargePodTable(2000))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tbl.View(th)
	}
}

func BenchmarkResourceTableFilter2000Pods(b *testing.B) {
	tbl := NewResourceTable()
	tbl.Width = 140
	tbl.Height = 40
	tbl.SetData(makeLargePodTable(2000))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tbl.SetFilter("worker-04")
	}
}
