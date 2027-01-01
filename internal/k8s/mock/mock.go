package mock

import (
	"context"
	"encoding/base64"
	"fmt"
	"math/rand"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"k1s/internal/k8s"
)

type mockPod struct {
	UID         string
	Name        string
	Namespace   string
	Status      string
	StatusLevel k8s.StatusLevel
	Reason      string
	Ready       int
	Total       int
	Restarts    int32
	CPUm        int64
	MEMBytes    int64
	IP          string
	Node        string
	OwnerKind   string
	OwnerName   string
	Age         time.Duration
	Labels      map[string]string
	Annotations map[string]string
	Containers  []k8s.ContainerInfo
	YAMLOverride string
}

type mockDeployment struct {
	UID       string
	Name      string
	Namespace string
	Ready     int32
	Desired   int32
	UpToDate  int32
	Available int32
	Age       time.Duration
	Image     string
	Labels    map[string]string
}

type mockNode struct {
	Name          string
	Role          string
	Status        string
	Unschedulable bool
	Version       string
	InternalIP    string
	OS            string
	Kernel        string
	CPUm          int64
	CPUCapM       int64
	MEMBytes      int64
	MEMCapBytes   int64
	Pods          int
	Age           time.Duration
	Labels        map[string]string
}

type mockService struct {
	Name       string
	Namespace  string
	Type       string
	ClusterIP  string
	ExternalIP string
	Ports      []k8s.PortInfo
	Selector   map[string]string
	Age        time.Duration
}

type mockSecret struct {
	Name      string
	Namespace string
	Type      string
	Data      map[string]string // raw unencoded values; base64 encoded in YAML
	Age       time.Duration
}

type mockConfigMap struct {
	Name      string
	Namespace string
	Data      map[string]string
	Age       time.Duration
}

type mockCronJob struct {
	Name      string
	Namespace string
	Schedule  string
	Suspend   bool
	Active    int
	LastRun   time.Duration
	Age       time.Duration
}

type mockJob struct {
	Name        string
	Namespace   string
	Completions string
	Duration    string
	Status      string
	Level       k8s.StatusLevel
	OwnerCron   string
	Age         time.Duration
}

// Provider is an interactive in-memory Kubernetes cluster for --demo mode and UI testing.
type Provider struct {
	mu          sync.RWMutex
	readOnly    bool
	currentCtx  string
	contexts    []k8s.ContextInfo
	namespaces  []string
	pods        []*mockPod
	deployments []*mockDeployment
	nodes       []*mockNode
	services    []*mockService
	secrets     []*mockSecret
	configMaps  []*mockConfigMap
	cronJobs    []*mockCronJob
	jobs        []*mockJob
	events      []k8s.EventInfo
	helm        []k8s.HelmRelease
	portFwds    []*k8s.PortForwardSession
	watchers    []chan k8s.WatchEvent
	resources   []k8s.ResourceMeta
	nextPFID    int
}

// New creates a realistic pre-populated Demo Kubernetes cluster.
func New(readOnly bool) *Provider {
	p := &Provider{
		readOnly:   readOnly,
		currentCtx: "prod-eu-west",
		contexts: []k8s.ContextInfo{
			{Name: "prod-eu-west", Cluster: "eks-eu-west-1-prod", User: "admin@prod", Namespace: "payments", Current: true},
			{Name: "staging-us-east", Cluster: "gke-us-east4-staging", User: "dev@staging", Namespace: "default", Current: false},
			{Name: "dev-local", Cluster: "kind-k1s-dev", User: "kind-admin", Namespace: "default", Current: false},
		},
		namespaces: []string{"payments", "default", "kube-system", "observability", "ingress-nginx"},
		resources:  k8s.BuiltinResources(),
	}
	p.seed()
	return p
}

