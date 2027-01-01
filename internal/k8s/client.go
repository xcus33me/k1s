package k8s

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	metricsv "k8s.io/metrics/pkg/client/clientset/versioned"
)

// RealProvider implements Provider using k8s.io/client-go (Typed, Dynamic, Discovery, Metrics, SPDY PF).
type RealProvider struct {
	mu             sync.RWMutex
	kubeconfigPath string
	contextName    string
	readOnly       bool
	rawConfig      clientcmdapi.Config
	restConfig     *rest.Config
	cs             *kubernetes.Clientset
	dyn            dynamic.Interface
	mc             *metricsv.Clientset
	resources      []ResourceMeta
	pf             *pfManager
}

// NewRealProvider connects to the user's kubeconfig (or in-cluster config).
func NewRealProvider(kubeconfigPath, contextOverride string, readOnly bool) (*RealProvider, error) {
	p := &RealProvider{
		kubeconfigPath: kubeconfigPath,
		contextName:    contextOverride,
		readOnly:       readOnly,
		resources:      BuiltinResources(),
		pf:             newPFManager(),
	}
	if err := p.connect(contextOverride); err != nil {
		return nil, err
	}
	return p, nil
}

func (c *RealProvider) connect(contextOverride string) error {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if c.kubeconfigPath != "" {
		rules.ExplicitPath = c.kubeconfigPath
	}
	overrides := &clientcmd.ConfigOverrides{}
	if contextOverride != "" {
		overrides.CurrentContext = contextOverride
	}

	clientCfg := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)
	rawCfg, err := clientCfg.RawConfig()
	if err != nil {
		// Fall back to in-cluster config if running inside a Pod
		rc, inErr := rest.InClusterConfig()
		if inErr != nil {
			return fmt.Errorf("load kubeconfig: %w", err)
		}
		return c.initFromRestConfig(rc, clientcmdapi.Config{CurrentContext: "in-cluster"}, "in-cluster")
	}

	activeCtx := rawCfg.CurrentContext
	if contextOverride != "" {
		activeCtx = contextOverride
	}

	restCfg, err := clientCfg.ClientConfig()
	if err != nil {
		return fmt.Errorf("build rest config for context %q: %w", activeCtx, err)
	}
	return c.initFromRestConfig(restCfg, rawCfg, activeCtx)
}

func (c *RealProvider) initFromRestConfig(restCfg *rest.Config, rawCfg clientcmdapi.Config, activeCtx string) error {
	restCfg.QPS = 50
	restCfg.Burst = 100
	restCfg.Timeout = 12 * time.Second

	cs, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("kubernetes clientset: %w", err)
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return fmt.Errorf("dynamic client: %w", err)
	}
	mc, _ := metricsv.NewForConfig(restCfg)

	c.mu.Lock()
	c.rawConfig = rawCfg
	c.restConfig = restCfg
	c.cs = cs
	c.dyn = dyn
	c.mc = mc
	c.contextName = activeCtx
	c.mu.Unlock()

	// Discover cluster resources & CRDs in the background without blocking startup
	go c.discoverResources()
	return nil
}

func (c *RealProvider) discoverResources() {
	c.mu.RLock()
	cs := c.cs
	c.mu.RUnlock()
	if cs == nil {
		return
	}

	lists, err := cs.Discovery().ServerPreferredResources()
	if err != nil && len(lists) == 0 {
		return
	}

	builtins := BuiltinResources()
	seen := make(map[string]int, len(builtins))
	merged := make([]ResourceMeta, len(builtins))
	copy(merged, builtins)
	for i, b := range merged {
		seen[b.GVR.Resource] = i
	}

	for _, rl := range lists {
		gv, err := schema.ParseGroupVersion(rl.GroupVersion)
		if err != nil {
			continue
		}
		for _, r := range rl.APIResources {
			if strings.Contains(r.Name, "/") {
				continue // skip subresources
			}
			gvr := GVR{Group: gv.Group, Version: gv.Version, Resource: r.Name}
			if idx, ok := seen[r.Name]; ok {
				merged[idx].GVR = gvr
				merged[idx].Verbs = r.Verbs
				if len(r.ShortNames) > 0 {
					merged[idx].ShortNames = appendUnique(merged[idx].ShortNames, r.ShortNames...)
				}
				continue
			}
			cat := "Custom (CRD)"
			if gv.Group == "" || strings.HasSuffix(gv.Group, ".k8s.io") {
				cat = "Cluster"
			}
			merged = append(merged, ResourceMeta{
				GVR:        gvr,
				Kind:       r.Kind,
				Singular:   r.SingularName,
				ShortNames: r.ShortNames,
				Namespaced: r.Namespaced,
				Verbs:      r.Verbs,
				Category:   cat,
			})
			seen[r.Name] = len(merged) - 1
		}
	}

	c.mu.Lock()
	c.resources = merged
	c.mu.Unlock()
}

