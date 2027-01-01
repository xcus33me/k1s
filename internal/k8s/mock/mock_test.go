package mock

import (
	"context"
	"testing"
	"time"

	"k1s/internal/k8s"
)

func TestMockProviderMutationsAndStreams(t *testing.T) {
	ctx := context.Background()
	p := New(false)
	defer p.Close()

	// ClusterInfo
	info, err := p.ClusterInfo(ctx)
	if err != nil || !info.Connected || !info.IsDemo {
		t.Fatalf("unexpected ClusterInfo: %+v, err=%v", info, err)
	}

	// Scale deployment
	if err := p.Scale(ctx, k8s.GVRDeployments, "payments", "billing-api", 5); err != nil {
		t.Fatalf("Scale failed: %v", err)
	}
	deps, _ := p.List(ctx, k8s.GVRDeployments, k8s.ListOptions{Namespace: "payments"})
	foundScaled := false
	for _, r := range deps.Rows {
		if r.Name == "billing-api" && r.Extra["replicas"] == int32(5) {
			foundScaled = true
		}
	}
	if !foundScaled {
		t.Fatal("expected billing-api replicas to be 5 after Scale")
	}

	// Trigger CronJob
	jobName, err := p.TriggerCronJob(ctx, "payments", "ledger-reconcile")
	if err != nil || jobName == "" {
		t.Fatalf("TriggerCronJob failed: job=%q err=%v", jobName, err)
	}

	// Cordon & Uncordon Node
	if err := p.CordonNode(ctx, "worker-eu-02", true); err != nil {
		t.Fatalf("CordonNode failed: %v", err)
	}
	if err := p.CordonNode(ctx, "worker-eu-02", false); err != nil {
		t.Fatalf("Uncordon failed: %v", err)
	}

	// Secret Decode
	kvs, err := p.DecodeSecret(ctx, "payments", "stripe-api-credentials")
	if err != nil || len(kvs) == 0 {
		t.Fatalf("DecodeSecret failed: %v, len=%d", err, len(kvs))
	}

	// Port-Forward lifecycle
	sess, err := p.StartPortForward(ctx, k8s.PortForwardSpec{
		Namespace: "payments", ResourceKind: "Pod", ResourceName: "billing-api-7d9f4-9m2q1",
		LocalPort: 18080, RemotePort: 8080,
	})
	if err != nil || len(p.PortForwards()) != 1 {
		t.Fatalf("StartPortForward failed: sess=%+v err=%v", sess, err)
	}
	if err := p.StopPortForward(sess.ID); err != nil || len(p.PortForwards()) != 0 {
		t.Fatalf("StopPortForward failed: err=%v len=%d", err, len(p.PortForwards()))
	}

	// StreamLogs
	logCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ch, err := p.StreamLogs(logCtx, k8s.LogOptions{Namespace: "payments", Pod: "billing-api-7d9f4-xk2p9", Follow: false})
	if err != nil {
		t.Fatalf("StreamLogs failed: %v", err)
	}
	count := 0
	for range ch {
		count++
	}
	if count == 0 {
		t.Fatal("expected demo log lines, got 0")
	}

	// XRay, Pulse & Helm
	xr, err := p.XRay(ctx, k8s.GVRDeployments, "payments")
	if err != nil || xr == nil || len(xr.Children) == 0 {
		t.Fatalf("XRay failed: %+v err=%v", xr, err)
	}
	pulse, err := p.Pulse(ctx, "payments")
	if err != nil || len(pulse.Workloads) == 0 {
		t.Fatalf("Pulse failed: %v", err)
	}
	rels, err := p.HelmReleases(ctx, "all")
	if err != nil || len(rels) == 0 {
		t.Fatalf("HelmReleases failed: %v", err)
	}

	// Read-only enforcement
	ro := New(true)
	if err := ro.Delete(ctx, k8s.GVRPods, "payments", "billing-api-7d9f4-9m2q1", k8s.DeleteOptions{}); err == nil {
		t.Fatal("expected read-only provider to reject Delete")
	}
}