func (p *Provider) seed() {
	const mi = 1024 * 1024
	const gi = 1024 * mi

	p.nodes = []*mockNode{
		{Name: "worker-eu-01", Role: "control-plane", Status: "Ready", Version: "v1.32.4", InternalIP: "10.24.0.10", OS: "Ubuntu 24.04 LTS", Kernel: "6.8.0-49-generic", CPUm: 1420, CPUCapM: 4000, MEMBytes: 9 * gi, MEMCapBytes: 16 * gi, Pods: 18, Age: 94 * 24 * time.Hour, Labels: map[string]string{"topology.kubernetes.io/zone": "eu-west-1a", "node-role.kubernetes.io/control-plane": ""}},
		{Name: "worker-eu-02", Role: "worker", Status: "Ready", Version: "v1.32.4", InternalIP: "10.24.1.12", OS: "Ubuntu 24.04 LTS", Kernel: "6.8.0-49-generic", CPUm: 3850, CPUCapM: 8000, MEMBytes: 22 * gi, MEMCapBytes: 32 * gi, Pods: 42, Age: 61 * 24 * time.Hour, Labels: map[string]string{"topology.kubernetes.io/zone": "eu-west-1a", "workload": "general"}},
		{Name: "worker-eu-03", Role: "worker", Status: "Ready", Version: "v1.32.4", InternalIP: "10.24.1.15", OS: "Ubuntu 24.04 LTS", Kernel: "6.8.0-49-generic", CPUm: 2910, CPUCapM: 8000, MEMBytes: 19 * gi, MEMCapBytes: 32 * gi, Pods: 35, Age: 61 * 24 * time.Hour, Labels: map[string]string{"topology.kubernetes.io/zone": "eu-west-1b", "workload": "general"}},
		{Name: "worker-eu-04", Role: "worker", Status: "Ready", Version: "v1.32.4", InternalIP: "10.24.1.18", OS: "Ubuntu 24.04 LTS", Kernel: "6.8.0-49-generic", CPUm: 6120, CPUCapM: 8000, MEMBytes: 28 * gi, MEMCapBytes: 32 * gi, Pods: 49, Age: 30 * 24 * time.Hour, Labels: map[string]string{"topology.kubernetes.io/zone": "eu-west-1c", "workload": "payments"}},
	}

	p.deployments = []*mockDeployment{
		{UID: "dep-1", Name: "billing-api", Namespace: "payments", Ready: 2, Desired: 3, UpToDate: 3, Available: 2, Age: 14 * 24 * time.Hour, Image: "ghcr.io/acme/billing-api:v2.18.4", Labels: map[string]string{"app": "billing-api", "tier": "backend"}},
		{UID: "dep-2", Name: "checkout-svc", Namespace: "payments", Ready: 2, Desired: 2, UpToDate: 2, Available: 2, Age: 21 * 24 * time.Hour, Image: "ghcr.io/acme/checkout:v4.3.1", Labels: map[string]string{"app": "checkout-svc", "tier": "backend"}},
		{UID: "dep-3", Name: "stripe-webhook", Namespace: "payments", Ready: 2, Desired: 2, UpToDate: 2, Available: 2, Age: 9 * 24 * time.Hour, Image: "ghcr.io/acme/stripe-wh:v1.9.0", Labels: map[string]string{"app": "stripe-webhook", "tier": "edge"}},
		{UID: "dep-4", Name: "web-frontend", Namespace: "default", Ready: 3, Desired: 3, UpToDate: 3, Available: 3, Age: 7 * 24 * time.Hour, Image: "ghcr.io/acme/web:v5.12.0", Labels: map[string]string{"app": "web-frontend", "tier": "frontend"}},
		{UID: "dep-5", Name: "auth-gateway", Namespace: "default", Ready: 2, Desired: 2, UpToDate: 2, Available: 2, Age: 32 * 24 * time.Hour, Image: "ghcr.io/acme/auth:v3.4.2", Labels: map[string]string{"app": "auth-gateway", "tier": "security"}},
		{UID: "dep-6", Name: "coredns", Namespace: "kube-system", Ready: 2, Desired: 2, UpToDate: 2, Available: 2, Age: 94 * 24 * time.Hour, Image: "registry.k8s.io/coredns/coredns:v1.11.3", Labels: map[string]string{"k8s-app": "kube-dns"}},
		{UID: "dep-7", Name: "grafana", Namespace: "observability", Ready: 1, Desired: 1, UpToDate: 1, Available: 1, Age: 18 * 24 * time.Hour, Image: "grafana/grafana:11.4.0", Labels: map[string]string{"app.kubernetes.io/name": "grafana"}},
		{UID: "dep-8", Name: "ingress-controller", Namespace: "ingress-nginx", Ready: 2, Desired: 2, UpToDate: 2, Available: 2, Age: 45 * 24 * time.Hour, Image: "registry.k8s.io/ingress-nginx/controller:v1.12.0", Labels: map[string]string{"app.kubernetes.io/name": "ingress-nginx"}},
	}

	p.pods = []*mockPod{
		{
			UID: "pod-1", Name: "billing-api-7d9f4-9m2q1", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 2, Total: 2, Restarts: 0,
			CPUm: 245, MEMBytes: 312 * mi, IP: "10.244.2.14", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "billing-api", Age: 4 * 24 * time.Hour,
			Labels: map[string]string{"app": "billing-api", "version": "v2.18.4", "tier": "backend"},
			Containers: []k8s.ContainerInfo{
				{Name: "app", Image: "ghcr.io/acme/billing-api:v2.18.4", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "220m", MEM: "270Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "app", Protocol: "TCP", Port: 8080}, {Name: "metrics", ContainerName: "app", Protocol: "TCP", Port: 9090}}},
				{Name: "envoy-proxy", Image: "envoyproxy/envoy:v1.32.2", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "25m", MEM: "42Mi", Ports: []k8s.PortInfo{{Name: "admin", ContainerName: "envoy-proxy", Protocol: "TCP", Port: 15000}}},
			},
		},
		{
			UID: "pod-2", Name: "billing-api-7d9f4-xk2p9", Namespace: "payments",
			Status: "CrashLoopBackOff", StatusLevel: k8s.StatusError, Reason: "OOMKilled (exit 137)", Ready: 1, Total: 2, Restarts: 14,
			CPUm: 490, MEMBytes: 510 * mi, IP: "10.244.4.88", Node: "worker-eu-04",
			OwnerKind: "Deployment", OwnerName: "billing-api", Age: 18 * time.Minute,
			Labels: map[string]string{"app": "billing-api", "version": "v2.18.4", "tier": "backend"},
			Containers: []k8s.ContainerInfo{
				{Name: "app", Image: "ghcr.io/acme/billing-api:v2.18.4", Ready: false, State: "Waiting", Reason: "CrashLoopBackOff (OOMKilled)", StatusLevel: k8s.StatusError, Restarts: 14, CPU: "472m", MEM: "468Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "app", Protocol: "TCP", Port: 8080}}},
				{Name: "envoy-proxy", Image: "envoyproxy/envoy:v1.32.2", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "18m", MEM: "42Mi"},
			},
		},
		{
			UID: "pod-3", Name: "billing-api-7d9f4-3t7w0", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 2, Total: 2, Restarts: 1,
			CPUm: 198, MEMBytes: 288 * mi, IP: "10.244.3.29", Node: "worker-eu-03",
			OwnerKind: "Deployment", OwnerName: "billing-api", Age: 2 * 24 * time.Hour,
			Labels: map[string]string{"app": "billing-api", "version": "v2.18.4", "tier": "backend"},
			Containers: []k8s.ContainerInfo{
				{Name: "app", Image: "ghcr.io/acme/billing-api:v2.18.4", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 1, CPU: "180m", MEM: "248Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "app", Protocol: "TCP", Port: 8080}}},
				{Name: "envoy-proxy", Image: "envoyproxy/envoy:v1.32.2", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "18m", MEM: "40Mi"},
			},
		},
		{
			UID: "pod-4", Name: "checkout-svc-6b91-k8p2z", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 140, MEMBytes: 184 * mi, IP: "10.244.2.51", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "checkout-svc", Age: 6 * 24 * time.Hour,
			Labels: map[string]string{"app": "checkout-svc", "tier": "backend"},
			Containers: []k8s.ContainerInfo{
				{Name: "checkout", Image: "ghcr.io/acme/checkout:v4.3.1", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "140m", MEM: "184Mi", Ports: []k8s.PortInfo{{Name: "grpc", ContainerName: "checkout", Protocol: "TCP", Port: 50051}}},
			},
		},
		{
			UID: "pod-5", Name: "checkout-svc-6b91-r5n1a", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 132, MEMBytes: 176 * mi, IP: "10.244.3.71", Node: "worker-eu-03",
			OwnerKind: "Deployment", OwnerName: "checkout-svc", Age: 6 * 24 * time.Hour,
			Labels: map[string]string{"app": "checkout-svc", "tier": "backend"},
			Containers: []k8s.ContainerInfo{
				{Name: "checkout", Image: "ghcr.io/acme/checkout:v4.3.1", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, Restarts: 0, CPU: "132m", MEM: "176Mi", Ports: []k8s.PortInfo{{Name: "grpc", ContainerName: "checkout", Protocol: "TCP", Port: 50051}}},
			},
		},
		{
			UID: "pod-6", Name: "fraud-scorer-canary-9x4c1", Namespace: "payments",
			Status: "Pending", StatusLevel: k8s.StatusPending, Reason: "Insufficient nvidia.com/gpu", Ready: 0, Total: 1, Restarts: 0,
			CPUm: 0, MEMBytes: 0, IP: "<none>", Node: "<unassigned>",
			OwnerKind: "ReplicaSet", OwnerName: "fraud-scorer-canary", Age: 42 * time.Second,
			Labels: map[string]string{"app": "fraud-scorer", "track": "canary"},
			Containers: []k8s.ContainerInfo{
				{Name: "scorer", Image: "ghcr.io/acme/fraud-ml:v0.9.2", Ready: false, State: "Waiting", Reason: "PodScheduled=False", StatusLevel: k8s.StatusPending, CPU: "0m", MEM: "0Mi"},
			},
		},
		{
			UID: "pod-7", Name: "ledger-reconcile-289412-m9x1q", Namespace: "payments",
			Status: "Completed", StatusLevel: k8s.StatusCompleted, Ready: 0, Total: 1, Restarts: 0,
			CPUm: 0, MEMBytes: 0, IP: "10.244.4.12", Node: "worker-eu-04",
			OwnerKind: "Job", OwnerName: "ledger-reconcile-289412", Age: 3 * time.Hour,
			Labels: map[string]string{"job-name": "ledger-reconcile-289412"},
			Containers: []k8s.ContainerInfo{
				{Name: "reconcile", Image: "ghcr.io/acme/ledger-cli:v2.4.0", Ready: false, State: "Terminated", Reason: "Completed (exit 0)", StatusLevel: k8s.StatusCompleted, CPU: "0m", MEM: "0Mi"},
			},
		},
		{
			UID: "pod-8", Name: "stripe-webhook-3f1-v2n8r", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 54, MEMBytes: 96 * mi, IP: "10.244.2.99", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "stripe-webhook", Age: 9 * 24 * time.Hour,
			Labels: map[string]string{"app": "stripe-webhook", "tier": "edge"},
			Containers: []k8s.ContainerInfo{
				{Name: "webhook", Image: "ghcr.io/acme/stripe-wh:v1.9.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "54m", MEM: "96Mi", Ports: []k8s.PortInfo{{Name: "https", ContainerName: "webhook", Protocol: "TCP", Port: 8443}}},
			},
		},
		{
			UID: "pod-9", Name: "postgres-payments-0", Namespace: "payments",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 2, Total: 2, Restarts: 0,
			CPUm: 890, MEMBytes: 4200 * mi, IP: "10.244.4.5", Node: "worker-eu-04",
			OwnerKind: "StatefulSet", OwnerName: "postgres-payments", Age: 29 * 24 * time.Hour,
			Labels: map[string]string{"app": "postgres-payments", "role": "primary"},
			Containers: []k8s.ContainerInfo{
				{Name: "postgres", Image: "postgres:16.6-alpine", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "860m", MEM: "4.1Gi", Ports: []k8s.PortInfo{{Name: "pg", ContainerName: "postgres", Protocol: "TCP", Port: 5432}}},
				{Name: "pg-exporter", Image: "prometheuscommunity/postgres-exporter:v0.16.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "30m", MEM: "64Mi", Ports: []k8s.PortInfo{{Name: "metrics", ContainerName: "pg-exporter", Protocol: "TCP", Port: 9187}}},
			},
		},
		{
			UID: "pod-10", Name: "web-frontend-55c9d-a1b2c", Namespace: "default",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 85, MEMBytes: 128 * mi, IP: "10.244.2.104", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "web-frontend", Age: 7 * 24 * time.Hour,
			Labels: map[string]string{"app": "web-frontend", "tier": "frontend"},
			Containers: []k8s.ContainerInfo{
				{Name: "web", Image: "ghcr.io/acme/web:v5.12.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "85m", MEM: "128Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "web", Protocol: "TCP", Port: 3000}}},
			},
		},
		{
			UID: "pod-11", Name: "web-frontend-55c9d-d4e5f", Namespace: "default",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 92, MEMBytes: 134 * mi, IP: "10.244.3.109", Node: "worker-eu-03",
			OwnerKind: "Deployment", OwnerName: "web-frontend", Age: 7 * 24 * time.Hour,
			Labels: map[string]string{"app": "web-frontend", "tier": "frontend"},
			Containers: []k8s.ContainerInfo{
				{Name: "web", Image: "ghcr.io/acme/web:v5.12.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "92m", MEM: "134Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "web", Protocol: "TCP", Port: 3000}}},
			},
		},
		{
			UID: "pod-12", Name: "auth-gateway-88f1a-q7w8e", Namespace: "default",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 112, MEMBytes: 156 * mi, IP: "10.244.2.120", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "auth-gateway", Age: 12 * 24 * time.Hour,
			Labels: map[string]string{"app": "auth-gateway", "tier": "security"},
			Containers: []k8s.ContainerInfo{
				{Name: "auth", Image: "ghcr.io/acme/auth:v3.4.2", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "112m", MEM: "156Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "auth", Protocol: "TCP", Port: 8081}}},
			},
		},
		{
			UID: "pod-13", Name: "legacy-importer-901a-err", Namespace: "default",
			Status: "ImagePullBackOff", StatusLevel: k8s.StatusError, Reason: "pull access denied for ghcr.io/acme/legacy:v0.1", Ready: 0, Total: 1, Restarts: 3,
			CPUm: 0, MEMBytes: 0, IP: "10.244.3.201", Node: "worker-eu-03",
			OwnerKind: "Deployment", OwnerName: "legacy-importer", Age: 25 * time.Minute,
			Labels: map[string]string{"app": "legacy-importer"},
			Containers: []k8s.ContainerInfo{
				{Name: "importer", Image: "ghcr.io/acme/legacy:v0.1", Ready: false, State: "Waiting", Reason: "ImagePullBackOff", StatusLevel: k8s.StatusError, Restarts: 3, CPU: "0m", MEM: "0Mi"},
			},
		},
		{
			UID: "pod-14", Name: "coredns-7db6d8ff4d-k92la", Namespace: "kube-system",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 14, MEMBytes: 38 * mi, IP: "10.244.0.2", Node: "worker-eu-01",
			OwnerKind: "Deployment", OwnerName: "coredns", Age: 94 * 24 * time.Hour,
			Labels: map[string]string{"k8s-app": "kube-dns"},
			Containers: []k8s.ContainerInfo{
				{Name: "coredns", Image: "registry.k8s.io/coredns/coredns:v1.11.3", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "14m", MEM: "38Mi"},
			},
		},
		{
			UID: "pod-15", Name: "kube-proxy-v8x2m", Namespace: "kube-system",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 8, MEMBytes: 29 * mi, IP: "10.24.1.12", Node: "worker-eu-02",
			OwnerKind: "DaemonSet", OwnerName: "kube-proxy", Age: 61 * 24 * time.Hour,
			Labels: map[string]string{"k8s-app": "kube-proxy"},
			Containers: []k8s.ContainerInfo{
				{Name: "kube-proxy", Image: "registry.k8s.io/kube-proxy:v1.32.4", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "8m", MEM: "29Mi"},
			},
		},
		{
			UID: "pod-16", Name: "prometheus-k8s-0", Namespace: "observability",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 2, Total: 2, Restarts: 0,
			CPUm: 1120, MEMBytes: 3400 * mi, IP: "10.244.3.50", Node: "worker-eu-03",
			OwnerKind: "StatefulSet", OwnerName: "prometheus-k8s", Age: 18 * 24 * time.Hour,
			Labels: map[string]string{"app.kubernetes.io/name": "prometheus"},
			Containers: []k8s.ContainerInfo{
				{Name: "prometheus", Image: "quay.io/prometheus/prometheus:v3.1.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "1090m", MEM: "3.3Gi", Ports: []k8s.PortInfo{{Name: "web", ContainerName: "prometheus", Protocol: "TCP", Port: 9090}}},
				{Name: "config-reloader", Image: "quay.io/prometheus-operator/prometheus-config-reloader:v0.79.2", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "30m", MEM: "48Mi"},
			},
		},
		{
			UID: "pod-17", Name: "grafana-6d7b9c-m4p2q", Namespace: "observability",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 65, MEMBytes: 210 * mi, IP: "10.244.2.77", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "grafana", Age: 18 * 24 * time.Hour,
			Labels: map[string]string{"app.kubernetes.io/name": "grafana"},
			Containers: []k8s.ContainerInfo{
				{Name: "grafana", Image: "grafana/grafana:11.4.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "65m", MEM: "210Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "grafana", Protocol: "TCP", Port: 3000}}},
			},
		},
		{
			UID: "pod-18", Name: "ingress-controller-7c4d-p8r1x", Namespace: "ingress-nginx",
			Status: "Running", StatusLevel: k8s.StatusOK, Ready: 1, Total: 1, Restarts: 0,
			CPUm: 210, MEMBytes: 290 * mi, IP: "10.244.2.4", Node: "worker-eu-02",
			OwnerKind: "Deployment", OwnerName: "ingress-controller", Age: 45 * 24 * time.Hour,
			Labels: map[string]string{"app.kubernetes.io/name": "ingress-nginx"},
			Containers: []k8s.ContainerInfo{
				{Name: "controller", Image: "registry.k8s.io/ingress-nginx/controller:v1.12.0", Ready: true, State: "Running", StatusLevel: k8s.StatusOK, CPU: "210m", MEM: "290Mi", Ports: []k8s.PortInfo{{Name: "http", ContainerName: "controller", Protocol: "TCP", Port: 80}, {Name: "https", ContainerName: "controller", Protocol: "TCP", Port: 443}}},
			},
		},
	}

	p.services = []*mockService{
		{Name: "billing-api", Namespace: "payments", Type: "ClusterIP", ClusterIP: "10.96.14.22", ExternalIP: "<none>", Ports: []k8s.PortInfo{{Name: "http", Protocol: "TCP", Port: 80, TargetPort: "8080"}, {Name: "metrics", Protocol: "TCP", Port: 9090, TargetPort: "9090"}}, Selector: map[string]string{"app": "billing-api"}, Age: 14 * 24 * time.Hour},
		{Name: "checkout-svc", Namespace: "payments", Type: "ClusterIP", ClusterIP: "10.96.18.40", ExternalIP: "<none>", Ports: []k8s.PortInfo{{Name: "grpc", Protocol: "TCP", Port: 50051, TargetPort: "50051"}}, Selector: map[string]string{"app": "checkout-svc"}, Age: 21 * 24 * time.Hour},
		{Name: "postgres-payments", Namespace: "payments", Type: "ClusterIP", ClusterIP: "10.96.22.5", ExternalIP: "<none>", Ports: []k8s.PortInfo{{Name: "pg", Protocol: "TCP", Port: 5432, TargetPort: "5432"}}, Selector: map[string]string{"app": "postgres-payments"}, Age: 29 * 24 * time.Hour},
		{Name: "web-frontend", Namespace: "default", Type: "LoadBalancer", ClusterIP: "10.96.4.11", ExternalIP: "34.118.42.19", Ports: []k8s.PortInfo{{Name: "https", Protocol: "TCP", Port: 443, TargetPort: "3000"}}, Selector: map[string]string{"app": "web-frontend"}, Age: 30 * 24 * time.Hour},
		{Name: "grafana", Namespace: "observability", Type: "ClusterIP", ClusterIP: "10.96.81.12", ExternalIP: "<none>", Ports: []k8s.PortInfo{{Name: "http", Protocol: "TCP", Port: 3000, TargetPort: "3000"}}, Selector: map[string]string{"app.kubernetes.io/name": "grafana"}, Age: 18 * 24 * time.Hour},
		{Name: "kube-dns", Namespace: "kube-system", Type: "ClusterIP", ClusterIP: "10.96.0.10", ExternalIP: "<none>", Ports: []k8s.PortInfo{{Name: "dns", Protocol: "UDP", Port: 53, TargetPort: "53"}}, Selector: map[string]string{"k8s-app": "kube-dns"}, Age: 94 * 24 * time.Hour},
	}

	p.secrets = []*mockSecret{
		{Name: "stripe-api-credentials", Namespace: "payments", Type: "Opaque", Data: map[string]string{"STRIPE_KEY": "sk_live_demo_k1s_94810234", "WEBHOOK_SECRET": "whsec_demo_k1s_a8f9c2e1"}, Age: 40 * 24 * time.Hour},
		{Name: "postgres-payments-auth", Namespace: "payments", Type: "Opaque", Data: map[string]string{"PGUSER": "payments_app", "PGPASSWORD": "demo-not-a-real-password-42", "PGDATABASE": "ledger_prod"}, Age: 29 * 24 * time.Hour},
		{Name: "tls-acme-wildcard", Namespace: "ingress-nginx", Type: "kubernetes.io/tls", Data: map[string]string{"tls.crt": "-----BEGIN CERTIFICATE-----\nMIID...demo...\n-----END CERTIFICATE-----", "tls.key": "-----BEGIN PRIVATE KEY-----\nMIIE...demo...\n-----END PRIVATE KEY-----"}, Age: 12 * 24 * time.Hour},
	}

	p.configMaps = []*mockConfigMap{
		{Name: "billing-api-config", Namespace: "payments", Data: map[string]string{"LOG_LEVEL": "info", "CURRENCY_DEFAULT": "EUR", "RETRY_MAX": "3", "FEATURE_INSTANT_PAYOUT": "true"}, Age: 14 * 24 * time.Hour},
		{Name: "coredns", Namespace: "kube-system", Data: map[string]string{"Corefile": ".:53 {\n  errors\n  health\n  kubernetes cluster.local\n}"}, Age: 94 * 24 * time.Hour},
	}

	p.cronJobs = []*mockCronJob{
		{Name: "ledger-reconcile", Namespace: "payments", Schedule: "0 */4 * * *", Suspend: false, Active: 0, LastRun: 3 * time.Hour, Age: 42 * 24 * time.Hour},
		{Name: "invoice-pdf-archive", Namespace: "payments", Schedule: "30 2 * * *", Suspend: false, Active: 0, LastRun: 10 * time.Hour, Age: 30 * 24 * time.Hour},
		{Name: "etcd-snapshot-backup", Namespace: "kube-system", Schedule: "0 * * * *", Suspend: false, Active: 0, LastRun: 35 * time.Minute, Age: 94 * 24 * time.Hour},
	}

	p.jobs = []*mockJob{
		{Name: "ledger-reconcile-289412", Namespace: "payments", Completions: "1/1", Duration: "48s", Status: "Complete", Level: k8s.StatusCompleted, OwnerCron: "ledger-reconcile", Age: 3 * time.Hour},
		{Name: "invoice-pdf-archive-289401", Namespace: "payments", Completions: "1/1", Duration: "2m14s", Status: "Complete", Level: k8s.StatusCompleted, OwnerCron: "invoice-pdf-archive", Age: 10 * time.Hour},
	}

	now := time.Now()
	p.events = []k8s.EventInfo{
		{Type: "Warning", Reason: "BackOff", Message: "Back-off restarting failed container app in pod billing-api-7d9f4-xk2p9", Object: "Pod/billing-api-7d9f4-xk2p9", Namespace: "payments", Count: 14, Age: "2m", LastSeen: now.Add(-2 * time.Minute)},
		{Type: "Warning", Reason: "OOMKilled", Message: "Container app exceeded memory limit (512Mi) and was terminated (exit code 137)", Object: "Pod/billing-api-7d9f4-xk2p9", Namespace: "payments", Count: 14, Age: "2m", LastSeen: now.Add(-2 * time.Minute)},
		{Type: "Warning", Reason: "FailedScheduling", Message: "0/4 nodes are available: 4 Insufficient nvidia.com/gpu", Object: "Pod/fraud-scorer-canary-9x4c1", Namespace: "payments", Count: 3, Age: "40s", LastSeen: now.Add(-40 * time.Second)},
		{Type: "Warning", Reason: "Failed", Message: "Failed to pull image \"ghcr.io/acme/legacy:v0.1\": pull access denied", Object: "Pod/legacy-importer-901a-err", Namespace: "default", Count: 4, Age: "5m", LastSeen: now.Add(-5 * time.Minute)},
		{Type: "Normal", Reason: "Scaled", Message: "Scaled up replica set billing-api-7d9f4 from 2 to 3", Object: "Deployment/billing-api", Namespace: "payments", Count: 1, Age: "19m", LastSeen: now.Add(-19 * time.Minute)},
		{Type: "Normal", Reason: "Completed", Message: "Job completed in 48s", Object: "Job/ledger-reconcile-289412", Namespace: "payments", Count: 1, Age: "3h", LastSeen: now.Add(-3 * time.Hour)},
	}

	p.helm = []k8s.HelmRelease{
		{Name: "payments-stack", Namespace: "payments", Revision: 12, Status: "deployed", Chart: "payments-platform-2.18.4", AppVersion: "2.18.4", Updated: now.Add(-18 * time.Hour), ValuesYAML: "replicaCount: 3\nimage:\n  tag: v2.18.4\nresources:\n  limits:\n    memory: 512Mi\n    cpu: 500m\n", ManifestYAML: "# Source: payments-platform/templates/deployment.yaml\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: billing-api\n  namespace: payments\n"},
		{Name: "kube-prometheus-stack", Namespace: "observability", Revision: 5, Status: "deployed", Chart: "kube-prometheus-stack-66.2.1", AppVersion: "v0.79.2", Updated: now.Add(-18 * 24 * time.Hour), ValuesYAML: "grafana:\n  enabled: true\nprometheus:\n  retention: 30d\n", ManifestYAML: "# Source: kube-prometheus-stack/templates/grafana.yaml\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: grafana\n"},
		{Name: "ingress-nginx", Namespace: "ingress-nginx", Revision: 3, Status: "deployed", Chart: "ingress-nginx-4.12.0", AppVersion: "1.12.0", Updated: now.Add(-45 * 24 * time.Hour), ValuesYAML: "controller:\n  replicaCount: 2\n  metrics:\n    enabled: true\n", ManifestYAML: "# Source: ingress-nginx/templates/controller.yaml\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: ingress-controller\n"},
	}
}

func (p *Provider) notify(gvr k8s.GVR, ns string) {
	p.mu.RLock()
	watchers := append([]chan k8s.WatchEvent(nil), p.watchers...)
	p.mu.RUnlock()
	for _, ch := range watchers {
		select {
		case ch <- k8s.WatchEvent{GVR: gvr, Namespace: ns}:
		default:
		}
	}
}

func (p *Provider) ClusterInfo(_ context.Context) (k8s.ClusterInfo, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var totalCPU, capCPU, totalMEM, capMEM int64
	nodesReady := 0
	for _, n := range p.nodes {
		totalCPU += n.CPUm
		capCPU += n.CPUCapM
		totalMEM += n.MEMBytes
		capMEM += n.MEMCapBytes
		if !n.Unschedulable && n.Status == "Ready" {
			nodesReady++
		}
	}
	var running, pending, failed int
	for _, pod := range p.pods {
		switch pod.StatusLevel {
		case k8s.StatusOK:
			running++
		case k8s.StatusPending:
			pending++
		case k8s.StatusError:
			failed++
		}
	}

	var curCtx k8s.ContextInfo
	for _, c := range p.contexts {
		if c.Name == p.currentCtx {
			curCtx = c
			break
		}
	}

	cpuPct := float64(totalCPU) / float64(max(capCPU, 1)) * 100
	memPct := float64(totalMEM) / float64(max(capMEM, 1)) * 100

	return k8s.ClusterInfo{
		Context:     p.currentCtx,
		Cluster:     curCtx.Cluster,
		User:        curCtx.User,
		K8sVersion:  "v1.32.4",
		CPUPercent:  cpuPct,
		MEMPercent:  memPct,
		CPUUsage:    fmt.Sprintf("%.1f / %.0f cores", float64(totalCPU)/1000.0, float64(capCPU)/1000.0),
		MEMUsage:    fmt.Sprintf("%s / %s", k8s.FormatBytes(totalMEM), k8s.FormatBytes(capMEM)),
		NodesReady:  nodesReady,
		NodesTotal:  len(p.nodes),
		PodsRunning: running,
		PodsPending: pending,
		PodsFailed:  failed,
		PodsTotal:   len(p.pods),
		ReadOnly:    p.readOnly,
		Connected:   true,
		IsDemo:      true,
	}, nil
}

func (p *Provider) Contexts() ([]k8s.ContextInfo, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]k8s.ContextInfo, len(p.contexts))
	for i, c := range p.contexts {
		c.Current = c.Name == p.currentCtx
		out[i] = c
	}
	return out, nil
}