func appendUnique(dst []string, items ...string) []string {
	for _, it := range items {
		found := false
		for _, d := range dst {
			if d == it {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, it)
		}
	}
	return dst
}

func (c *RealProvider) ClusterInfo(ctx context.Context) (ClusterInfo, error) {
	c.mu.RLock()
	ctxName := c.contextName
	raw := c.rawConfig
	cs := c.cs
	mc := c.mc
	ro := c.readOnly
	c.mu.RUnlock()

	info := ClusterInfo{
		Context:    ctxName,
		CPUPercent: -1,
		MEMPercent: -1,
		ReadOnly:   ro,
	}
	if rc, ok := raw.Contexts[ctxName]; ok {
		info.Cluster = rc.Cluster
		info.User = rc.AuthInfo
	}

	ver, err := cs.Discovery().ServerVersion()
	if err != nil {
		info.Connected = false
		info.Error = err.Error()
		return info, err
	}
	info.Connected = true
	info.K8sVersion = ver.GitVersion

	// Nodes capacity & readiness
	nodes, err := cs.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err == nil {
		info.NodesTotal = len(nodes.Items)
		var capCPU, capMEM int64
		for _, n := range nodes.Items {
			capCPU += n.Status.Allocatable.Cpu().MilliValue()
			capMEM += n.Status.Allocatable.Memory().Value()
			for _, cond := range n.Status.Conditions {
				if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
					info.NodesReady++
				}
			}
		}
		if mc != nil && capCPU > 0 && capMEM > 0 {
			if nmList, err := mc.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{}); err == nil {
				var useCPU, useMEM int64
				for _, m := range nmList.Items {
					useCPU += m.Usage.Cpu().MilliValue()
					useMEM += m.Usage.Memory().Value()
				}
				info.CPUPercent = float64(useCPU) / float64(capCPU) * 100
				info.MEMPercent = float64(useMEM) / float64(capMEM) * 100
				info.CPUUsage = fmt.Sprintf("%.1f / %.0f cores", float64(useCPU)/1000.0, float64(capCPU)/1000.0)
				info.MEMUsage = fmt.Sprintf("%s / %s", FormatBytes(useMEM), FormatBytes(capMEM))
			}
		}
	}

	// Pod status breakdown
	if pods, err := cs.CoreV1().Pods("").List(ctx, metav1.ListOptions{}); err == nil {
		info.PodsTotal = len(pods.Items)
		for _, pod := range pods.Items {
			_, _, _, _, lvl := podStatusSummary(&pod)
			switch lvl {
			case StatusOK:
				info.PodsRunning++
			case StatusPending:
				info.PodsPending++
			case StatusError:
				info.PodsFailed++
			}
		}
	}
	return info, nil
}

func (c *RealProvider) Contexts() ([]ContextInfo, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]ContextInfo, 0, len(c.rawConfig.Contexts))
	for name, rc := range c.rawConfig.Contexts {
		ns := rc.Namespace
		if ns == "" {
			ns = "default"
		}
		out = append(out, ContextInfo{
			Name:      name,
			Cluster:   rc.Cluster,
			User:      rc.AuthInfo,
			Namespace: ns,
			Current:   name == c.contextName,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (c *RealProvider) SwitchContext(_ context.Context, name string) error {
	c.pf.closeAll()
	return c.connect(name)
}

func (c *RealProvider) Namespaces(ctx context.Context) ([]string, error) {
	list, err := c.cs.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list.Items))
	for _, n := range list.Items {
		out = append(out, n.Name)
	}
	sort.Strings(out)
	return out, nil
}

func (c *RealProvider) Resources() []ResourceMeta {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]ResourceMeta(nil), c.resources...)
}

func (c *RealProvider) ResolveResource(query string) (ResourceMeta, bool) {
	return ResolveFromList(c.Resources(), query)
}

func (c *RealProvider) IsReadOnly() bool { return c.readOnly }
func (c *RealProvider) IsDemo() bool     { return false }

