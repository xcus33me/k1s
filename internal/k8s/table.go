package k8s

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func toSchemaGVR(g GVR) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: g.Group, Version: g.Version, Resource: g.Resource}
}

func nsArg(ns string) string {
	if ns == "all" {
		return ""
	}
	return ns
}

func (c *RealProvider) List(ctx context.Context, gvr GVR, opts ListOptions) (TableData, error) {
	allNS := opts.Namespace == "" || opts.Namespace == "all"
	ns := nsArg(opts.Namespace)
	listOpts := metav1.ListOptions{
		LabelSelector: opts.LabelSelector,
		FieldSelector: opts.FieldSelector,
	}

	switch gvr {
	case GVRContexts:
		return c.listContextsTable()
	case GVRPortForwards:
		return c.listPortForwardsTable()
	case GVRHelmReleases:
		return c.listHelmTable(ctx, opts.Namespace, allNS)
	case GVRPods:
		return c.listPodsTable(ctx, ns, allNS, opts, listOpts)
	case GVRContainers:
		return c.listContainersTable(ctx, ns, opts.PodName)
	case GVRDeployments:
		return c.listDeploymentsTable(ctx, ns, allNS, listOpts)
	case GVRStatefulSets:
		return c.listStatefulSetsTable(ctx, ns, allNS, listOpts)
	case GVRDaemonSets:
		return c.listDaemonSetsTable(ctx, ns, allNS, listOpts)
	case GVRServices:
		return c.listServicesTable(ctx, ns, allNS, listOpts)
	case GVRNodes:
		return c.listNodesTable(ctx, listOpts)
	case GVRNamespaces:
		return c.listNamespacesTable(ctx, listOpts)
	case GVRSecrets:
		return c.listSecretsTable(ctx, ns, allNS, listOpts)
	case GVRConfigMaps:
		return c.listConfigMapsTable(ctx, ns, allNS, listOpts)
	case GVRCronJobs:
		return c.listCronJobsTable(ctx, ns, allNS, listOpts)
	case GVRJobs:
		return c.listJobsTable(ctx, ns, allNS, opts, listOpts)
	case GVREvents:
		return c.listEventsTable(ctx, ns, allNS, listOpts)
	default:
		return c.listDynamicTable(ctx, gvr, ns, allNS, listOpts)
	}
}