func (p *Provider) SwitchContext(_ context.Context, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.contexts {
		if p.contexts[i].Name == name {
			p.currentCtx = name
			for j := range p.contexts {
				p.contexts[j].Current = p.contexts[j].Name == name
			}
			return nil
		}
	}
	return fmt.Errorf("context %q not found", name)
}

func (p *Provider) Namespaces(_ context.Context) ([]string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.namespaces...), nil
}

func (p *Provider) Resources() []k8s.ResourceMeta {
	return p.resources
}

func (p *Provider) ResolveResource(query string) (k8s.ResourceMeta, bool) {
	return k8s.ResolveFromList(p.resources, query)
}

func (p *Provider) IsReadOnly() bool { return p.readOnly }
func (p *Provider) IsDemo() bool     { return true }

func matchesNS(itemNS, filterNS string) bool {
	return filterNS == "" || filterNS == "all" || itemNS == filterNS
}

func matchesLabelSelector(labels map[string]string, sel string) bool {
	sel = strings.TrimSpace(sel)
	if sel == "" {
		return true
	}
	for _, part := range strings.Split(sel, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, hasEq := strings.Cut(part, "=")
		val, ok := labels[strings.TrimSpace(k)]
		if !ok {
			return false
		}
		if hasEq && val != strings.TrimSpace(v) {
			return false
		}
	}
	return true
}