// Watch streams debounced change notifications (80ms coalescing) so fast cluster churn never lags the UI.
func (c *RealProvider) Watch(ctx context.Context, gvr GVR, namespace string) (<-chan WatchEvent, error) {
	if gvr.Group == "_k1s" {
		return nil, nil
	}
	meta, _ := c.ResolveResource(gvr.Resource)
	sgvr := toSchemaGVR(gvr)

	var ri dynamic.ResourceInterface
	if meta.Namespaced && namespace != "" && namespace != "all" {
		ri = c.dyn.Resource(sgvr).Namespace(namespace)
	} else {
		ri = c.dyn.Resource(sgvr)
	}

	w, err := ri.Watch(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	out := make(chan WatchEvent, 8)
	go func() {
		defer close(out)
		defer w.Stop()

		var timer *time.Timer
		var timerCh <-chan time.Time
		pending := false

		for {
			select {
			case <-ctx.Done():
				if timer != nil {
					timer.Stop()
				}
				return
			case _, ok := <-w.ResultChan():
				if !ok {
					return
				}
				if !pending {
					pending = true
					timer = time.NewTimer(80 * time.Millisecond)
					timerCh = timer.C
				}
			case <-timerCh:
				pending = false
				timerCh = nil
				select {
				case out <- WatchEvent{GVR: gvr, Namespace: namespace}:
				default:
				}
			}
		}
	}()
	return out, nil
}

func (c *RealProvider) Summary(ctx context.Context, gvr GVR, namespace, name string) (ResourceSummary, error) {
	if gvr == GVRPods {
		pod, err := c.cs.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return ResourceSummary{}, err
		}
		ready, total, restarts, st, lvl := podStatusSummary(pod)
		ctrs, _ := c.PodContainers(ctx, namespace, name)
		evs := c.eventsForObject(ctx, namespace, "Pod", name)
		conds := make([]ConditionInfo, 0, len(pod.Status.Conditions))
		for _, cond := range pod.Status.Conditions {
			conds = append(conds, ConditionInfo{
				Type: string(cond.Type), Status: string(cond.Status), Reason: cond.Reason, Message: cond.Message,
			})
		}
		owner := "<none>"
		if len(pod.OwnerReferences) > 0 {
			owner = pod.OwnerReferences[0].Kind + "/" + pod.OwnerReferences[0].Name
		}
		return ResourceSummary{
			Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", GVR: gvr, UID: string(pod.UID),
			Age: FormatAge(time.Since(pod.CreationTimestamp.Time)), Status: st, StatusLevel: lvl,
			Metadata: []KV{
				{Key: "Node", Value: fmt.Sprintf("%s (%s)", pod.Spec.NodeName, pod.Status.PodIP)},
				{Key: "Owner", Value: owner},
				{Key: "Ready", Value: fmt.Sprintf("%d/%d (restarts: %d)", ready, total, restarts)},
				{Key: "SA", Value: pod.Spec.ServiceAccountName},
			},
			Labels:     pod.Labels,
			Conditions: conds,
			Containers: ctrs,
			Events:     evs,
		}, nil
	}

	u, err := c.getUnstructured(ctx, gvr, namespace, name)
	if err != nil {
		return ResourceSummary{}, err
	}
	st := extractUnstructuredStatus(u)
	evs := c.eventsForObject(ctx, namespace, u.GetKind(), name)
	return ResourceSummary{
		Name: u.GetName(), Namespace: u.GetNamespace(), Kind: u.GetKind(), GVR: gvr, UID: string(u.GetUID()),
		Age: FormatAge(time.Since(u.GetCreationTimestamp().Time)), Status: st, StatusLevel: ClassifyStatus(st),
		Metadata: []KV{
			{Key: "API", Value: u.GetAPIVersion()},
			{Key: "Resource", Value: gvr.String()},
		},
		Labels:      u.GetLabels(),
		Annotations: u.GetAnnotations(),
		Events:      evs,
	}, nil
}

