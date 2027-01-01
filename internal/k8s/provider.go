package k8s

import (
	"context"
	"io"
	"os/exec"
	"time"
)

// GVR identifies a Kubernetes resource type (Group/Version/Resource).
type GVR struct {
	Group    string `yaml:"group" json:"group"`
	Version  string `yaml:"version" json:"version"`
	Resource string `yaml:"resource" json:"resource"`
}

// String returns a canonical identifier such as "apps/v1/deployments" or "v1/pods".
func (g GVR) String() string {
	if g.Group == "" {
		return g.Version + "/" + g.Resource
	}
	return g.Group + "/" + g.Version + "/" + g.Resource
}

// Well-known core GVRs.
var (
	GVRPods                  = GVR{Group: "", Version: "v1", Resource: "pods"}
	GVRContainers            = GVR{Group: "_k1s", Version: "v1", Resource: "containers"}
	GVRDeployments           = GVR{Group: "apps", Version: "v1", Resource: "deployments"}
	GVRReplicaSets           = GVR{Group: "apps", Version: "v1", Resource: "replicasets"}
	GVRStatefulSets          = GVR{Group: "apps", Version: "v1", Resource: "statefulsets"}
	GVRDaemonSets            = GVR{Group: "apps", Version: "v1", Resource: "daemonsets"}
	GVRServices              = GVR{Group: "", Version: "v1", Resource: "services"}
	GVREndpoints             = GVR{Group: "", Version: "v1", Resource: "endpoints"}
	GVRIngresses             = GVR{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}
	GVRConfigMaps            = GVR{Group: "", Version: "v1", Resource: "configmaps"}
	GVRSecrets               = GVR{Group: "", Version: "v1", Resource: "secrets"}
	GVRNodes                 = GVR{Group: "", Version: "v1", Resource: "nodes"}
	GVRNamespaces            = GVR{Group: "", Version: "v1", Resource: "namespaces"}
	GVREvents                = GVR{Group: "", Version: "v1", Resource: "events"}
	GVRJobs                  = GVR{Group: "batch", Version: "v1", Resource: "jobs"}
	GVRCronJobs              = GVR{Group: "batch", Version: "v1", Resource: "cronjobs"}
	GVRPersistentVolumes     = GVR{Group: "", Version: "v1", Resource: "persistentvolumes"}
	GVRPersistentVolumeClaim = GVR{Group: "", Version: "v1", Resource: "persistentvolumeclaims"}
	GVRServiceAccounts       = GVR{Group: "", Version: "v1", Resource: "serviceaccounts"}
	GVRHPAs                  = GVR{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}
	GVRCRDs                  = GVR{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
	GVRRoles                 = GVR{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "roles"}
	GVRClusterRoles          = GVR{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterroles"}
	GVRRoleBindings          = GVR{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings"}
	GVRClusterRoleBindings   = GVR{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterrolebindings"}
	GVRNetworkPolicies       = GVR{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies"}
	GVRContexts              = GVR{Group: "_k1s", Version: "v1", Resource: "contexts"}
	GVRPortForwards          = GVR{Group: "_k1s", Version: "v1", Resource: "portforwards"}
	GVRHelmReleases          = GVR{Group: "_k1s", Version: "v1", Resource: "helm"}
)

// StatusLevel classifies semantic health of a Kubernetes object for styling.
type StatusLevel int

const (
	StatusUnknown StatusLevel = iota
	StatusOK
	StatusPending
	StatusWarning
	StatusError
	StatusCompleted
	StatusTerminating
)

// ResourceMeta describes a discoverable Kubernetes resource (built-in or CRD).
type ResourceMeta struct {
	GVR        GVR
	Kind       string
	Singular   string
	ShortNames []string
	Namespaced bool
	Verbs      []string
	Category   string
}

// ColumnDef describes one column in a resource table.
type ColumnDef struct {
	Name       string
	MinWidth   int
	MaxWidth   int
	RightAlign bool
	Priority   int // 1 = always visible, 2 = medium terminals, 3 = wide terminals
	WideOnly   bool
	SortKey    string
	IsStatus   bool
}

// Row represents a single rendered row in a resource table.
type Row struct {
	UID         string
	Name        string
	Namespace   string
	Kind        string
	GVR         GVR
	Cells       []string
	Status      StatusLevel
	StatusText  string
	Age         time.Duration
	SortValues  map[string]any
	Labels      map[string]string
	Annotations map[string]string
	OwnerRef    string
	NodeName    string
	Extra       map[string]any
}

// TableData is a complete snapshot of a resource list view.
type TableData struct {
	GVR       GVR
	Title     string
	Namespace string
	Columns   []ColumnDef
	Rows      []Row
	UpdatedAt time.Time
}

// ListOptions controls how resources are fetched and filtered.
type ListOptions struct {
	Namespace     string // "" or "all" means all namespaces
	LabelSelector string
	FieldSelector string
	OwnerUID      string
	OwnerName     string
	OwnerKind     string
	NodeName      string
	PodName       string // Used when listing containers of a pod
	Wide          bool
}

// ClusterInfo holds top-bar metadata and cluster resource pressure.
type ClusterInfo struct {
	Context     string
	Cluster     string
	User        string
	K8sVersion  string
	CPUPercent  float64 // -1 if unavailable
	MEMPercent  float64 // -1 if unavailable
	CPUUsage    string
	MEMUsage    string
	NodesReady  int
	NodesTotal  int
	PodsRunning int
	PodsPending int
	PodsFailed  int
	PodsTotal   int
	ReadOnly    bool
	Connected   bool
	IsDemo      bool
	Error       string
}

// ContextInfo represents a kubeconfig context.
type ContextInfo struct {
	Name      string
	Cluster   string
	User      string
	Namespace string
	Current   bool
}

// KV is an ordered key-value pair for inspection views.
type KV struct {
	Key   string
	Value string
}

// ConditionInfo describes a Kubernetes object condition.
type ConditionInfo struct {
	Type    string
	Status  string
	Reason  string
	Message string
	Age     string
}

// PortInfo describes a container or service port.
type PortInfo struct {
	Name          string
	ContainerName string
	Protocol      string
	Port          int32
	TargetPort    string
}

// ContainerInfo describes a container inside a Pod.
type ContainerInfo struct {
	Name        string
	Image       string
	Init        bool
	Ready       bool
	State       string
	Reason      string
	StatusLevel StatusLevel
	Restarts    int32
	CPU         string
	MEM         string
	Ports       []PortInfo
}

// EventInfo describes a Kubernetes Event.
type EventInfo struct {
	Type      string // Normal | Warning
	Reason    string
	Message   string
	Object    string
	Namespace string
	Count     int32
	Age       string
	LastSeen  time.Time
}

// ResourceSummary powers the Inspector Drawer's Summary tab.
type ResourceSummary struct {
	Name         string
	Namespace    string
	Kind         string
	GVR          GVR
	UID          string
	Age          string
	Status       string
	StatusLevel  StatusLevel
	StatusReason string
	Metadata     []KV
	Labels       map[string]string
	Annotations  map[string]string
	Conditions   []ConditionInfo
	Containers   []ContainerInfo
	Events       []EventInfo
	DecodedData  []KV // Populated for Secrets when decoded
}

// LogOptions configures streaming container logs.
type LogOptions struct {
	Namespace    string
	Pod          string
	Container    string // empty means all containers
	Follow       bool
	Previous     bool
	Timestamps   bool
	TailLines    int64
	SinceSeconds int64
}

// LogLine is a single line from a container log stream.
type LogLine struct {
	Timestamp time.Time
	Container string
	Text      string
	IsError   bool
}

// DeleteOptions specifies how a resource should be deleted.
type DeleteOptions struct {
	Force       bool
	GracePeriod *int64
	Cascade     bool
}

// PortForwardSpec requests a new port-forward session.
type PortForwardSpec struct {
	Namespace    string
	ResourceKind string // Pod or Service
	ResourceName string
	Container    string
	Address      string
	LocalPort    int
	RemotePort   int
}

// PortForwardSession tracks a live port-forward tunnel.
type PortForwardSession struct {
	ID           string
	Namespace    string
	ResourceKind string
	ResourceName string
	Container    string
	Address      string
	LocalPort    int
	RemotePort   int
	StartedAt    time.Time
	Status       string
	Error        string
	stopCh       chan struct{}
}

// Stop closes the underlying port-forward channel if open.
func (s *PortForwardSession) Stop() {
	if s.stopCh != nil {
		select {
		case <-s.stopCh:
		default:
			close(s.stopCh)
		}
	}
}

// SetStopChannel assigns the internal stop channel.
func (s *PortForwardSession) SetStopChannel(ch chan struct{}) {
	s.stopCh = ch
}

// XRayNode is one node in the XRay dependency tree.
type XRayNode struct {
	ID          string
	Kind        string
	GVR         GVR
	Name        string
	Namespace   string
	Status      string
	StatusLevel StatusLevel
	Info        string
	Children    []*XRayNode
}

// WorkloadHealth summarizes health of one resource type for the Pulse dashboard.
type WorkloadHealth struct {
	Name    string
	GVR     GVR
	Healthy int
	Warning int
	Failed  int
	Total   int
}

// ResourceUsageItem tracks top CPU/MEM consumers for the Pulse dashboard.
type ResourceUsageItem struct {
	Name      string
	Namespace string
	Kind      string
	Value     string
	Percent   float64
}

// PulseSnapshot aggregates cluster-wide telemetry for :pulse.
type PulseSnapshot struct {
	Cluster        ClusterInfo
	Workloads      []WorkloadHealth
	RecentWarnings []EventInfo
	TopCPU         []ResourceUsageItem
	TopMEM         []ResourceUsageItem
	UpdatedAt      time.Time
}

// HelmRelease represents a Helm v3 release stored in cluster Secrets.
type HelmRelease struct {
	Name         string
	Namespace    string
	Revision     int
	Status       string
	Chart        string
	AppVersion   string
	Updated      time.Time
	ValuesYAML   string
	ManifestYAML string
}

// WatchEvent signals that resources in the watched GVR changed.
type WatchEvent struct {
	GVR       GVR
	Namespace string
	Err       error
}

// Provider is the unified backend interface implemented by both the real
// client-go Kubernetes client and the built-in Demo/Mock cluster.
type Provider interface {
	// Metadata & cluster state
	ClusterInfo(ctx context.Context) (ClusterInfo, error)
	Contexts() ([]ContextInfo, error)
	SwitchContext(ctx context.Context, name string) error
	Namespaces(ctx context.Context) ([]string, error)
	Resources() []ResourceMeta
	ResolveResource(query string) (ResourceMeta, bool)
	IsReadOnly() bool
	IsDemo() bool

	// Listing & watching
	List(ctx context.Context, gvr GVR, opts ListOptions) (TableData, error)
	Watch(ctx context.Context, gvr GVR, namespace string) (<-chan WatchEvent, error)

	// Inspection
	Summary(ctx context.Context, gvr GVR, namespace, name string) (ResourceSummary, error)
	YAML(ctx context.Context, gvr GVR, namespace, name string, showManagedFields bool) (string, error)
	Describe(ctx context.Context, gvr GVR, namespace, name string) (string, error)
	DecodeSecret(ctx context.Context, namespace, name string) ([]KV, error)
	PodContainers(ctx context.Context, namespace, pod string) ([]ContainerInfo, error)
	ResourcePorts(ctx context.Context, gvr GVR, namespace, name string) ([]PortInfo, error)

	// Logs
	StreamLogs(ctx context.Context, opts LogOptions) (<-chan LogLine, error)

	// Mutations
	Delete(ctx context.Context, gvr GVR, namespace, name string, opts DeleteOptions) error
	Scale(ctx context.Context, gvr GVR, namespace, name string, replicas int32) error
	RolloutRestart(ctx context.Context, gvr GVR, namespace, name string) error
	TriggerCronJob(ctx context.Context, namespace, name string) (string, error)
	CordonNode(ctx context.Context, name string, cordon bool) error
	DrainNode(ctx context.Context, name string) (int, error)
	ApplyYAML(ctx context.Context, gvr GVR, namespace, name string, rawYAML string) error

	// Interactive terminal handoff (used with tea.ExecProcess)
	ShellCmd(namespace, pod, container string) (*exec.Cmd, error)
	AttachCmd(namespace, pod, container string) (*exec.Cmd, error)
	NodeShellCmd(nodeName string) (*exec.Cmd, error)

	// Port-Forwarding
	StartPortForward(ctx context.Context, spec PortForwardSpec) (*PortForwardSession, error)
	StopPortForward(id string) error
	PortForwards() []*PortForwardSession

	// Advanced views
	XRay(ctx context.Context, gvr GVR, namespace string) (*XRayNode, error)
	Pulse(ctx context.Context, namespace string) (PulseSnapshot, error)
	HelmReleases(ctx context.Context, namespace string) ([]HelmRelease, error)

	io.Closer
}