func (p *Provider) List(_ context.Context, gvr k8s.GVR, opts k8s.ListOptions) (k8s.TableData, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	allNS := opts.Namespace == "" || opts.Namespace == "all"
	now := time.Now()

	switch gvr {
	case k8s.GVRPods:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 26, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "READY", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "ready"},
			k8s.ColumnDef{Name: "STATUS", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
			k8s.ColumnDef{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
			k8s.ColumnDef{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2, SortKey: "cpu"},
			k8s.ColumnDef{Name: "MEM", MinWidth: 8, RightAlign: true, Priority: 2, SortKey: "mem"},
			k8s.ColumnDef{Name: "IP", MinWidth: 13, Priority: 3, WideOnly: true},
			k8s.ColumnDef{Name: "NODE", MinWidth: 13, Priority: 3, SortKey: "node"},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, pod := range p.pods {
			if !matchesNS(pod.Namespace, opts.Namespace) {
				continue
			}
			if !matchesLabelSelector(pod.Labels, opts.LabelSelector) {
				continue
			}
			if opts.NodeName != "" && pod.Node != opts.NodeName {
				continue
			}
			if opts.OwnerName != "" && pod.OwnerName != opts.OwnerName {
				continue
			}
			cells := []string{}
			if allNS {
				cells = append(cells, pod.Namespace)
			}
			cells = append(cells,
				pod.Name,
				fmt.Sprintf("%d/%d", pod.Ready, pod.Total),
				pod.Status,
				fmt.Sprintf("%d", pod.Restarts),
				k8s.FormatMillicores(pod.CPUm),
				k8s.FormatBytes(pod.MEMBytes),
				pod.IP,
				pod.Node,
				k8s.FormatAge(pod.Age),
			)
			rows = append(rows, k8s.Row{
				UID: pod.UID, Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", GVR: gvr,
				Cells: cells, Status: pod.StatusLevel, StatusText: pod.Status, Age: pod.Age,
				Labels: pod.Labels, NodeName: pod.Node, OwnerRef: pod.OwnerKind + "/" + pod.OwnerName,
				SortValues: map[string]any{
					"namespace": pod.Namespace, "name": pod.Name, "status": pod.Status,
					"restarts": int64(pod.Restarts), "cpu": pod.CPUm, "mem": pod.MEMBytes,
					"node": pod.Node, "age": int64(pod.Age),
				},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Pods", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRContainers:
		cols := []k8s.ColumnDef{
			{Name: "NAME", MinWidth: 18, Priority: 1, SortKey: "name"},
			{Name: "IMAGE", MinWidth: 32, Priority: 1},
			{Name: "READY", MinWidth: 6, Priority: 1},
			{Name: "STATE", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
			{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
			{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2},
			{Name: "MEM", MinWidth: 8, RightAlign: true, Priority: 2},
		}
		var rows []k8s.Row
		for _, pod := range p.pods {
			if pod.Name == opts.PodName && matchesNS(pod.Namespace, opts.Namespace) {
				for _, c := range pod.Containers {
					state := c.State
					if c.Reason != "" {
						state = c.Reason
					}
					readyStr := "false"
					if c.Ready {
						readyStr = "true"
					}
					rows = append(rows, k8s.Row{
						UID: pod.UID + "/" + c.Name, Name: c.Name, Namespace: pod.Namespace, Kind: "Container", GVR: gvr,
						Cells: []string{c.Name, c.Image, readyStr, state, fmt.Sprintf("%d", c.Restarts), c.CPU, c.MEM},
						Status: c.StatusLevel, StatusText: state,
						Extra: map[string]any{"pod": pod.Name},
						SortValues: map[string]any{"name": c.Name, "status": state, "restarts": int64(c.Restarts)},
					})
				}
			}
		}
		return k8s.TableData{GVR: gvr, Title: "Containers (" + opts.PodName + ")", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRDeployments:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "READY", MinWidth: 7, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, SortKey: "status", IsStatus: true},
			k8s.ColumnDef{Name: "UP-TO-DATE", MinWidth: 10, RightAlign: true, Priority: 2},
			k8s.ColumnDef{Name: "AVAILABLE", MinWidth: 9, RightAlign: true, Priority: 2},
			k8s.ColumnDef{Name: "IMAGE", MinWidth: 28, Priority: 3, WideOnly: true},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, d := range p.deployments {
			if !matchesNS(d.Namespace, opts.Namespace) || !matchesLabelSelector(d.Labels, opts.LabelSelector) {
				continue
			}
			lvl := k8s.StatusOK
			st := "Available"
			if d.Ready < d.Desired {
				lvl = k8s.StatusWarning
				st = "Degraded"
			}
			if d.Desired == 0 {
				lvl = k8s.StatusCompleted
				st = "Scaled 0"
			}
			cells := []string{}
			if allNS {
				cells = append(cells, d.Namespace)
			}
			cells = append(cells, d.Name, fmt.Sprintf("%d/%d", d.Ready, d.Desired), st, fmt.Sprintf("%d", d.UpToDate), fmt.Sprintf("%d", d.Available), d.Image, k8s.FormatAge(d.Age))
			rows = append(rows, k8s.Row{
				UID: d.UID, Name: d.Name, Namespace: d.Namespace, Kind: "Deployment", GVR: gvr,
				Cells: cells, Status: lvl, StatusText: st, Age: d.Age, Labels: d.Labels,
				Extra:      map[string]any{"replicas": d.Desired},
				SortValues: map[string]any{"namespace": d.Namespace, "name": d.Name, "status": st, "age": int64(d.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Deployments", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRServices:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "TYPE", MinWidth: 12, Priority: 1, SortKey: "status"},
			k8s.ColumnDef{Name: "CLUSTER-IP", MinWidth: 14, Priority: 2},
			k8s.ColumnDef{Name: "EXTERNAL-IP", MinWidth: 14, Priority: 3},
			k8s.ColumnDef{Name: "PORT(S)", MinWidth: 20, Priority: 1},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, s := range p.services {
			if !matchesNS(s.Namespace, opts.Namespace) {
				continue
			}
			var ps []string
			for _, pt := range s.Ports {
				ps = append(ps, fmt.Sprintf("%d/%s", pt.Port, pt.Protocol))
			}
			cells := []string{}
			if allNS {
				cells = append(cells, s.Namespace)
			}
			cells = append(cells, s.Name, s.Type, s.ClusterIP, s.ExternalIP, strings.Join(ps, ","), k8s.FormatAge(s.Age))
			rows = append(rows, k8s.Row{
				UID: "svc-" + s.Namespace + "-" + s.Name, Name: s.Name, Namespace: s.Namespace, Kind: "Service", GVR: gvr,
				Cells: cells, Status: k8s.StatusOK, StatusText: s.Type, Age: s.Age, Labels: s.Selector,
				SortValues: map[string]any{"namespace": s.Namespace, "name": s.Name, "status": s.Type, "age": int64(s.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Services", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRNodes:
		cols := []k8s.ColumnDef{
			{Name: "NAME", MinWidth: 18, Priority: 1, SortKey: "name"},
			{Name: "STATUS", MinWidth: 20, Priority: 1, SortKey: "status", IsStatus: true},
			{Name: "ROLES", MinWidth: 14, Priority: 2},
			{Name: "VERSION", MinWidth: 10, Priority: 2},
			{Name: "CPU", MinWidth: 10, RightAlign: true, Priority: 1, SortKey: "cpu"},
			{Name: "MEM", MinWidth: 10, RightAlign: true, Priority: 1, SortKey: "mem"},
			{Name: "PODS", MinWidth: 5, RightAlign: true, Priority: 2},
			{Name: "INTERNAL-IP", MinWidth: 13, Priority: 3, WideOnly: true},
			{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		}
		var rows []k8s.Row
		for _, n := range p.nodes {
			st := n.Status
			lvl := k8s.StatusOK
			if n.Unschedulable {
				st = "Ready,Cordoned"
				lvl = k8s.StatusTerminating
			}
			cpuPct := int(float64(n.CPUm) / float64(n.CPUCapM) * 100)
			memPct := int(float64(n.MEMBytes) / float64(n.MEMCapBytes) * 100)
			rows = append(rows, k8s.Row{
				UID: "node-" + n.Name, Name: n.Name, Kind: "Node", GVR: gvr,
				Cells: []string{
					n.Name, st, n.Role, n.Version,
					fmt.Sprintf("%s (%d%%)", k8s.FormatMillicores(n.CPUm), cpuPct),
					fmt.Sprintf("%s (%d%%)", k8s.FormatBytes(n.MEMBytes), memPct),
					fmt.Sprintf("%d", n.Pods), n.InternalIP, k8s.FormatAge(n.Age),
				},
				Status: lvl, StatusText: st, Age: n.Age, Labels: n.Labels,
				Extra:      map[string]any{"unschedulable": n.Unschedulable},
				SortValues: map[string]any{"name": n.Name, "status": st, "cpu": n.CPUm, "mem": n.MEMBytes, "age": int64(n.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Nodes", Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRNamespaces:
		cols := []k8s.ColumnDef{
			{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
			{Name: "STATUS", MinWidth: 12, Priority: 1, SortKey: "status", IsStatus: true},
			{Name: "PODS", MinWidth: 6, RightAlign: true, Priority: 1},
			{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
		}
		var rows []k8s.Row
		for i, ns := range p.namespaces {
			cnt := 0
			for _, pod := range p.pods {
				if pod.Namespace == ns {
					cnt++
				}
			}
			age := time.Duration(30+i*15) * 24 * time.Hour
			rows = append(rows, k8s.Row{
				UID: "ns-" + ns, Name: ns, Kind: "Namespace", GVR: gvr,
				Cells: []string{ns, "Active", fmt.Sprintf("%d", cnt), k8s.FormatAge(age)},
				Status: k8s.StatusOK, StatusText: "Active", Age: age,
				SortValues: map[string]any{"name": ns, "status": "Active", "age": int64(age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Namespaces", Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRSecrets:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 26, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "TYPE", MinWidth: 20, Priority: 1},
			k8s.ColumnDef{Name: "DATA", MinWidth: 5, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, s := range p.secrets {
			if !matchesNS(s.Namespace, opts.Namespace) {
				continue
			}
			cells := []string{}
			if allNS {
				cells = append(cells, s.Namespace)
			}
			cells = append(cells, s.Name, s.Type, fmt.Sprintf("%d", len(s.Data)), k8s.FormatAge(s.Age))
			rows = append(rows, k8s.Row{
				UID: "sec-" + s.Namespace + "-" + s.Name, Name: s.Name, Namespace: s.Namespace, Kind: "Secret", GVR: gvr,
				Cells: cells, Status: k8s.StatusOK, StatusText: "Active", Age: s.Age,
				SortValues: map[string]any{"namespace": s.Namespace, "name": s.Name, "age": int64(s.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Secrets", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRConfigMaps:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "DATA", MinWidth: 5, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, cm := range p.configMaps {
			if !matchesNS(cm.Namespace, opts.Namespace) {
				continue
			}
			cells := []string{}
			if allNS {
				cells = append(cells, cm.Namespace)
			}
			cells = append(cells, cm.Name, fmt.Sprintf("%d", len(cm.Data)), k8s.FormatAge(cm.Age))
			rows = append(rows, k8s.Row{
				UID: "cm-" + cm.Namespace + "-" + cm.Name, Name: cm.Name, Namespace: cm.Namespace, Kind: "ConfigMap", GVR: gvr,
				Cells: cells, Status: k8s.StatusOK, Age: cm.Age,
				SortValues: map[string]any{"namespace": cm.Namespace, "name": cm.Name, "age": int64(cm.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "ConfigMaps", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRCronJobs:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "SCHEDULE", MinWidth: 14, Priority: 1},
			k8s.ColumnDef{Name: "SUSPEND", MinWidth: 8, Priority: 2},
			k8s.ColumnDef{Name: "ACTIVE", MinWidth: 6, RightAlign: true, Priority: 2},
			k8s.ColumnDef{Name: "LAST RUN", MinWidth: 9, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, cj := range p.cronJobs {
			if !matchesNS(cj.Namespace, opts.Namespace) {
				continue
			}
			cells := []string{}
			if allNS {
				cells = append(cells, cj.Namespace)
			}
			cells = append(cells, cj.Name, cj.Schedule, fmt.Sprintf("%v", cj.Suspend), fmt.Sprintf("%d", cj.Active), k8s.FormatAge(cj.LastRun), k8s.FormatAge(cj.Age))
			rows = append(rows, k8s.Row{
				UID: "cj-" + cj.Namespace + "-" + cj.Name, Name: cj.Name, Namespace: cj.Namespace, Kind: "CronJob", GVR: gvr,
				Cells: cells, Status: k8s.StatusOK, Age: cj.Age,
				SortValues: map[string]any{"namespace": cj.Namespace, "name": cj.Name, "age": int64(cj.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "CronJobs", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRJobs:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 28, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "COMPLETIONS", MinWidth: 11, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
			k8s.ColumnDef{Name: "DURATION", MinWidth: 9, RightAlign: true, Priority: 2},
			k8s.ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, j := range p.jobs {
			if !matchesNS(j.Namespace, opts.Namespace) {
				continue
			}
			if opts.OwnerName != "" && j.OwnerCron != opts.OwnerName {
				continue
			}
			cells := []string{}
			if allNS {
				cells = append(cells, j.Namespace)
			}
			cells = append(cells, j.Name, j.Completions, j.Status, j.Duration, k8s.FormatAge(j.Age))
			rows = append(rows, k8s.Row{
				UID: "job-" + j.Namespace + "-" + j.Name, Name: j.Name, Namespace: j.Namespace, Kind: "Job", GVR: gvr,
				Cells: cells, Status: j.Level, StatusText: j.Status, Age: j.Age,
				SortValues: map[string]any{"namespace": j.Namespace, "name": j.Name, "status": j.Status, "age": int64(j.Age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Jobs", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVREvents:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "TYPE", MinWidth: 10, Priority: 1, IsStatus: true, SortKey: "status"},
			k8s.ColumnDef{Name: "REASON", MinWidth: 16, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "OBJECT", MinWidth: 28, Priority: 2},
			k8s.ColumnDef{Name: "COUNT", MinWidth: 5, RightAlign: true, Priority: 2},
			k8s.ColumnDef{Name: "MESSAGE", MinWidth: 36, Priority: 1},
			k8s.ColumnDef{Name: "LAST SEEN", MinWidth: 9, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for i, ev := range p.events {
			if !matchesNS(ev.Namespace, opts.Namespace) {
				continue
			}
			lvl := k8s.StatusOK
			if ev.Type == "Warning" {
				lvl = k8s.StatusWarning
				if strings.Contains(ev.Reason, "OOM") || strings.Contains(ev.Reason, "Failed") {
					lvl = k8s.StatusError
				}
			}
			cells := []string{}
			if allNS {
				cells = append(cells, ev.Namespace)
			}
			cells = append(cells, ev.Type, ev.Reason, ev.Object, fmt.Sprintf("%d", ev.Count), ev.Message, ev.Age)
			rows = append(rows, k8s.Row{
				UID: fmt.Sprintf("ev-%d", i), Name: ev.Object, Namespace: ev.Namespace, Kind: "Event", GVR: gvr,
				Cells: cells, Status: lvl, StatusText: ev.Type, Age: time.Since(ev.LastSeen),
				SortValues: map[string]any{"namespace": ev.Namespace, "name": ev.Reason, "status": ev.Type, "age": int64(time.Since(ev.LastSeen))},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Events", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRContexts:
		cols := []k8s.ColumnDef{
			{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
			{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true},
			{Name: "CLUSTER", MinWidth: 24, Priority: 1},
			{Name: "USER", MinWidth: 18, Priority: 2},
			{Name: "NAMESPACE", MinWidth: 14, Priority: 2},
		}
		var rows []k8s.Row
		for _, c := range p.contexts {
			st := "Available"
			lvl := k8s.StatusUnknown
			if c.Name == p.currentCtx {
				st = "Active"
				lvl = k8s.StatusOK
			}
			rows = append(rows, k8s.Row{
				UID: "ctx-" + c.Name, Name: c.Name, Kind: "Context", GVR: gvr,
				Cells: []string{c.Name, st, c.Cluster, c.User, c.Namespace},
				Status: lvl, StatusText: st,
				SortValues: map[string]any{"name": c.Name},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Contexts", Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRPortForwards:
		cols := []k8s.ColumnDef{
			{Name: "NAMESPACE", MinWidth: 12, Priority: 1},
			{Name: "RESOURCE", MinWidth: 28, Priority: 1, SortKey: "name"},
			{Name: "ADDRESS", MinWidth: 14, Priority: 2},
			{Name: "PORTS", MinWidth: 16, Priority: 1},
			{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true},
			{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
		}
		var rows []k8s.Row
		for _, pf := range p.portFwds {
			age := time.Since(pf.StartedAt)
			rows = append(rows, k8s.Row{
				UID: pf.ID, Name: pf.ResourceKind + "/" + pf.ResourceName, Namespace: pf.Namespace, Kind: "PortForward", GVR: gvr,
				Cells: []string{pf.Namespace, pf.ResourceKind + "/" + pf.ResourceName, pf.Address, fmt.Sprintf("%d → %d", pf.LocalPort, pf.RemotePort), pf.Status, k8s.FormatAge(age)},
				Status: k8s.StatusOK, StatusText: pf.Status, Age: age,
				SortValues: map[string]any{"name": pf.ResourceName, "age": int64(age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Port Forwards", Columns: cols, Rows: rows, UpdatedAt: now}, nil

	case k8s.GVRHelmReleases:
		cols := []k8s.ColumnDef{}
		if allNS {
			cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 14, Priority: 1, SortKey: "namespace"})
		}
		cols = append(cols,
			k8s.ColumnDef{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
			k8s.ColumnDef{Name: "REVISION", MinWidth: 8, RightAlign: true, Priority: 1},
			k8s.ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
			k8s.ColumnDef{Name: "CHART", MinWidth: 26, Priority: 1},
			k8s.ColumnDef{Name: "APP VERSION", MinWidth: 12, Priority: 2},
			k8s.ColumnDef{Name: "UPDATED", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "age"},
		)
		var rows []k8s.Row
		for _, hr := range p.helm {
			if !matchesNS(hr.Namespace, opts.Namespace) {
				continue
			}
			age := time.Since(hr.Updated)
			cells := []string{}
			if allNS {
				cells = append(cells, hr.Namespace)
			}
			cells = append(cells, hr.Name, fmt.Sprintf("%d", hr.Revision), hr.Status, hr.Chart, hr.AppVersion, k8s.FormatAge(age))
			rows = append(rows, k8s.Row{
				UID: "helm-" + hr.Namespace + "-" + hr.Name, Name: hr.Name, Namespace: hr.Namespace, Kind: "HelmRelease", GVR: gvr,
				Cells: cells, Status: k8s.ClassifyStatus(hr.Status), StatusText: hr.Status, Age: age,
				SortValues: map[string]any{"namespace": hr.Namespace, "name": hr.Name, "status": hr.Status, "age": int64(age)},
			})
		}
		return k8s.TableData{GVR: gvr, Title: "Helm Releases", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}, nil

	default:
		// Generic fallback demo rows for StatefulSets, DaemonSets, Ingresses, CRDs, RBAC, etc.
		return p.listGenericDemo(gvr, opts, allNS, now), nil
	}
}

func (p *Provider) listGenericDemo(gvr k8s.GVR, opts k8s.ListOptions, allNS bool, now time.Time) k8s.TableData {
	title := strings.ToUpper(gvr.Resource[:1]) + gvr.Resource[1:]
	cols := []k8s.ColumnDef{}
	if allNS {
		cols = append(cols, k8s.ColumnDef{Name: "NAMESPACE", MinWidth: 14, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		k8s.ColumnDef{Name: "NAME", MinWidth: 30, Priority: 1, SortKey: "name"},
		k8s.ColumnDef{Name: "STATUS", MinWidth: 14, Priority: 1, IsStatus: true, SortKey: "status"},
		k8s.ColumnDef{Name: "INFO", MinWidth: 26, Priority: 2},
		k8s.ColumnDef{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
	)

	type sample struct{ ns, name, status, info string; age time.Duration }
	var samples []sample
	switch gvr {
	case k8s.GVRStatefulSets:
		samples = []sample{
			{"payments", "postgres-payments", "Ready", "1/1 replicas", 29 * 24 * time.Hour},
			{"observability", "prometheus-k8s", "Ready", "1/1 replicas", 18 * 24 * time.Hour},
		}
	case k8s.GVRDaemonSets:
		samples = []sample{
			{"kube-system", "kube-proxy", "Ready", "4/4 scheduled", 94 * 24 * time.Hour},
			{"observability", "node-exporter", "Ready", "4/4 scheduled", 45 * 24 * time.Hour},
		}
	case k8s.GVRIngresses:
		samples = []sample{
			{"payments", "api-payments-ing", "Active", "api.acme.io → billing-api:80", 14 * 24 * time.Hour},
			{"default", "web-main-ing", "Active", "app.acme.io → web-frontend:443", 30 * 24 * time.Hour},
		}
	case k8s.GVRCRDs:
		allNS = false
		cols = cols[1:]
		samples = []sample{
			{"", "certificates.cert-manager.io", "Active", "cert-manager.io/v1", 90 * 24 * time.Hour},
			{"", "prometheusrules.monitoring.coreos.com", "Active", "monitoring.coreos.com/v1", 45 * 24 * time.Hour},
			{"", "rollouts.argoproj.io", "Active", "argoproj.io/v1alpha1", 32 * 24 * time.Hour},
		}
	case k8s.GVRPersistentVolumeClaim:
		samples = []sample{
			{"payments", "data-postgres-payments-0", "Bound", "200Gi gp3-encrypted", 29 * 24 * time.Hour},
			{"observability", "prometheus-db-0", "Bound", "100Gi gp3", 18 * 24 * time.Hour},
		}
	case k8s.GVRHPAs:
		samples = []sample{
			{"payments", "billing-api-hpa", "Active", "CPU 62%/70% (2-10 pods)", 14 * 24 * time.Hour},
			{"default", "web-frontend-hpa", "Active", "CPU 28%/65% (3-12 pods)", 7 * 24 * time.Hour},
		}
	case k8s.GVRReplicaSets:
		samples = []sample{
			{"payments", "billing-api-7d9f4", "Degraded", "2/3 ready", 4 * 24 * time.Hour},
			{"payments", "checkout-svc-6b91", "Ready", "2/2 ready", 6 * 24 * time.Hour},
			{"default", "web-frontend-55c9d", "Ready", "3/3 ready", 7 * 24 * time.Hour},
		}
	default:
		samples = []sample{
			{"payments", "default-" + gvr.Resource, "Active", "demo sample", 10 * 24 * time.Hour},
		}
	}

	var rows []k8s.Row
	for _, s := range samples {
		if s.ns != "" && !matchesNS(s.ns, opts.Namespace) {
			continue
		}
		cells := []string{}
		if allNS {
			cells = append(cells, s.ns)
		}
		cells = append(cells, s.name, s.status, s.info, k8s.FormatAge(s.age))
		rows = append(rows, k8s.Row{
			UID: gvr.Resource + "-" + s.ns + "-" + s.name, Name: s.name, Namespace: s.ns, Kind: title, GVR: gvr,
			Cells: cells, Status: k8s.ClassifyStatus(s.status), StatusText: s.status, Age: s.age,
			SortValues: map[string]any{"namespace": s.ns, "name": s.name, "status": s.status, "age": int64(s.age)},
		})
	}
	return k8s.TableData{GVR: gvr, Title: title, Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: now}
}

func (p *Provider) Watch(ctx context.Context, gvr k8s.GVR, namespace string) (<-chan k8s.WatchEvent, error) {
	ch := make(chan k8s.WatchEvent, 16)
	p.mu.Lock()
	p.watchers = append(p.watchers, ch)
	p.mu.Unlock()

	go func() {
		<-ctx.Done()
		p.mu.Lock()
		for i, w := range p.watchers {
			if w == ch {
				p.watchers = append(p.watchers[:i], p.watchers[i+1:]...)
				break
			}
		}
		p.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

func (p *Provider) Summary(_ context.Context, gvr k8s.GVR, namespace, name string) (k8s.ResourceSummary, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if gvr == k8s.GVRPods {
		for _, pod := range p.pods {
			if pod.Name == name && (namespace == "" || pod.Namespace == namespace) {
				var evs []k8s.EventInfo
				for _, e := range p.events {
					if strings.Contains(e.Object, pod.Name) {
						evs = append(evs, e)
					}
				}
				conds := []k8s.ConditionInfo{
					{Type: "PodScheduled", Status: "True", Age: k8s.FormatAge(pod.Age)},
					{Type: "Initialized", Status: "True", Age: k8s.FormatAge(pod.Age)},
					{Type: "Ready", Status: fmt.Sprintf("%v", pod.StatusLevel == k8s.StatusOK), Reason: pod.Reason, Age: k8s.FormatAge(pod.Age)},
				}
				return k8s.ResourceSummary{
					Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", GVR: gvr, UID: pod.UID,
					Age: k8s.FormatAge(pod.Age), Status: pod.Status, StatusLevel: pod.StatusLevel, StatusReason: pod.Reason,
					Metadata: []k8s.KV{
						{Key: "Node", Value: fmt.Sprintf("%s (%s)", pod.Node, pod.IP)},
						{Key: "Owner", Value: pod.OwnerKind + "/" + pod.OwnerName},
						{Key: "Ready", Value: fmt.Sprintf("%d/%d (restarts: %d)", pod.Ready, pod.Total, pod.Restarts)},
						{Key: "Usage", Value: fmt.Sprintf("CPU %s · MEM %s", k8s.FormatMillicores(pod.CPUm), k8s.FormatBytes(pod.MEMBytes))},
					},
					Labels:     pod.Labels,
					Conditions: conds,
					Containers: pod.Containers,
					Events:     evs,
				}, nil
			}
		}
	}

	if gvr == k8s.GVRDeployments {
		for _, d := range p.deployments {
			if d.Name == name && (namespace == "" || d.Namespace == namespace) {
				lvl := k8s.StatusOK
				st := "Available"
				if d.Ready < d.Desired {
					lvl = k8s.StatusWarning
					st = "Degraded"
				}
				return k8s.ResourceSummary{
					Name: d.Name, Namespace: d.Namespace, Kind: "Deployment", GVR: gvr, UID: d.UID,
					Age: k8s.FormatAge(d.Age), Status: st, StatusLevel: lvl,
					Metadata: []k8s.KV{
						{Key: "Replicas", Value: fmt.Sprintf("%d ready / %d desired", d.Ready, d.Desired)},
						{Key: "Image", Value: d.Image},
						{Key: "Strategy", Value: "RollingUpdate (maxSurge 25%, maxUnavailable 25%)"},
					},
					Labels: d.Labels,
					Conditions: []k8s.ConditionInfo{
						{Type: "Available", Status: fmt.Sprintf("%v", d.Ready == d.Desired), Age: k8s.FormatAge(d.Age)},
						{Type: "Progressing", Status: "True", Age: k8s.FormatAge(d.Age)},
					},
				}, nil
			}
		}
	}

	if gvr == k8s.GVRSecrets {
		for _, s := range p.secrets {
			if s.Name == name && (namespace == "" || s.Namespace == namespace) {
				var dec []k8s.KV
				for k, v := range s.Data {
					dec = append(dec, k8s.KV{Key: k, Value: v})
				}
				sort.Slice(dec, func(i, j int) bool { return dec[i].Key < dec[j].Key })
				return k8s.ResourceSummary{
					Name: s.Name, Namespace: s.Namespace, Kind: "Secret", GVR: gvr,
					Age: k8s.FormatAge(s.Age), Status: s.Type, StatusLevel: k8s.StatusOK,
					Metadata:    []k8s.KV{{Key: "Type", Value: s.Type}, {Key: "Keys", Value: fmt.Sprintf("%d entries (press x to decode)", len(s.Data))}},
					DecodedData: dec,
				}, nil
			}
		}
	}

	if gvr == k8s.GVRNodes {
		for _, n := range p.nodes {
			if n.Name == name {
				st := n.Status
				lvl := k8s.StatusOK
				if n.Unschedulable {
					st = "Ready,Cordoned"
					lvl = k8s.StatusTerminating
				}
				return k8s.ResourceSummary{
					Name: n.Name, Kind: "Node", GVR: gvr, Age: k8s.FormatAge(n.Age), Status: st, StatusLevel: lvl,
					Metadata: []k8s.KV{
						{Key: "Role", Value: n.Role},
						{Key: "Kubelet", Value: n.Version},
						{Key: "IP", Value: n.InternalIP},
						{Key: "OS / Kernel", Value: n.OS + " / " + n.Kernel},
						{Key: "CPU", Value: fmt.Sprintf("%s / %s", k8s.FormatMillicores(n.CPUm), k8s.FormatMillicores(n.CPUCapM))},
						{Key: "Memory", Value: fmt.Sprintf("%s / %s", k8s.FormatBytes(n.MEMBytes), k8s.FormatBytes(n.MEMCapBytes))},
					},
					Labels: n.Labels,
				}, nil
			}
		}
	}

	return k8s.ResourceSummary{
		Name: name, Namespace: namespace, Kind: gvr.Resource, GVR: gvr,
		Status: "Active", StatusLevel: k8s.StatusOK,
		Metadata: []k8s.KV{{Key: "Resource", Value: gvr.String()}, {Key: "Namespace", Value: namespace}},
	}, nil
}

func (p *Provider) YAML(_ context.Context, gvr k8s.GVR, namespace, name string, showManagedFields bool) (string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if gvr == k8s.GVRPods {
		for _, pod := range p.pods {
			if pod.Name == name && (namespace == "" || pod.Namespace == namespace) {
				if pod.YAMLOverride != "" {
					return pod.YAMLOverride, nil
				}
				var sb strings.Builder
				sb.WriteString("apiVersion: v1\nkind: Pod\nmetadata:\n")
				fmt.Fprintf(&sb, "  name: %s\n  namespace: %s\n  uid: %s\n", pod.Name, pod.Namespace, pod.UID)
				if len(pod.Labels) > 0 {
					sb.WriteString("  labels:\n")
					for k, v := range pod.Labels {
						fmt.Fprintf(&sb, "    %s: %s\n", k, v)
					}
				}
				if showManagedFields {
					sb.WriteString("  managedFields:\n    - manager: kube-controller-manager\n      operation: Update\n      apiVersion: v1\n")
				}
				sb.WriteString("spec:\n")
				fmt.Fprintf(&sb, "  nodeName: %s\n  restartPolicy: Always\n  containers:\n", pod.Node)
				for _, c := range pod.Containers {
					fmt.Fprintf(&sb, "    - name: %s\n      image: %s\n", c.Name, c.Image)
					sb.WriteString("      resources:\n        requests:\n          cpu: 100m\n          memory: 128Mi\n        limits:\n          cpu: 500m\n          memory: 512Mi\n")
					if len(c.Ports) > 0 {
						sb.WriteString("      ports:\n")
						for _, pt := range c.Ports {
							fmt.Fprintf(&sb, "        - name: %s\n          containerPort: %d\n          protocol: %s\n", pt.Name, pt.Port, pt.Protocol)
						}
					}
				}
				sb.WriteString("status:\n")
				fmt.Fprintf(&sb, "  phase: %s\n  podIP: %s\n", pod.Status, pod.IP)
				return sb.String(), nil
			}
		}
	}

	if gvr == k8s.GVRSecrets {
		for _, s := range p.secrets {
			if s.Name == name && (namespace == "" || s.Namespace == namespace) {
				var sb strings.Builder
				fmt.Fprintf(&sb, "apiVersion: v1\nkind: Secret\ntype: %s\nmetadata:\n  name: %s\n  namespace: %s\ndata:\n", s.Type, s.Name, s.Namespace)
				for k, v := range s.Data {
					fmt.Fprintf(&sb, "  %s: %s\n", k, base64.StdEncoding.EncodeToString([]byte(v)))
				}
				return sb.String(), nil
			}
		}
	}

	if gvr == k8s.GVRHelmReleases {
		for _, hr := range p.helm {
			if hr.Name == name && (namespace == "" || hr.Namespace == namespace) {
				return "# --- VALUES ---\n" + hr.ValuesYAML + "\n# --- MANIFEST ---\n" + hr.ManifestYAML, nil
			}
		}
	}

	return fmt.Sprintf("apiVersion: %s\nkind: %s\nmetadata:\n  name: %s\n  namespace: %s\nstatus:\n  phase: Active\n",
		gvr.Version, gvr.Resource, name, namespace), nil
}

func (p *Provider) Describe(ctx context.Context, gvr k8s.GVR, namespace, name string) (string, error) {
	sum, err := p.Summary(ctx, gvr, namespace, name)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Name:         %s\n", sum.Name)
	if sum.Namespace != "" {
		fmt.Fprintf(&sb, "Namespace:    %s\n", sum.Namespace)
	}
	fmt.Fprintf(&sb, "Kind:         %s\n", sum.Kind)
	fmt.Fprintf(&sb, "Status:       %s\n", sum.Status)
	if sum.StatusReason != "" {
		fmt.Fprintf(&sb, "Reason:       %s\n", sum.StatusReason)
	}
	fmt.Fprintf(&sb, "Age:          %s\n", sum.Age)
	for _, kv := range sum.Metadata {
		fmt.Fprintf(&sb, "%-13s %s\n", kv.Key+":", kv.Value)
	}
	if len(sum.Labels) > 0 {
		sb.WriteString("\nLabels:\n")
		for k, v := range sum.Labels {
			fmt.Fprintf(&sb, "  %s=%s\n", k, v)
		}
	}
	if len(sum.Containers) > 0 {
		sb.WriteString("\nContainers:\n")
		for _, c := range sum.Containers {
			fmt.Fprintf(&sb, "  %s:\n    Image:      %s\n    State:      %s (%s)\n    Ready:      %v\n    Restarts:   %d\n    CPU / MEM:  %s / %s\n",
				c.Name, c.Image, c.State, c.Reason, c.Ready, c.Restarts, c.CPU, c.MEM)
		}
	}
	if len(sum.Conditions) > 0 {
		sb.WriteString("\nConditions:\n")
		for _, c := range sum.Conditions {
			fmt.Fprintf(&sb, "  %-16s %-8s %s\n", c.Type, c.Status, c.Reason)
		}
	}
	if len(sum.Events) > 0 {
		sb.WriteString("\nEvents:\n  Type     Reason            Age   Message\n  ----     ------            ---   -------\n")
		for _, e := range sum.Events {
			fmt.Fprintf(&sb, "  %-8s %-17s %-5s %s\n", e.Type, e.Reason, e.Age, e.Message)
		}
	}
	return sb.String(), nil
}

func (p *Provider) DecodeSecret(_ context.Context, namespace, name string) ([]k8s.KV, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, s := range p.secrets {
		if s.Name == name && (namespace == "" || s.Namespace == namespace) {
			var out []k8s.KV
			for k, v := range s.Data {
				out = append(out, k8s.KV{Key: k, Value: v})
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
			return out, nil
		}
	}
	return nil, fmt.Errorf("secret %s/%s not found", namespace, name)
}

func (p *Provider) PodContainers(_ context.Context, namespace, podName string) ([]k8s.ContainerInfo, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, pod := range p.pods {
		if pod.Name == podName && (namespace == "" || pod.Namespace == namespace) {
			return append([]k8s.ContainerInfo(nil), pod.Containers...), nil
		}
	}
	return nil, nil
}

func (p *Provider) ResourcePorts(_ context.Context, gvr k8s.GVR, namespace, name string) ([]k8s.PortInfo, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if gvr == k8s.GVRPods {
		for _, pod := range p.pods {
			if pod.Name == name && (namespace == "" || pod.Namespace == namespace) {
				var out []k8s.PortInfo
				for _, c := range pod.Containers {
					out = append(out, c.Ports...)
				}
				return out, nil
			}
		}
	}
	if gvr == k8s.GVRServices {
		for _, svc := range p.services {
			if svc.Name == name && (namespace == "" || svc.Namespace == namespace) {
				return append([]k8s.PortInfo(nil), svc.Ports...), nil
			}
		}
	}
	return []k8s.PortInfo{{Name: "http", Protocol: "TCP", Port: 8080}}, nil
}

func (p *Provider) StreamLogs(ctx context.Context, opts k8s.LogOptions) (<-chan k8s.LogLine, error) {
	ch := make(chan k8s.LogLine, 128)
	containers, _ := p.PodContainers(ctx, opts.Namespace, opts.Pod)
	cName := opts.Container
	if cName == "" && len(containers) > 0 {
		cName = containers[0].Name
	}
	if cName == "" {
		cName = "app"
	}

	go func() {
		defer close(ch)
		now := time.Now().Add(-30 * time.Second)
		seedLines := []struct {
			ctr  string
			text string
			err  bool
		}{
			{cName, fmt.Sprintf(`{"level":"info","ts":"%s","pod":"%s","msg":"starting HTTP server","addr":":8080","version":"v2.18.4"}`, now.Format(time.RFC3339), opts.Pod), false},
			{cName, fmt.Sprintf(`{"level":"info","ts":"%s","msg":"connected to postgres-payments:5432","pool_size":24,"latency_ms":3.2}`, now.Add(2*time.Second).Format(time.RFC3339)), false},
			{"envoy-proxy", "[INFO] upstream cluster billing_backend healthy (endpoints=3, rtt=1.4ms)", false},
			{cName, fmt.Sprintf(`{"level":"info","ts":"%s","method":"POST","path":"/v2/charges","status":201,"duration_ms":18.4,"req_id":"req_9a82f"}`, now.Add(5*time.Second).Format(time.RFC3339)), false},
			{cName, fmt.Sprintf(`{"level":"warn","ts":"%s","msg":"heap allocation approaching container limit","heap_mb":468,"limit_mb":512}`, now.Add(9*time.Second).Format(time.RFC3339)), false},
			{cName, fmt.Sprintf(`{"level":"debug","ts":"%s","msg":"cache hit ratio evaluated","hit_rate":0.942,"entries":18420}`, now.Add(11*time.Second).Format(time.RFC3339)), false},
			{cName, fmt.Sprintf(`{"level":"error","ts":"%s","msg":"batch ledger export exceeded memory budget","err":"runtime: out of memory","batch_size":50000}`, now.Add(14*time.Second).Format(time.RFC3339)), true},
			{"envoy-proxy", "[WARN] upstream reset before response started (pod=" + opts.Pod + ", code=503)", true},
			{cName, fmt.Sprintf(`{"level":"info","ts":"%s","method":"GET","path":"/healthz","status":200,"duration_ms":0.8}`, now.Add(18*time.Second).Format(time.RFC3339)), false},
		}

		for i, sl := range seedLines {
			ctr := sl.ctr
			if opts.Container != "" && ctr != opts.Container {
				continue
			}
			if len(containers) == 1 && ctr == "envoy-proxy" {
				ctr = cName
			}
			select {
			case <-ctx.Done():
				return
			case ch <- k8s.LogLine{Timestamp: now.Add(time.Duration(i*2) * time.Second), Container: ctr, Text: sl.text, IsError: sl.err}:
			}
		}

		if !opts.Follow {
			return
		}

		ticker := time.NewTicker(1800 * time.Millisecond)
		defer ticker.Stop()
		liveTemplates := []string{
			`{"level":"info","method":"POST","path":"/v2/invoices","status":200,"duration_ms":14.2,"trace":"tr_%04x"}`,
			`{"level":"info","method":"GET","path":"/v2/balances","status":200,"duration_ms":4.9,"trace":"tr_%04x"}`,
			`{"level":"warn","msg":"slow query detected on ledger_entries","duration_ms":342,"trace":"tr_%04x"}`,
			`{"level":"debug","msg":"metrics scraped by prometheus-k8s-0","series":412,"trace":"tr_%04x"}`,
			`{"level":"error","msg":"webhook delivery retry scheduled","attempt":2,"status":502,"trace":"tr_%04x"}`,
		}
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ticker.C:
				idx := rand.Intn(len(liveTemplates))
				line := fmt.Sprintf(liveTemplates[idx], rand.Intn(0xffff))
				ch <- k8s.LogLine{
					Timestamp: t,
					Container: cName,
					Text:      line,
					IsError:   idx == 4,
				}
			}
		}
	}()
	return ch, nil
}

func (p *Provider) Delete(_ context.Context, gvr k8s.GVR, namespace, name string, _ k8s.DeleteOptions) error {
	if p.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gvr == k8s.GVRPods {
		for i, pod := range p.pods {
			if pod.Name == name && (namespace == "" || pod.Namespace == namespace) {
				p.pods = append(p.pods[:i], p.pods[i+1:]...)
				go p.notify(gvr, namespace)
				return nil
			}
		}
	}
	if gvr == k8s.GVRDeployments {
		for i, d := range p.deployments {
			if d.Name == name && (namespace == "" || d.Namespace == namespace) {
				p.deployments = append(p.deployments[:i], p.deployments[i+1:]...)
				go p.notify(gvr, namespace)
				return nil
			}
		}
	}
	if gvr == k8s.GVRPortForwards {
		for i, pf := range p.portFwds {
			if pf.ID == name || pf.ResourceKind+"/"+pf.ResourceName == name {
				pf.Stop()
				p.portFwds = append(p.portFwds[:i], p.portFwds[i+1:]...)
				go p.notify(gvr, "")
				return nil
			}
		}
	}
	return nil
}

func (p *Provider) Scale(_ context.Context, gvr k8s.GVR, namespace, name string, replicas int32) error {
	if p.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range p.deployments {
		if d.Name == name && (namespace == "" || d.Namespace == namespace) {
			d.Desired = replicas
			d.Ready = replicas
			d.UpToDate = replicas
			d.Available = replicas
			go p.notify(gvr, namespace)
			return nil
		}
	}
	return fmt.Errorf("deployment %s/%s not found", namespace, name)
}

func (p *Provider) RolloutRestart(_ context.Context, gvr k8s.GVR, namespace, name string) error {
	if p.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pod := range p.pods {
		if pod.OwnerName == name && (namespace == "" || pod.Namespace == namespace) {
			pod.Age = 2 * time.Second
			pod.Status = "Running"
			pod.StatusLevel = k8s.StatusOK
			pod.Restarts = 0
		}
	}
	p.events = append([]k8s.EventInfo{{
		Type: "Normal", Reason: "RolloutRestart", Message: "Restarted pods for " + name,
		Object: "Deployment/" + name, Namespace: namespace, Count: 1, Age: "1s", LastSeen: time.Now(),
	}}, p.events...)
	go p.notify(gvr, namespace)
	return nil
}

func (p *Provider) TriggerCronJob(_ context.Context, namespace, name string) (string, error) {
	if p.readOnly {
		return "", fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	jobName := fmt.Sprintf("%s-manual-%04d", name, rand.Intn(9999))
	p.jobs = append([]*mockJob{{
		Name: jobName, Namespace: namespace, Completions: "0/1", Duration: "1s",
		Status: "Running", Level: k8s.StatusOK, OwnerCron: name, Age: time.Second,
	}}, p.jobs...)
	go p.notify(k8s.GVRJobs, namespace)
	return jobName, nil
}

func (p *Provider) CordonNode(_ context.Context, name string, cordon bool) error {
	if p.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range p.nodes {
		if n.Name == name {
			n.Unschedulable = cordon
			go p.notify(k8s.GVRNodes, "")
			return nil
		}
	}
	return fmt.Errorf("node %s not found", name)
}

func (p *Provider) DrainNode(_ context.Context, name string) (int, error) {
	if p.readOnly {
		return 0, fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	evicted := 0
	for _, n := range p.nodes {
		if n.Name == name {
			n.Unschedulable = true
		}
	}
	var kept []*mockPod
	for _, pod := range p.pods {
		if pod.Node == name && pod.OwnerKind != "DaemonSet" {
			evicted++
			continue
		}
		kept = append(kept, pod)
	}
	p.pods = kept
	go p.notify(k8s.GVRNodes, "")
	return evicted, nil
}

func (p *Provider) ApplyYAML(_ context.Context, gvr k8s.GVR, namespace, name, rawYAML string) error {
	if p.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gvr == k8s.GVRPods {
		for _, pod := range p.pods {
			if pod.Name == name && (namespace == "" || pod.Namespace == namespace) {
				pod.YAMLOverride = rawYAML
				return nil
			}
		}
	}
	return nil
}

func (p *Provider) ShellCmd(namespace, pod, container string) (*exec.Cmd, error) {
	banner := fmt.Sprintf("echo '--- k1s DEMO shell: %s/%s (%s) ---'; exec ${SHELL:-/bin/sh}", namespace, pod, container)
	return exec.Command("/bin/sh", "-c", banner), nil
}

func (p *Provider) AttachCmd(namespace, pod, container string) (*exec.Cmd, error) {
	return p.ShellCmd(namespace, pod, container)
}

func (p *Provider) NodeShellCmd(nodeName string) (*exec.Cmd, error) {
	banner := fmt.Sprintf("echo '--- k1s DEMO node shell: %s ---'; exec ${SHELL:-/bin/sh}", nodeName)
	return exec.Command("/bin/sh", "-c", banner), nil
}

func (p *Provider) StartPortForward(_ context.Context, spec k8s.PortForwardSpec) (*k8s.PortForwardSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextPFID++
	addr := spec.Address
	if addr == "" {
		addr = "127.0.0.1"
	}
	sess := &k8s.PortForwardSession{
		ID:           fmt.Sprintf("pf-%d", p.nextPFID),
		Namespace:    spec.Namespace,
		ResourceKind: spec.ResourceKind,
		ResourceName: spec.ResourceName,
		Container:    spec.Container,
		Address:      addr,
		LocalPort:    spec.LocalPort,
		RemotePort:   spec.RemotePort,
		StartedAt:    time.Now(),
		Status:       "Active (Demo)",
	}
	p.portFwds = append(p.portFwds, sess)
	go p.notify(k8s.GVRPortForwards, "")
	return sess, nil
}

func (p *Provider) StopPortForward(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, pf := range p.portFwds {
		if pf.ID == id {
			pf.Stop()
			p.portFwds = append(p.portFwds[:i], p.portFwds[i+1:]...)
			go p.notify(k8s.GVRPortForwards, "")
			return nil
		}
	}
	return fmt.Errorf("port-forward %s not found", id)
}

func (p *Provider) PortForwards() []*k8s.PortForwardSession {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]*k8s.PortForwardSession(nil), p.portFwds...)
}

func (p *Provider) XRay(_ context.Context, gvr k8s.GVR, namespace string) (*k8s.XRayNode, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	nsLabel := namespace
	if nsLabel == "" || nsLabel == "all" {
		nsLabel = "all namespaces"
	}
	root := &k8s.XRayNode{
		ID: "root", Kind: "Cluster", Name: fmt.Sprintf("%s (%s)", p.currentCtx, nsLabel),
		Status: "Live", StatusLevel: k8s.StatusOK,
	}

	for _, d := range p.deployments {
		if !matchesNS(d.Namespace, namespace) {
			continue
		}
		dLvl := k8s.StatusOK
		dSt := fmt.Sprintf("%d/%d ready", d.Ready, d.Desired)
		if d.Ready < d.Desired {
			dLvl = k8s.StatusWarning
		}
		depNode := &k8s.XRayNode{
			ID: d.UID, Kind: "Deployment", GVR: k8s.GVRDeployments,
			Name: d.Name, Namespace: d.Namespace, Status: dSt, StatusLevel: dLvl, Info: d.Image,
		}
		for _, pod := range p.pods {
			if pod.OwnerName == d.Name && pod.Namespace == d.Namespace {
				podNode := &k8s.XRayNode{
					ID: pod.UID, Kind: "Pod", GVR: k8s.GVRPods,
					Name: pod.Name, Namespace: pod.Namespace, Status: pod.Status, StatusLevel: pod.StatusLevel,
					Info: fmt.Sprintf("node:%s cpu:%s mem:%s", pod.Node, k8s.FormatMillicores(pod.CPUm), k8s.FormatBytes(pod.MEMBytes)),
				}
				for _, c := range pod.Containers {
					podNode.Children = append(podNode.Children, &k8s.XRayNode{
						ID: pod.UID + "/" + c.Name, Kind: "Container", GVR: k8s.GVRContainers,
						Name: c.Name, Namespace: pod.Namespace, Status: c.State, StatusLevel: c.StatusLevel, Info: c.Image,
					})
				}
				depNode.Children = append(depNode.Children, podNode)
			}
		}
		// Attach matching services
		for _, svc := range p.services {
			if svc.Namespace == d.Namespace && svc.Selector["app"] != "" && svc.Selector["app"] == d.Labels["app"] {
				depNode.Children = append(depNode.Children, &k8s.XRayNode{
					ID: "svc-" + svc.Name, Kind: "Service", GVR: k8s.GVRServices,
					Name: svc.Name, Namespace: svc.Namespace, Status: svc.Type, StatusLevel: k8s.StatusCompleted, Info: svc.ClusterIP,
				})
			}
		}
		root.Children = append(root.Children, depNode)
	}
	return root, nil
}

func (p *Provider) Pulse(ctx context.Context, namespace string) (k8s.PulseSnapshot, error) {
	info, _ := p.ClusterInfo(ctx)
	p.mu.RLock()
	defer p.mu.RUnlock()

	var podOK, podWarn, podErr, podTot int
	var topCPU, topMEM []k8s.ResourceUsageItem
	for _, pod := range p.pods {
		if !matchesNS(pod.Namespace, namespace) {
			continue
		}
		podTot++
		switch pod.StatusLevel {
		case k8s.StatusOK, k8s.StatusCompleted:
			podOK++
		case k8s.StatusPending, k8s.StatusWarning, k8s.StatusTerminating:
			podWarn++
		default:
			podErr++
		}
		topCPU = append(topCPU, k8s.ResourceUsageItem{Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", Value: k8s.FormatMillicores(pod.CPUm), Percent: min(100, float64(pod.CPUm)/12.0)})
		topMEM = append(topMEM, k8s.ResourceUsageItem{Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", Value: k8s.FormatBytes(pod.MEMBytes), Percent: min(100, float64(pod.MEMBytes)/(4200*1024*1024)*100)})
	}
	sort.Slice(topCPU, func(i, j int) bool { return topCPU[i].Percent > topCPU[j].Percent })
	sort.Slice(topMEM, func(i, j int) bool { return topMEM[i].Percent > topMEM[j].Percent })
	if len(topCPU) > 5 {
		topCPU = topCPU[:5]
	}
	if len(topMEM) > 5 {
		topMEM = topMEM[:5]
	}

	var depOK, depWarn, depTot int
	for _, d := range p.deployments {
		if !matchesNS(d.Namespace, namespace) {
			continue
		}
		depTot++
		if d.Ready == d.Desired {
			depOK++
		} else {
			depWarn++
		}
	}

	var warns []k8s.EventInfo
	for _, e := range p.events {
		if e.Type == "Warning" && matchesNS(e.Namespace, namespace) {
			warns = append(warns, e)
		}
	}

	return k8s.PulseSnapshot{
		Cluster: info,
		Workloads: []k8s.WorkloadHealth{
			{Name: "Pods", GVR: k8s.GVRPods, Healthy: podOK, Warning: podWarn, Failed: podErr, Total: podTot},
			{Name: "Deployments", GVR: k8s.GVRDeployments, Healthy: depOK, Warning: depWarn, Total: depTot},
			{Name: "Nodes", GVR: k8s.GVRNodes, Healthy: info.NodesReady, Warning: info.NodesTotal - info.NodesReady, Total: info.NodesTotal},
			{Name: "Services", GVR: k8s.GVRServices, Healthy: len(p.services), Total: len(p.services)},
			{Name: "CronJobs", GVR: k8s.GVRCronJobs, Healthy: len(p.cronJobs), Total: len(p.cronJobs)},
			{Name: "Helm", GVR: k8s.GVRHelmReleases, Healthy: len(p.helm), Total: len(p.helm)},
		},
		RecentWarnings: warns,
		TopCPU:         topCPU,
		TopMEM:         topMEM,
		UpdatedAt:      time.Now(),
	}, nil
}

func (p *Provider) HelmReleases(_ context.Context, namespace string) ([]k8s.HelmRelease, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var out []k8s.HelmRelease
	for _, hr := range p.helm {
		if matchesNS(hr.Namespace, namespace) {
			out = append(out, hr)
		}
	}
	return out, nil
}

func (p *Provider) Close() error { return nil }