func (c *RealProvider) eventsForObject(ctx context.Context, namespace, kind, name string) []EventInfo {
	fs := fmt.Sprintf("involvedObject.name=%s", name)
	if kind != "" {
		fs += fmt.Sprintf(",involvedObject.kind=%s", kind)
	}
	list, err := c.cs.CoreV1().Events(nsArg(namespace)).List(ctx, metav1.ListOptions{FieldSelector: fs})
	if err != nil {
		return nil
	}
	out := make([]EventInfo, 0, len(list.Items))
	for _, ev := range list.Items {
		ts := ev.LastTimestamp.Time
		if ts.IsZero() {
			ts = ev.CreationTimestamp.Time
		}
		out = append(out, EventInfo{
			Type: ev.Type, Reason: ev.Reason, Message: ev.Message,
			Object: ev.InvolvedObject.Kind + "/" + ev.InvolvedObject.Name,
			Namespace: ev.Namespace, Count: ev.Count, Age: FormatAge(time.Since(ts)), LastSeen: ts,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

func (c *RealProvider) getUnstructured(ctx context.Context, gvr GVR, namespace, name string) (*unstructured.Unstructured, error) {
	meta, _ := c.ResolveResource(gvr.Resource)
	sgvr := toSchemaGVR(gvr)
	if meta.Namespaced && namespace != "" {
		return c.dyn.Resource(sgvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	}
	return c.dyn.Resource(sgvr).Get(ctx, name, metav1.GetOptions{})
}

func (c *RealProvider) YAML(ctx context.Context, gvr GVR, namespace, name string, showManagedFields bool) (string, error) {
	if gvr == GVRHelmReleases {
		rels, err := c.HelmReleases(ctx, namespace)
		if err != nil {
			return "", err
		}
		for _, r := range rels {
			if r.Name == name {
				return "# --- VALUES ---\n" + r.ValuesYAML + "\n# --- MANIFEST ---\n" + r.ManifestYAML, nil
			}
		}
		return "", fmt.Errorf("helm release %s not found", name)
	}
	u, err := c.getUnstructured(ctx, gvr, namespace, name)
	if err != nil {
		return "", err
	}
	cp := u.DeepCopy()
	if !showManagedFields {
		cp.SetManagedFields(nil)
	}
	out, err := yaml.Marshal(cp.Object)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (c *RealProvider) Describe(ctx context.Context, gvr GVR, namespace, name string) (string, error) {
	sum, err := c.Summary(ctx, gvr, namespace, name)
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
		for _, ctr := range sum.Containers {
			fmt.Fprintf(&sb, "  %s:\n    Image:     %s\n    State:     %s (%s)\n    Ready:     %v\n    Restarts:  %d\n    CPU/MEM:   %s / %s\n",
				ctr.Name, ctr.Image, ctr.State, ctr.Reason, ctr.Ready, ctr.Restarts, ctr.CPU, ctr.MEM)
		}
	}
	if len(sum.Conditions) > 0 {
		sb.WriteString("\nConditions:\n")
		for _, cond := range sum.Conditions {
			fmt.Fprintf(&sb, "  %-18s %-6s %s %s\n", cond.Type, cond.Status, cond.Reason, cond.Message)
		}
	}
	if len(sum.Events) > 0 {
		sb.WriteString("\nEvents:\n")
		for _, ev := range sum.Events {
			fmt.Fprintf(&sb, "  %-8s %-18s %-5s (×%d) %s\n", ev.Type, ev.Reason, ev.Age, ev.Count, ev.Message)
		}
	}
	return sb.String(), nil
}

func (c *RealProvider) DecodeSecret(ctx context.Context, namespace, name string) ([]KV, error) {
	sec, err := c.cs.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	out := make([]KV, 0, len(sec.Data))
	for k, v := range sec.Data {
		out = append(out, KV{Key: k, Value: string(v)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (c *RealProvider) PodContainers(ctx context.Context, namespace, podName string) ([]ContainerInfo, error) {
	pod, err := c.cs.CoreV1().Pods(namespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	mMap := map[string][2]string{}
	if c.mc != nil {
		if pm, err := c.mc.MetricsV1beta1().PodMetricses(namespace).Get(ctx, podName, metav1.GetOptions{}); err == nil {
			for _, cm := range pm.Containers {
				mMap[cm.Name] = [2]string{FormatMillicores(cm.Usage.Cpu().MilliValue()), FormatBytes(cm.Usage.Memory().Value())}
			}
		}
	}
	stMap := map[string]corev1.ContainerStatus{}
	for _, cs := range pod.Status.ContainerStatuses {
		stMap[cs.Name] = cs
	}
	for _, cs := range pod.Status.InitContainerStatuses {
		stMap[cs.Name] = cs
	}

	var out []ContainerInfo
	add := func(spec corev1.Container, isInit bool) {
		cs := stMap[spec.Name]
		state, reason := "Unknown", ""
		lvl := StatusUnknown
		switch {
		case cs.State.Running != nil:
			state, lvl = "Running", StatusOK
		case cs.State.Waiting != nil:
			state, reason = "Waiting", cs.State.Waiting.Reason
			lvl = ClassifyStatus(reason)
		case cs.State.Terminated != nil:
			state, reason = "Terminated", cs.State.Terminated.Reason
			lvl = ClassifyStatus(reason)
		}
		var ports []PortInfo
		for _, pt := range spec.Ports {
			ports = append(ports, PortInfo{Name: pt.Name, ContainerName: spec.Name, Protocol: string(pt.Protocol), Port: pt.ContainerPort})
		}
		cpu, mem := "n/a", "n/a"
		if mv, ok := mMap[spec.Name]; ok {
			cpu, mem = mv[0], mv[1]
		}
		out = append(out, ContainerInfo{
			Name: spec.Name, Image: spec.Image, Init: isInit, Ready: cs.Ready,
			State: state, Reason: reason, StatusLevel: lvl, Restarts: cs.RestartCount,
			CPU: cpu, MEM: mem, Ports: ports,
		})
	}
	for _, ic := range pod.Spec.InitContainers {
		add(ic, true)
	}
	for _, ctr := range pod.Spec.Containers {
		add(ctr, false)
	}
	return out, nil
}

func (c *RealProvider) ResourcePorts(ctx context.Context, gvr GVR, namespace, name string) ([]PortInfo, error) {
	if gvr == GVRPods {
		ctrs, err := c.PodContainers(ctx, namespace, name)
		if err != nil {
			return nil, err
		}
		var out []PortInfo
		for _, ctr := range ctrs {
			out = append(out, ctr.Ports...)
		}
		return out, nil
	}
	if gvr == GVRServices {
		svc, err := c.cs.CoreV1().Services(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		var out []PortInfo
		for _, pt := range svc.Spec.Ports {
			out = append(out, PortInfo{Name: pt.Name, Protocol: string(pt.Protocol), Port: pt.Port, TargetPort: pt.TargetPort.String()})
		}
		return out, nil
	}
	return nil, nil
}

func (c *RealProvider) StreamLogs(ctx context.Context, opts LogOptions) (<-chan LogLine, error) {
	containers := []string{opts.Container}
	if opts.Container == "" {
		ctrs, err := c.PodContainers(ctx, opts.Namespace, opts.Pod)
		if err == nil && len(ctrs) > 0 {
			containers = nil
			for _, ctr := range ctrs {
				if !ctr.Init {
					containers = append(containers, ctr.Name)
				}
			}
		}
	}

	out := make(chan LogLine, 256)
	var wg sync.WaitGroup
	for _, ctrName := range containers {
		wg.Add(1)
		go func(cn string) {
			defer wg.Done()
			podOpts := &corev1.PodLogOptions{
				Container:  cn,
				Follow:     opts.Follow,
				Previous:   opts.Previous,
				Timestamps: true,
			}
			if opts.TailLines > 0 {
				t := opts.TailLines
				podOpts.TailLines = &t
			}
			if opts.SinceSeconds > 0 {
				s := opts.SinceSeconds
				podOpts.SinceSeconds = &s
			}
			stream, err := c.cs.CoreV1().Pods(opts.Namespace).GetLogs(opts.Pod, podOpts).Stream(ctx)
			if err != nil {
				select {
				case out <- LogLine{Timestamp: time.Now(), Container: cn, Text: "error opening log stream: " + err.Error(), IsError: true}:
				case <-ctx.Done():
				}
				return
			}
			defer stream.Close()

			scanner := bufio.NewScanner(stream)
			scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for scanner.Scan() {
				raw := scanner.Text()
				ts := time.Now()
				txt := raw
				if sp := strings.IndexByte(raw, ' '); sp > 0 {
					if parsed, err := time.Parse(time.RFC3339Nano, raw[:sp]); err == nil {
						ts = parsed
						txt = raw[sp+1:]
					}
				}
				select {
				case out <- LogLine{Timestamp: ts, Container: cn, Text: txt}:
				case <-ctx.Done():
					return
				}
			}
		}(ctrName)
	}

	go func() {
		wg.Wait()
		close(out)
	}()
	return out, nil
}

func (c *RealProvider) Delete(ctx context.Context, gvr GVR, namespace, name string, opts DeleteOptions) error {
	if c.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	if gvr == GVRPortForwards {
		return c.pf.stop(name)
	}
	delOpts := metav1.DeleteOptions{}
	if opts.Force {
		var zero int64
		delOpts.GracePeriodSeconds = &zero
	} else if opts.GracePeriod != nil {
		delOpts.GracePeriodSeconds = opts.GracePeriod
	}
	if opts.Cascade {
		bg := metav1.DeletePropagationBackground
		delOpts.PropagationPolicy = &bg
	} else {
		orphan := metav1.DeletePropagationOrphan
		delOpts.PropagationPolicy = &orphan
	}

	meta, _ := c.ResolveResource(gvr.Resource)
	sgvr := toSchemaGVR(gvr)
	if meta.Namespaced && namespace != "" {
		return c.dyn.Resource(sgvr).Namespace(namespace).Delete(ctx, name, delOpts)
	}
	return c.dyn.Resource(sgvr).Delete(ctx, name, delOpts)
}

func (c *RealProvider) Scale(ctx context.Context, gvr GVR, namespace, name string, replicas int32) error {
	if c.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	patch := []byte(fmt.Sprintf(`{"spec":{"replicas":%d}}`, replicas))
	sgvr := toSchemaGVR(gvr)
	_, err := c.dyn.Resource(sgvr).Namespace(namespace).Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{})
	return err
}

func (c *RealProvider) RolloutRestart(ctx context.Context, gvr GVR, namespace, name string) error {
	if c.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	payload := map[string]any{
		"spec": map[string]any{
			"template": map[string]any{
				"metadata": map[string]any{
					"annotations": map[string]string{
						"kubectl.kubernetes.io/restartedAt": time.Now().Format(time.RFC3339),
					},
				},
			},
		},
	}
	b, _ := json.Marshal(payload)
	_, err := c.dyn.Resource(toSchemaGVR(gvr)).Namespace(namespace).Patch(ctx, name, types.MergePatchType, b, metav1.PatchOptions{})
	return err
}

func (c *RealProvider) TriggerCronJob(ctx context.Context, namespace, name string) (string, error) {
	if c.readOnly {
		return "", fmt.Errorf("read-only mode enabled")
	}
	cj, err := c.cs.BatchV1().CronJobs(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: name + "-manual-",
			Namespace:    namespace,
			Annotations:  map[string]string{"cronjob.kubernetes.io/instantiate": "manual"},
		},
		Spec: cj.Spec.JobTemplate.Spec,
	}
	created, err := c.cs.BatchV1().Jobs(namespace).Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		return "", err
	}
	return created.Name, nil
}

func (c *RealProvider) CordonNode(ctx context.Context, name string, cordon bool) error {
	if c.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	patch := []byte(fmt.Sprintf(`{"spec":{"unschedulable":%v}}`, cordon))
	_, err := c.cs.CoreV1().Nodes().Patch(ctx, name, types.MergePatchType, patch, metav1.PatchOptions{})
	return err
}

func (c *RealProvider) DrainNode(ctx context.Context, name string) (int, error) {
	if c.readOnly {
		return 0, fmt.Errorf("read-only mode enabled")
	}
	if err := c.CordonNode(ctx, name, true); err != nil {
		return 0, err
	}
	pods, err := c.cs.CoreV1().Pods("").List(ctx, metav1.ListOptions{FieldSelector: "spec.nodeName=" + name})
	if err != nil {
		return 0, err
	}
	evicted := 0
	for _, pod := range pods.Items {
		isDS := false
		for _, ref := range pod.OwnerReferences {
			if ref.Kind == "DaemonSet" {
				isDS = true
			}
		}
		if isDS || pod.Namespace == "kube-system" {
			continue
		}
		err := c.cs.PolicyV1().Evictions(pod.Namespace).Evict(ctx, &policyv1.Eviction{
			ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace},
		})
		if err == nil {
			evicted++
		}
	}
	return evicted, nil
}

func (c *RealProvider) ApplyYAML(ctx context.Context, gvr GVR, namespace, name, rawYAML string) error {
	if c.readOnly {
		return fmt.Errorf("read-only mode enabled")
	}
	var obj map[string]any
	if err := yaml.Unmarshal([]byte(rawYAML), &obj); err != nil {
		return fmt.Errorf("parse YAML: %w", err)
	}
	u := &unstructured.Unstructured{Object: obj}
	meta, _ := c.ResolveResource(gvr.Resource)
	sgvr := toSchemaGVR(gvr)
	if meta.Namespaced && namespace != "" {
		_, err := c.dyn.Resource(sgvr).Namespace(namespace).Update(ctx, u, metav1.UpdateOptions{})
		return err
	}
	_, err := c.dyn.Resource(sgvr).Update(ctx, u, metav1.UpdateOptions{})
	return err
}

func (c *RealProvider) kubectlBaseArgs() []string {
	var args []string
	if c.kubeconfigPath != "" {
		args = append(args, "--kubeconfig", c.kubeconfigPath)
	}
	if c.contextName != "" && c.contextName != "in-cluster" {
		args = append(args, "--context", c.contextName)
	}
	return args
}

func (c *RealProvider) ShellCmd(namespace, pod, container string) (*exec.Cmd, error) {
	args := append(c.kubectlBaseArgs(), "exec", "-it", "-n", namespace, pod)
	if container != "" {
		args = append(args, "-c", container)
	}
	args = append(args, "--", "sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh")
	return exec.Command("kubectl", args...), nil
}

func (c *RealProvider) AttachCmd(namespace, pod, container string) (*exec.Cmd, error) {
	args := append(c.kubectlBaseArgs(), "attach", "-it", "-n", namespace, pod)
	if container != "" {
		args = append(args, "-c", container)
	}
	return exec.Command("kubectl", args...), nil
}

func (c *RealProvider) NodeShellCmd(nodeName string) (*exec.Cmd, error) {
	args := append(c.kubectlBaseArgs(), "debug", "node/"+nodeName, "-it", "--image=busybox")
	return exec.Command("kubectl", args...), nil
}

func (c *RealProvider) StartPortForward(ctx context.Context, spec PortForwardSpec) (*PortForwardSession, error) {
	c.mu.RLock()
	cfg, cs := c.restConfig, c.cs
	c.mu.RUnlock()
	return c.pf.start(ctx, cfg, cs, spec)
}

func (c *RealProvider) StopPortForward(id string) error {
	return c.pf.stop(id)
}

func (c *RealProvider) PortForwards() []*PortForwardSession {
	return c.pf.list()
}

func (c *RealProvider) XRay(ctx context.Context, _ GVR, namespace string) (*XRayNode, error) {
	ns := nsArg(namespace)
	nsLabel := namespace
	if nsLabel == "" || nsLabel == "all" {
		nsLabel = "all namespaces"
	}
	root := &XRayNode{
		ID: "root", Kind: "Cluster", Name: fmt.Sprintf("%s (%s)", c.contextName, nsLabel),
		Status: "Live", StatusLevel: StatusOK,
	}

	deps, err := c.cs.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return root, err
	}
	pods, _ := c.cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})

	for _, d := range deps.Items {
		var desired int32 = 1
		if d.Spec.Replicas != nil {
			desired = *d.Spec.Replicas
		}
		lvl := StatusOK
		if d.Status.ReadyReplicas < desired {
			lvl = StatusWarning
		}
		dNode := &XRayNode{
			ID: string(d.UID), Kind: "Deployment", GVR: GVRDeployments,
			Name: d.Name, Namespace: d.Namespace,
			Status: fmt.Sprintf("%d/%d ready", d.Status.ReadyReplicas, desired), StatusLevel: lvl,
		}
		if pods != nil {
			for _, pod := range pods.Items {
				if pod.Namespace == d.Namespace && podBelongsToOwner(pod, d.Name) {
					_, _, _, st, pLvl := podStatusSummary(&pod)
					pNode := &XRayNode{
						ID: string(pod.UID), Kind: "Pod", GVR: GVRPods,
						Name: pod.Name, Namespace: pod.Namespace,
						Status: st, StatusLevel: pLvl, Info: "node:" + pod.Spec.NodeName,
					}
					for _, ctr := range pod.Spec.Containers {
						pNode.Children = append(pNode.Children, &XRayNode{
							ID: string(pod.UID) + "/" + ctr.Name, Kind: "Container", GVR: GVRContainers,
							Name: ctr.Name, Namespace: pod.Namespace, Status: "Container", StatusLevel: pLvl, Info: ctr.Image,
						})
					}
					dNode.Children = append(dNode.Children, pNode)
				}
			}
		}
		root.Children = append(root.Children, dNode)
	}
	return root, nil
}

func (c *RealProvider) Pulse(ctx context.Context, namespace string) (PulseSnapshot, error) {
	info, _ := c.ClusterInfo(ctx)
	ns := nsArg(namespace)

	snap := PulseSnapshot{Cluster: info, UpdatedAt: time.Now()}
	if pods, err := c.cs.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err == nil {
		var okC, warnC, errC int
		for _, p := range pods.Items {
			_, _, _, _, lvl := podStatusSummary(&p)
			switch lvl {
			case StatusOK, StatusCompleted:
				okC++
			case StatusPending, StatusWarning, StatusTerminating:
				warnC++
			default:
				errC++
			}
		}
		snap.Workloads = append(snap.Workloads, WorkloadHealth{Name: "Pods", GVR: GVRPods, Healthy: okC, Warning: warnC, Failed: errC, Total: len(pods.Items)})
	}
	if deps, err := c.cs.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{}); err == nil {
		var okC, warnC int
		for _, d := range deps.Items {
			var desired int32 = 1
			if d.Spec.Replicas != nil {
				desired = *d.Spec.Replicas
			}
			if d.Status.ReadyReplicas >= desired {
				okC++
			} else {
				warnC++
			}
		}
		snap.Workloads = append(snap.Workloads, WorkloadHealth{Name: "Deployments", GVR: GVRDeployments, Healthy: okC, Warning: warnC, Total: len(deps.Items)})
	}
	snap.Workloads = append(snap.Workloads, WorkloadHealth{Name: "Nodes", GVR: GVRNodes, Healthy: info.NodesReady, Warning: info.NodesTotal - info.NodesReady, Total: info.NodesTotal})
	if svcs, err := c.cs.CoreV1().Services(ns).List(ctx, metav1.ListOptions{}); err == nil {
		snap.Workloads = append(snap.Workloads, WorkloadHealth{Name: "Services", GVR: GVRServices, Healthy: len(svcs.Items), Total: len(svcs.Items)})
	}

	if evs, err := c.cs.CoreV1().Events(ns).List(ctx, metav1.ListOptions{FieldSelector: "type=Warning"}); err == nil {
		for _, e := range evs.Items {
			ts := e.LastTimestamp.Time
			if ts.IsZero() {
				ts = e.CreationTimestamp.Time
			}
			snap.RecentWarnings = append(snap.RecentWarnings, EventInfo{
				Type: e.Type, Reason: e.Reason, Message: e.Message,
				Object: e.InvolvedObject.Kind + "/" + e.InvolvedObject.Name,
				Namespace: e.Namespace, Count: e.Count, Age: FormatAge(time.Since(ts)), LastSeen: ts,
			})
		}
		sort.Slice(snap.RecentWarnings, func(i, j int) bool { return snap.RecentWarnings[i].LastSeen.After(snap.RecentWarnings[j].LastSeen) })
		if len(snap.RecentWarnings) > 8 {
			snap.RecentWarnings = snap.RecentWarnings[:8]
		}
	}

	if c.mc != nil {
		if mList, err := c.mc.MetricsV1beta1().PodMetricses(ns).List(ctx, metav1.ListOptions{}); err == nil {
			type entry struct {
				name, ns string
				cpuM     int64
				memB     int64
			}
			var items []entry
			var maxCPU, maxMEM int64 = 1, 1
			for _, m := range mList.Items {
				var cpuM, memB int64
				for _, ctr := range m.Containers {
					cpuM += ctr.Usage.Cpu().MilliValue()
					memB += ctr.Usage.Memory().Value()
				}
				if cpuM > maxCPU {
					maxCPU = cpuM
				}
				if memB > maxMEM {
					maxMEM = memB
				}
				items = append(items, entry{m.Name, m.Namespace, cpuM, memB})
			}
			sort.Slice(items, func(i, j int) bool { return items[i].cpuM > items[j].cpuM })
			for i := 0; i < min(5, len(items)); i++ {
				snap.TopCPU = append(snap.TopCPU, ResourceUsageItem{
					Name: items[i].name, Namespace: items[i].ns, Kind: "Pod",
					Value: FormatMillicores(items[i].cpuM), Percent: float64(items[i].cpuM) / float64(maxCPU) * 100,
				})
			}
			sort.Slice(items, func(i, j int) bool { return items[i].memB > items[j].memB })
			for i := 0; i < min(5, len(items)); i++ {
				snap.TopMEM = append(snap.TopMEM, ResourceUsageItem{
					Name: items[i].name, Namespace: items[i].ns, Kind: "Pod",
					Value: FormatBytes(items[i].memB), Percent: float64(items[i].memB) / float64(maxMEM) * 100,
				})
			}
		}
	}
	return snap, nil
}

func (c *RealProvider) HelmReleases(ctx context.Context, namespace string) ([]HelmRelease, error) {
	return readHelmReleases(ctx, c.cs, namespace)
}

func (c *RealProvider) Close() error {
	c.pf.closeAll()
	return nil
}
