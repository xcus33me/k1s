package k8s

import (
	"fmt"
	"strings"
	"time"
)

// BuiltinResources returns metadata for all standard Kubernetes & k1s virtual resources.
func BuiltinResources() []ResourceMeta {
	return []ResourceMeta{
		{GVR: GVRPods, Kind: "Pod", Singular: "pod", ShortNames: []string{"po", "pod", "pods"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRDeployments, Kind: "Deployment", Singular: "deployment", ShortNames: []string{"deploy", "dp", "dep", "deployments"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRReplicaSets, Kind: "ReplicaSet", Singular: "replicaset", ShortNames: []string{"rs", "replicaset", "replicasets"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRStatefulSets, Kind: "StatefulSet", Singular: "statefulset", ShortNames: []string{"sts", "statefulset", "statefulsets"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRDaemonSets, Kind: "DaemonSet", Singular: "daemonset", ShortNames: []string{"ds", "daemonset", "daemonsets"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRJobs, Kind: "Job", Singular: "job", ShortNames: []string{"job", "jobs"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRCronJobs, Kind: "CronJob", Singular: "cronjob", ShortNames: []string{"cj", "cronjob", "cronjobs"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRHPAs, Kind: "HorizontalPodAutoscaler", Singular: "hpa", ShortNames: []string{"hpa", "horizontalpodautoscalers"}, Namespaced: true, Category: "Workloads"},
		{GVR: GVRServices, Kind: "Service", Singular: "service", ShortNames: []string{"svc", "service", "services"}, Namespaced: true, Category: "Network"},
		{GVR: GVREndpoints, Kind: "Endpoints", Singular: "endpoints", ShortNames: []string{"ep", "endpoints"}, Namespaced: true, Category: "Network"},
		{GVR: GVRIngresses, Kind: "Ingress", Singular: "ingress", ShortNames: []string{"ing", "ingress", "ingresses"}, Namespaced: true, Category: "Network"},
		{GVR: GVRNetworkPolicies, Kind: "NetworkPolicy", Singular: "networkpolicy", ShortNames: []string{"netpol", "np", "networkpolicies"}, Namespaced: true, Category: "Network"},
		{GVR: GVRConfigMaps, Kind: "ConfigMap", Singular: "configmap", ShortNames: []string{"cm", "configmap", "configmaps"}, Namespaced: true, Category: "Config"},
		{GVR: GVRSecrets, Kind: "Secret", Singular: "secret", ShortNames: []string{"sec", "secret", "secrets"}, Namespaced: true, Category: "Config"},
		{GVR: GVRPersistentVolumeClaim, Kind: "PersistentVolumeClaim", Singular: "pvc", ShortNames: []string{"pvc", "persistentvolumeclaims"}, Namespaced: true, Category: "Storage"},
		{GVR: GVRPersistentVolumes, Kind: "PersistentVolume", Singular: "pv", ShortNames: []string{"pv", "persistentvolumes"}, Namespaced: false, Category: "Storage"},
		{GVR: GVRNodes, Kind: "Node", Singular: "node", ShortNames: []string{"no", "node", "nodes"}, Namespaced: false, Category: "Cluster"},
		{GVR: GVRNamespaces, Kind: "Namespace", Singular: "namespace", ShortNames: []string{"ns", "namespace", "namespaces"}, Namespaced: false, Category: "Cluster"},
		{GVR: GVREvents, Kind: "Event", Singular: "event", ShortNames: []string{"ev", "event", "events"}, Namespaced: true, Category: "Cluster"},
		{GVR: GVRCRDs, Kind: "CustomResourceDefinition", Singular: "crd", ShortNames: []string{"crd", "crds", "customresourcedefinitions"}, Namespaced: false, Category: "Cluster"},
		{GVR: GVRServiceAccounts, Kind: "ServiceAccount", Singular: "serviceaccount", ShortNames: []string{"sa", "serviceaccounts"}, Namespaced: true, Category: "RBAC"},
		{GVR: GVRRoles, Kind: "Role", Singular: "role", ShortNames: []string{"role", "roles"}, Namespaced: true, Category: "RBAC"},
		{GVR: GVRClusterRoles, Kind: "ClusterRole", Singular: "clusterrole", ShortNames: []string{"cr", "clusterrole", "clusterroles"}, Namespaced: false, Category: "RBAC"},
		{GVR: GVRRoleBindings, Kind: "RoleBinding", Singular: "rolebinding", ShortNames: []string{"rb", "rolebinding", "rolebindings"}, Namespaced: true, Category: "RBAC"},
		{GVR: GVRClusterRoleBindings, Kind: "ClusterRoleBinding", Singular: "clusterrolebinding", ShortNames: []string{"crb", "clusterrolebinding", "clusterrolebindings"}, Namespaced: false, Category: "RBAC"},
		{GVR: GVRContexts, Kind: "Context", Singular: "context", ShortNames: []string{"ctx", "context", "contexts"}, Namespaced: false, Category: "k1s"},
		{GVR: GVRPortForwards, Kind: "PortForward", Singular: "portforward", ShortNames: []string{"pf", "portforward", "portforwards"}, Namespaced: false, Category: "k1s"},
		{GVR: GVRHelmReleases, Kind: "HelmRelease", Singular: "helm", ShortNames: []string{"hm", "helm", "releases"}, Namespaced: true, Category: "k1s"},
	}
}

// ResolveFromList resolves a command token (short name, singular, plural, kind, or full GVR) against a resource list.
func ResolveFromList(resources []ResourceMeta, query string) (ResourceMeta, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ResourceMeta{}, false
	}
	for _, r := range resources {
		if strings.ToLower(r.GVR.Resource) == q ||
			strings.ToLower(r.Singular) == q ||
			strings.ToLower(r.Kind) == q ||
			strings.ToLower(r.GVR.String()) == q {
			return r, true
		}
		for _, sn := range r.ShortNames {
			if strings.ToLower(sn) == q {
				return r, true
			}
		}
	}
	return ResourceMeta{}, false
}

// FormatAge formats a duration in compact Kubernetes style (e.g. 12s, 5m, 3h, 14d).
func FormatAge(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// FormatMillicores formats CPU millicores concisely.
func FormatMillicores(m int64) string {
	if m < 0 {
		return "n/a"
	}
	return fmt.Sprintf("%dm", m)
}

// FormatBytes formats memory bytes into Ki/Mi/Gi.
func FormatBytes(b int64) string {
	if b < 0 {
		return "n/a"
	}
	const (
		ki = 1024
		mi = 1024 * ki
		gi = 1024 * mi
	)
	switch {
	case b >= gi:
		return fmt.Sprintf("%.1fGi", float64(b)/float64(gi))
	case b >= mi:
		return fmt.Sprintf("%dMi", b/mi)
	case b >= ki:
		return fmt.Sprintf("%dKi", b/ki)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// ClassifyStatus maps common Kubernetes status strings to a semantic StatusLevel.
func ClassifyStatus(status string) StatusLevel {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case s == "running" || s == "active" || s == "ready" || s == "bound" || s == "available" || s == "deployed" || s == "healthy" || s == "true" || s == "normal":
		return StatusOK
	case s == "completed" || s == "succeeded" || s == "complete":
		return StatusCompleted
	case strings.Contains(s, "terminat") || strings.Contains(s, "evict") || strings.Contains(s, "unschedulable") || strings.Contains(s, "cordoned"):
		return StatusTerminating
	case strings.Contains(s, "pend") || strings.Contains(s, "init") || strings.Contains(s, "creating") || strings.Contains(s, "waiting") || strings.Contains(s, "progress") || strings.Contains(s, "superseded"):
		return StatusPending
	case strings.Contains(s, "warn") || strings.Contains(s, "degrad") || strings.Contains(s, "backoff") && !strings.Contains(s, "crash") && !strings.Contains(s, "image"):
		return StatusWarning
	case strings.Contains(s, "err") || strings.Contains(s, "fail") || strings.Contains(s, "crash") || strings.Contains(s, "oom") || strings.Contains(s, "notready") || strings.Contains(s, "lost") || strings.Contains(s, "invalid"):
		return StatusError
	default:
		return StatusUnknown
	}
}