func (c *RealProvider) listContextsTable() (TableData, error) {
	ctxs, err := c.Contexts()
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{
		{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
		{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true},
		{Name: "CLUSTER", MinWidth: 24, Priority: 1},
		{Name: "USER", MinWidth: 18, Priority: 2},
		{Name: "NAMESPACE", MinWidth: 14, Priority: 2},
	}
	rows := make([]Row, 0, len(ctxs))
	for _, ci := range ctxs {
		st := "Available"
		lvl := StatusUnknown
		if ci.Current {
			st = "Active"
			lvl = StatusOK
		}
		rows = append(rows, Row{
			UID: "ctx-" + ci.Name, Name: ci.Name, Kind: "Context", GVR: GVRContexts,
			Cells: []string{ci.Name, st, ci.Cluster, ci.User, ci.Namespace},
			Status: lvl, StatusText: st,
			SortValues: map[string]any{"name": ci.Name},
		})
	}
	return TableData{GVR: GVRContexts, Title: "Contexts", Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listPortForwardsTable() (TableData, error) {
	pfs := c.pf.list()
	cols := []ColumnDef{
		{Name: "NAMESPACE", MinWidth: 12, Priority: 1},
		{Name: "RESOURCE", MinWidth: 28, Priority: 1, SortKey: "name"},
		{Name: "ADDRESS", MinWidth: 14, Priority: 2},
		{Name: "PORTS", MinWidth: 16, Priority: 1},
		{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true},
		{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
	}
	rows := make([]Row, 0, len(pfs))
	for _, pf := range pfs {
		age := time.Since(pf.StartedAt)
		lvl := StatusOK
		if pf.Status == "Error" {
			lvl = StatusError
		}
		rows = append(rows, Row{
			UID: pf.ID, Name: pf.ResourceKind + "/" + pf.ResourceName, Namespace: pf.Namespace, Kind: "PortForward", GVR: GVRPortForwards,
			Cells: []string{pf.Namespace, pf.ResourceKind + "/" + pf.ResourceName, pf.Address, fmt.Sprintf("%d → %d", pf.LocalPort, pf.RemotePort), pf.Status, FormatAge(age)},
			Status: lvl, StatusText: pf.Status, Age: age,
			SortValues: map[string]any{"name": pf.ResourceName, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRPortForwards, Title: "Port Forwards", Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listHelmTable(ctx context.Context, namespace string, allNS bool) (TableData, error) {
	rels, err := c.HelmReleases(ctx, namespace)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 14, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "REVISION", MinWidth: 8, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "CHART", MinWidth: 26, Priority: 1},
		ColumnDef{Name: "APP VERSION", MinWidth: 12, Priority: 2},
		ColumnDef{Name: "UPDATED", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(rels))
	for _, hr := range rels {
		age := time.Since(hr.Updated)
		cells := []string{}
		if allNS {
			cells = append(cells, hr.Namespace)
		}
		cells = append(cells, hr.Name, fmt.Sprintf("%d", hr.Revision), hr.Status, hr.Chart, hr.AppVersion, FormatAge(age))
		rows = append(rows, Row{
			UID: "helm-" + hr.Namespace + "-" + hr.Name, Name: hr.Name, Namespace: hr.Namespace, Kind: "HelmRelease", GVR: GVRHelmReleases,
			Cells: cells, Status: ClassifyStatus(hr.Status), StatusText: hr.Status, Age: age,
			SortValues: map[string]any{"namespace": hr.Namespace, "name": hr.Name, "status": hr.Status, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRHelmReleases, Title: "Helm Releases", Namespace: namespace, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listPodsTable(ctx context.Context, ns string, allNS bool, opts ListOptions, listOpts metav1.ListOptions) (TableData, error) {
	if opts.NodeName != "" {
		if listOpts.FieldSelector != "" {
			listOpts.FieldSelector += ","
		}
		listOpts.FieldSelector += "spec.nodeName=" + opts.NodeName
	}
	pods, err := c.cs.CoreV1().Pods(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}

	// Best-effort pod metrics
	type pm struct{ cpuM, memB int64 }
	metricsMap := make(map[string]pm)
	if c.mc != nil {
		if mList, err := c.mc.MetricsV1beta1().PodMetricses(ns).List(ctx, metav1.ListOptions{}); err == nil {
			for _, item := range mList.Items {
				var cpuM, memB int64
				for _, ctr := range item.Containers {
					cpuM += ctr.Usage.Cpu().MilliValue()
					memB += ctr.Usage.Memory().Value()
				}
				metricsMap[item.Namespace+"/"+item.Name] = pm{cpuM, memB}
			}
		}
	}

	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 26, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "READY", MinWidth: 6, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
		ColumnDef{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
		ColumnDef{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2, SortKey: "cpu"},
		ColumnDef{Name: "MEM", MinWidth: 8, RightAlign: true, Priority: 2, SortKey: "mem"},
		ColumnDef{Name: "IP", MinWidth: 13, Priority: 3, WideOnly: true},
		ColumnDef{Name: "NODE", MinWidth: 13, Priority: 3, SortKey: "node"},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)

	rows := make([]Row, 0, len(pods.Items))
	for _, pod := range pods.Items {
		if opts.OwnerName != "" && !podBelongsToOwner(pod, opts.OwnerName) {
			continue
		}
		ready, total, restarts, statusStr, lvl := podStatusSummary(&pod)
		age := time.Since(pod.CreationTimestamp.Time)
		cpuStr, memStr := "n/a", "n/a"
		var cpuVal, memVal int64 = -1, -1
		if m, ok := metricsMap[pod.Namespace+"/"+pod.Name]; ok {
			cpuVal, memVal = m.cpuM, m.memB
			cpuStr = FormatMillicores(m.cpuM)
			memStr = FormatBytes(m.memB)
		}
		cells := []string{}
		if allNS {
			cells = append(cells, pod.Namespace)
		}
		cells = append(cells,
			pod.Name,
			fmt.Sprintf("%d/%d", ready, total),
			statusStr,
			fmt.Sprintf("%d", restarts),
			cpuStr,
			memStr,
			pod.Status.PodIP,
			pod.Spec.NodeName,
			FormatAge(age),
		)
		ownerRef := ""
		if len(pod.OwnerReferences) > 0 {
			ownerRef = pod.OwnerReferences[0].Kind + "/" + pod.OwnerReferences[0].Name
		}
		rows = append(rows, Row{
			UID: string(pod.UID), Name: pod.Name, Namespace: pod.Namespace, Kind: "Pod", GVR: GVRPods,
			Cells: cells, Status: lvl, StatusText: statusStr, Age: age,
			Labels: pod.Labels, Annotations: pod.Annotations, NodeName: pod.Spec.NodeName, OwnerRef: ownerRef,
			SortValues: map[string]any{
				"namespace": pod.Namespace, "name": pod.Name, "status": statusStr,
				"restarts": int64(restarts), "cpu": cpuVal, "mem": memVal,
				"node": pod.Spec.NodeName, "age": int64(age),
			},
		})
	}
	return TableData{GVR: GVRPods, Title: "Pods", Namespace: opts.Namespace, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func podBelongsToOwner(pod corev1.Pod, ownerName string) bool {
	for _, ref := range pod.OwnerReferences {
		if ref.Name == ownerName || strings.HasPrefix(ref.Name, ownerName+"-") {
			return true
		}
	}
	return false
}

func podStatusSummary(pod *corev1.Pod) (ready, total int, restarts int32, status string, level StatusLevel) {
	total = len(pod.Spec.Containers)
	status = string(pod.Status.Phase)
	if pod.DeletionTimestamp != nil {
		status = "Terminating"
	}
	for _, cs := range pod.Status.InitContainerStatuses {
		restarts += cs.RestartCount
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" && cs.State.Waiting.Reason != "PodInitializing" {
			status = "Init:" + cs.State.Waiting.Reason
		}
	}
	for _, cs := range pod.Status.ContainerStatuses {
		restarts += cs.RestartCount
		if cs.Ready {
			ready++
		}
		if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
			status = cs.State.Waiting.Reason
		} else if cs.State.Terminated != nil && cs.State.Terminated.Reason != "" {
			status = cs.State.Terminated.Reason
		}
	}
	level = ClassifyStatus(status)
	return
}

func (c *RealProvider) listContainersTable(ctx context.Context, ns, podName string) (TableData, error) {
	ctrs, err := c.PodContainers(ctx, ns, podName)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{
		{Name: "NAME", MinWidth: 18, Priority: 1, SortKey: "name"},
		{Name: "IMAGE", MinWidth: 32, Priority: 1},
		{Name: "READY", MinWidth: 6, Priority: 1},
		{Name: "STATE", MinWidth: 16, Priority: 1, SortKey: "status", IsStatus: true},
		{Name: "RESTARTS", MinWidth: 8, RightAlign: true, Priority: 1, SortKey: "restarts"},
		{Name: "CPU", MinWidth: 7, RightAlign: true, Priority: 2},
		{Name: "MEM", MinWidth: 8, RightAlign: true, Priority: 2},
	}
	rows := make([]Row, 0, len(ctrs))
	for _, ctr := range ctrs {
		st := ctr.State
		if ctr.Reason != "" {
			st = ctr.Reason
		}
		rows = append(rows, Row{
			UID: ns + "/" + podName + "/" + ctr.Name, Name: ctr.Name, Namespace: ns, Kind: "Container", GVR: GVRContainers,
			Cells: []string{ctr.Name, ctr.Image, fmt.Sprintf("%v", ctr.Ready), st, fmt.Sprintf("%d", ctr.Restarts), ctr.CPU, ctr.MEM},
			Status: ctr.StatusLevel, StatusText: st,
			Extra:      map[string]any{"pod": podName},
			SortValues: map[string]any{"name": ctr.Name, "status": st, "restarts": int64(ctr.Restarts)},
		})
	}
	return TableData{GVR: GVRContainers, Title: "Containers (" + podName + ")", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listDeploymentsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.AppsV1().Deployments(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "READY", MinWidth: 7, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "UP-TO-DATE", MinWidth: 10, RightAlign: true, Priority: 2},
		ColumnDef{Name: "AVAILABLE", MinWidth: 9, RightAlign: true, Priority: 2},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, d := range list.Items {
		var desired int32 = 1
		if d.Spec.Replicas != nil {
			desired = *d.Spec.Replicas
		}
		st := "Available"
		lvl := StatusOK
		if desired == 0 {
			st = "Scaled 0"
			lvl = StatusCompleted
		} else if d.Status.ReadyReplicas < desired {
			st = "Degraded"
			lvl = StatusWarning
		}
		age := time.Since(d.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, d.Namespace)
		}
		cells = append(cells, d.Name, fmt.Sprintf("%d/%d", d.Status.ReadyReplicas, desired), st, fmt.Sprintf("%d", d.Status.UpdatedReplicas), fmt.Sprintf("%d", d.Status.AvailableReplicas), FormatAge(age))
		rows = append(rows, Row{
			UID: string(d.UID), Name: d.Name, Namespace: d.Namespace, Kind: "Deployment", GVR: GVRDeployments,
			Cells: cells, Status: lvl, StatusText: st, Age: age, Labels: d.Labels,
			Extra:      map[string]any{"replicas": desired},
			SortValues: map[string]any{"namespace": d.Namespace, "name": d.Name, "status": st, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRDeployments, Title: "Deployments", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listStatefulSetsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.AppsV1().StatefulSets(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "READY", MinWidth: 7, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, s := range list.Items {
		var desired int32 = 1
		if s.Spec.Replicas != nil {
			desired = *s.Spec.Replicas
		}
		st, lvl := "Ready", StatusOK
		if s.Status.ReadyReplicas < desired {
			st, lvl = "Degraded", StatusWarning
		}
		age := time.Since(s.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, s.Namespace)
		}
		cells = append(cells, s.Name, fmt.Sprintf("%d/%d", s.Status.ReadyReplicas, desired), st, FormatAge(age))
		rows = append(rows, Row{
			UID: string(s.UID), Name: s.Name, Namespace: s.Namespace, Kind: "StatefulSet", GVR: GVRStatefulSets,
			Cells: cells, Status: lvl, StatusText: st, Age: age, Labels: s.Labels,
			Extra:      map[string]any{"replicas": desired},
			SortValues: map[string]any{"namespace": s.Namespace, "name": s.Name, "status": st, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRStatefulSets, Title: "StatefulSets", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listDaemonSetsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.AppsV1().DaemonSets(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "READY", MinWidth: 7, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true},
		ColumnDef{Name: "AVAILABLE", MinWidth: 9, RightAlign: true, Priority: 2},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, ds := range list.Items {
		st, lvl := "Ready", StatusOK
		if ds.Status.NumberReady < ds.Status.DesiredNumberScheduled {
			st, lvl = "Degraded", StatusWarning
		}
		age := time.Since(ds.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, ds.Namespace)
		}
		cells = append(cells, ds.Name, fmt.Sprintf("%d/%d", ds.Status.NumberReady, ds.Status.DesiredNumberScheduled), st, fmt.Sprintf("%d", ds.Status.NumberAvailable), FormatAge(age))
		rows = append(rows, Row{
			UID: string(ds.UID), Name: ds.Name, Namespace: ds.Namespace, Kind: "DaemonSet", GVR: GVRDaemonSets,
			Cells: cells, Status: lvl, StatusText: st, Age: age, Labels: ds.Labels,
			SortValues: map[string]any{"namespace": ds.Namespace, "name": ds.Name, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRDaemonSets, Title: "DaemonSets", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listServicesTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().Services(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 22, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "TYPE", MinWidth: 12, Priority: 1, SortKey: "status"},
		ColumnDef{Name: "CLUSTER-IP", MinWidth: 14, Priority: 2},
		ColumnDef{Name: "EXTERNAL-IP", MinWidth: 14, Priority: 3},
		ColumnDef{Name: "PORT(S)", MinWidth: 20, Priority: 1},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, s := range list.Items {
		var ports []string
		for _, pt := range s.Spec.Ports {
			ports = append(ports, fmt.Sprintf("%d/%s", pt.Port, pt.Protocol))
		}
		ext := "<none>"
		if len(s.Status.LoadBalancer.Ingress) > 0 {
			ing := s.Status.LoadBalancer.Ingress[0]
			if ing.IP != "" {
				ext = ing.IP
			} else if ing.Hostname != "" {
				ext = ing.Hostname
			}
		} else if len(s.Spec.ExternalIPs) > 0 {
			ext = strings.Join(s.Spec.ExternalIPs, ",")
		}
		age := time.Since(s.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, s.Namespace)
		}
		cells = append(cells, s.Name, string(s.Spec.Type), s.Spec.ClusterIP, ext, strings.Join(ports, ","), FormatAge(age))
		rows = append(rows, Row{
			UID: string(s.UID), Name: s.Name, Namespace: s.Namespace, Kind: "Service", GVR: GVRServices,
			Cells: cells, Status: StatusOK, StatusText: string(s.Spec.Type), Age: age, Labels: s.Spec.Selector,
			SortValues: map[string]any{"namespace": s.Namespace, "name": s.Name, "status": string(s.Spec.Type), "age": int64(age)},
		})
	}
	return TableData{GVR: GVRServices, Title: "Services", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listNodesTable(ctx context.Context, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().Nodes().List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	type nm struct{ cpuM, memB int64 }
	mMap := make(map[string]nm)
	if c.mc != nil {
		if mList, err := c.mc.MetricsV1beta1().NodeMetricses().List(ctx, metav1.ListOptions{}); err == nil {
			for _, m := range mList.Items {
				mMap[m.Name] = nm{m.Usage.Cpu().MilliValue(), m.Usage.Memory().Value()}
			}
		}
	}
	cols := []ColumnDef{
		{Name: "NAME", MinWidth: 18, Priority: 1, SortKey: "name"},
		{Name: "STATUS", MinWidth: 18, Priority: 1, IsStatus: true, SortKey: "status"},
		{Name: "ROLES", MinWidth: 14, Priority: 2},
		{Name: "VERSION", MinWidth: 10, Priority: 2},
		{Name: "CPU", MinWidth: 10, RightAlign: true, Priority: 1, SortKey: "cpu"},
		{Name: "MEM", MinWidth: 10, RightAlign: true, Priority: 1, SortKey: "mem"},
		{Name: "INTERNAL-IP", MinWidth: 13, Priority: 3, WideOnly: true},
		{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	}
	rows := make([]Row, 0, len(list.Items))
	for _, n := range list.Items {
		st := "NotReady"
		lvl := StatusError
		for _, cond := range n.Status.Conditions {
			if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
				st = "Ready"
				lvl = StatusOK
			}
		}
		if n.Spec.Unschedulable {
			st += ",Cordoned"
			lvl = StatusTerminating
		}
		var roles []string
		for k := range n.Labels {
			if strings.HasPrefix(k, "node-role.kubernetes.io/") {
				roles = append(roles, strings.TrimPrefix(k, "node-role.kubernetes.io/"))
			}
		}
		roleStr := "<none>"
		if len(roles) > 0 {
			roleStr = strings.Join(roles, ",")
		}
		ip := ""
		for _, a := range n.Status.Addresses {
			if a.Type == corev1.NodeInternalIP {
				ip = a.Address
				break
			}
		}
		cpuStr, memStr := "n/a", "n/a"
		var cpuVal, memVal int64 = -1, -1
		if m, ok := mMap[n.Name]; ok {
			cpuVal, memVal = m.cpuM, m.memB
			cpuStr = FormatMillicores(m.cpuM)
			memStr = FormatBytes(m.memB)
		}
		age := time.Since(n.CreationTimestamp.Time)
		rows = append(rows, Row{
			UID: string(n.UID), Name: n.Name, Kind: "Node", GVR: GVRNodes,
			Cells: []string{n.Name, st, roleStr, n.Status.NodeInfo.KubeletVersion, cpuStr, memStr, ip, FormatAge(age)},
			Status: lvl, StatusText: st, Age: age, Labels: n.Labels,
			Extra:      map[string]any{"unschedulable": n.Spec.Unschedulable},
			SortValues: map[string]any{"name": n.Name, "status": st, "cpu": cpuVal, "mem": memVal, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRNodes, Title: "Nodes", Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listNamespacesTable(ctx context.Context, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().Namespaces().List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{
		{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
		{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
		{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
	}
	rows := make([]Row, 0, len(list.Items))
	for _, n := range list.Items {
		st := string(n.Status.Phase)
		age := time.Since(n.CreationTimestamp.Time)
		rows = append(rows, Row{
			UID: string(n.UID), Name: n.Name, Kind: "Namespace", GVR: GVRNamespaces,
			Cells: []string{n.Name, st, FormatAge(age)},
			Status: ClassifyStatus(st), StatusText: st, Age: age, Labels: n.Labels,
			SortValues: map[string]any{"name": n.Name, "status": st, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRNamespaces, Title: "Namespaces", Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listSecretsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().Secrets(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 26, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "TYPE", MinWidth: 20, Priority: 1},
		ColumnDef{Name: "DATA", MinWidth: 5, RightAlign: true, Priority: 1},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, s := range list.Items {
		age := time.Since(s.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, s.Namespace)
		}
		cells = append(cells, s.Name, string(s.Type), fmt.Sprintf("%d", len(s.Data)), FormatAge(age))
		rows = append(rows, Row{
			UID: string(s.UID), Name: s.Name, Namespace: s.Namespace, Kind: "Secret", GVR: GVRSecrets,
			Cells: cells, Status: StatusOK, Age: age, Labels: s.Labels,
			SortValues: map[string]any{"namespace": s.Namespace, "name": s.Name, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRSecrets, Title: "Secrets", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listConfigMapsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().ConfigMaps(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 26, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "DATA", MinWidth: 5, RightAlign: true, Priority: 1},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, cm := range list.Items {
		age := time.Since(cm.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, cm.Namespace)
		}
		cells = append(cells, cm.Name, fmt.Sprintf("%d", len(cm.Data)+len(cm.BinaryData)), FormatAge(age))
		rows = append(rows, Row{
			UID: string(cm.UID), Name: cm.Name, Namespace: cm.Namespace, Kind: "ConfigMap", GVR: GVRConfigMaps,
			Cells: cells, Status: StatusOK, Age: age, Labels: cm.Labels,
			SortValues: map[string]any{"namespace": cm.Namespace, "name": cm.Name, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRConfigMaps, Title: "ConfigMaps", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listCronJobsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.BatchV1().CronJobs(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 24, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "SCHEDULE", MinWidth: 14, Priority: 1},
		ColumnDef{Name: "SUSPEND", MinWidth: 8, Priority: 2},
		ColumnDef{Name: "ACTIVE", MinWidth: 6, RightAlign: true, Priority: 2},
		ColumnDef{Name: "LAST RUN", MinWidth: 9, RightAlign: true, Priority: 1},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, cj := range list.Items {
		susp := false
		if cj.Spec.Suspend != nil {
			susp = *cj.Spec.Suspend
		}
		lastRun := "<none>"
		if cj.Status.LastScheduleTime != nil {
			lastRun = FormatAge(time.Since(cj.Status.LastScheduleTime.Time))
		}
		age := time.Since(cj.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, cj.Namespace)
		}
		cells = append(cells, cj.Name, cj.Spec.Schedule, fmt.Sprintf("%v", susp), fmt.Sprintf("%d", len(cj.Status.Active)), lastRun, FormatAge(age))
		rows = append(rows, Row{
			UID: string(cj.UID), Name: cj.Name, Namespace: cj.Namespace, Kind: "CronJob", GVR: GVRCronJobs,
			Cells: cells, Status: StatusOK, Age: age, Labels: cj.Labels,
			SortValues: map[string]any{"namespace": cj.Namespace, "name": cj.Name, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRCronJobs, Title: "CronJobs", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listJobsTable(ctx context.Context, ns string, allNS bool, opts ListOptions, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.BatchV1().Jobs(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 28, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "COMPLETIONS", MinWidth: 11, RightAlign: true, Priority: 1},
		ColumnDef{Name: "STATUS", MinWidth: 12, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "AGE", MinWidth: 5, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, j := range list.Items {
		if opts.OwnerName != "" {
			owned := false
			for _, ref := range j.OwnerReferences {
				if ref.Name == opts.OwnerName {
					owned = true
				}
			}
			if !owned {
				continue
			}
		}
		var comp int32 = 1
		if j.Spec.Completions != nil {
			comp = *j.Spec.Completions
		}
		st, lvl := "Running", StatusOK
		if j.Status.Succeeded >= comp {
			st, lvl = "Complete", StatusCompleted
		} else if j.Status.Failed > 0 {
			st, lvl = "Failed", StatusError
		}
		age := time.Since(j.CreationTimestamp.Time)
		cells := []string{}
		if allNS {
			cells = append(cells, j.Namespace)
		}
		cells = append(cells, j.Name, fmt.Sprintf("%d/%d", j.Status.Succeeded, comp), st, FormatAge(age))
		rows = append(rows, Row{
			UID: string(j.UID), Name: j.Name, Namespace: j.Namespace, Kind: "Job", GVR: GVRJobs,
			Cells: cells, Status: lvl, StatusText: st, Age: age, Labels: j.Labels,
			SortValues: map[string]any{"namespace": j.Namespace, "name": j.Name, "status": st, "age": int64(age)},
		})
	}
	return TableData{GVR: GVRJobs, Title: "Jobs", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func (c *RealProvider) listEventsTable(ctx context.Context, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	list, err := c.cs.CoreV1().Events(ns).List(ctx, listOpts)
	if err != nil {
		return TableData{}, err
	}
	cols := []ColumnDef{}
	if allNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 12, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "TYPE", MinWidth: 10, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "REASON", MinWidth: 16, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "OBJECT", MinWidth: 28, Priority: 2},
		ColumnDef{Name: "COUNT", MinWidth: 5, RightAlign: true, Priority: 2},
		ColumnDef{Name: "MESSAGE", MinWidth: 36, Priority: 1},
		ColumnDef{Name: "LAST SEEN", MinWidth: 9, RightAlign: true, Priority: 1, SortKey: "age"},
	)
	rows := make([]Row, 0, len(list.Items))
	for _, ev := range list.Items {
		ts := ev.LastTimestamp.Time
		if ts.IsZero() {
			ts = ev.CreationTimestamp.Time
		}
		age := time.Since(ts)
		lvl := StatusOK
		if ev.Type == "Warning" {
			lvl = StatusWarning
		}
		obj := ev.InvolvedObject.Kind + "/" + ev.InvolvedObject.Name
		cells := []string{}
		if allNS {
			cells = append(cells, ev.Namespace)
		}
		cells = append(cells, ev.Type, ev.Reason, obj, fmt.Sprintf("%d", ev.Count), ev.Message, FormatAge(age))
		rows = append(rows, Row{
			UID: string(ev.UID), Name: obj, Namespace: ev.Namespace, Kind: "Event", GVR: GVREvents,
			Cells: cells, Status: lvl, StatusText: ev.Type, Age: age,
			SortValues: map[string]any{"namespace": ev.Namespace, "name": ev.Reason, "status": ev.Type, "age": int64(age)},
		})
	}
	return TableData{GVR: GVREvents, Title: "Events", Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

// listDynamicTable handles EVERY other Kubernetes built-in resource and any CRD via Dynamic Client!
func (c *RealProvider) listDynamicTable(ctx context.Context, gvr GVR, ns string, allNS bool, listOpts metav1.ListOptions) (TableData, error) {
	meta, _ := c.ResolveResource(gvr.Resource)
	sgvr := toSchemaGVR(gvr)

	var uList *unstructured.UnstructuredList
	var err error
	if meta.Namespaced && ns != "" {
		uList, err = c.dyn.Resource(sgvr).Namespace(ns).List(ctx, listOpts)
	} else {
		uList, err = c.dyn.Resource(sgvr).List(ctx, listOpts)
	}
	if err != nil {
		return TableData{}, err
	}

	showNS := meta.Namespaced && allNS
	cols := []ColumnDef{}
	if showNS {
		cols = append(cols, ColumnDef{Name: "NAMESPACE", MinWidth: 14, Priority: 1, SortKey: "namespace"})
	}
	cols = append(cols,
		ColumnDef{Name: "NAME", MinWidth: 28, Priority: 1, SortKey: "name"},
		ColumnDef{Name: "STATUS", MinWidth: 14, Priority: 1, IsStatus: true, SortKey: "status"},
		ColumnDef{Name: "AGE", MinWidth: 6, RightAlign: true, Priority: 1, SortKey: "age"},
	)

	rows := make([]Row, 0, len(uList.Items))
	for _, item := range uList.Items {
		st := extractUnstructuredStatus(&item)
		age := time.Since(item.GetCreationTimestamp().Time)
		cells := []string{}
		if showNS {
			cells = append(cells, item.GetNamespace())
		}
		cells = append(cells, item.GetName(), st, FormatAge(age))
		rows = append(rows, Row{
			UID: string(item.GetUID()), Name: item.GetName(), Namespace: item.GetNamespace(),
			Kind: item.GetKind(), GVR: gvr, Cells: cells,
			Status: ClassifyStatus(st), StatusText: st, Age: age,
			Labels:     item.GetLabels(),
			SortValues: map[string]any{"namespace": item.GetNamespace(), "name": item.GetName(), "status": st, "age": int64(age)},
		})
	}
	title := gvr.Resource
	if len(title) > 0 {
		title = strings.ToUpper(title[:1]) + title[1:]
	}
	return TableData{GVR: gvr, Title: title, Namespace: ns, Columns: cols, Rows: rows, UpdatedAt: time.Now()}, nil
}

func extractUnstructuredStatus(u *unstructured.Unstructured) string {
	if phase, found, _ := unstructured.NestedString(u.Object, "status", "phase"); found && phase != "" {
		return phase
	}
	if state, found, _ := unstructured.NestedString(u.Object, "status", "state"); found && state != "" {
		return state
	}
	if conds, found, _ := unstructured.NestedSlice(u.Object, "status", "conditions"); found && len(conds) > 0 {
		for _, c := range conds {
			cm, ok := c.(map[string]any)
			if !ok {
				continue
			}
			tp, _ := cm["type"].(string)
			st, _ := cm["status"].(string)
			if tp == "Ready" || tp == "Available" || tp == "Established" {
				if st == "True" {
					return tp
				}
				if reason, _ := cm["reason"].(string); reason != "" {
					return reason
				}
				return "Not" + tp
			}
		}
	}
	return "Active"
}
