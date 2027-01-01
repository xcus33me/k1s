package k8s

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
)

type pfManager struct {
	mu       sync.RWMutex
	sessions []*PortForwardSession
	nextID   int
}

func newPFManager() *pfManager {
	return &pfManager{}
}

func (m *pfManager) start(ctx context.Context, cfg *rest.Config, cs *kubernetes.Clientset, spec PortForwardSpec) (*PortForwardSession, error) {
	podName := spec.ResourceName
	if spec.ResourceKind == "Service" {
		svc, err := cs.CoreV1().Services(spec.Namespace).Get(ctx, spec.ResourceName, metav1.GetOptions{})
		if err != nil {
			return nil, fmt.Errorf("lookup service %s/%s: %w", spec.Namespace, spec.ResourceName, err)
		}
		if len(svc.Spec.Selector) == 0 {
			return nil, fmt.Errorf("service %s has no pod selector", spec.ResourceName)
		}
		pods, err := cs.CoreV1().Pods(spec.Namespace).List(ctx, metav1.ListOptions{
			LabelSelector: labels.SelectorFromSet(svc.Spec.Selector).String(),
		})
		if err != nil || len(pods.Items) == 0 {
			return nil, fmt.Errorf("no backing pods found for service %s", spec.ResourceName)
		}
		podName = pods.Items[0].Name
		for _, p := range pods.Items {
			if p.Status.Phase == "Running" {
				podName = p.Name
				break
			}
		}
	}

	reqURL := cs.CoreV1().RESTClient().Post().
		Resource("pods").
		Namespace(spec.Namespace).
		Name(podName).
		SubResource("portforward").
		URL()

	transport, upgrader, err := spdy.RoundTripperFor(cfg)
	if err != nil {
		return nil, fmt.Errorf("spdy transport: %w", err)
	}

	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, reqURL)

	addr := spec.Address
	if addr == "" {
		addr = "127.0.0.1"
	}
	stopCh := make(chan struct{})
	readyCh := make(chan struct{})
	var outBuf, errBuf bytes.Buffer

	ports := []string{fmt.Sprintf("%d:%d", spec.LocalPort, spec.RemotePort)}
	fw, err := portforward.NewOnAddresses(dialer, []string{addr}, ports, stopCh, readyCh, &outBuf, &errBuf)
	if err != nil {
		return nil, fmt.Errorf("create portforward: %w", err)
	}

	m.mu.Lock()
	m.nextID++
	sess := &PortForwardSession{
		ID:           fmt.Sprintf("pf-%d", m.nextID),
		Namespace:    spec.Namespace,
		ResourceKind: spec.ResourceKind,
		ResourceName: spec.ResourceName,
		Container:    spec.Container,
		Address:      addr,
		LocalPort:    spec.LocalPort,
		RemotePort:   spec.RemotePort,
		StartedAt:    time.Now(),
		Status:       "Starting",
	}
	sess.SetStopChannel(stopCh)
	m.sessions = append(m.sessions, sess)
	m.mu.Unlock()

	errCh := make(chan error, 1)
	go func() {
		if err := fw.ForwardPorts(); err != nil {
			m.mu.Lock()
			sess.Status = "Error"
			sess.Error = err.Error()
			m.mu.Unlock()
			errCh <- err
		}
	}()

	select {
	case <-readyCh:
		m.mu.Lock()
		sess.Status = "Active"
		m.mu.Unlock()
		return sess, nil
	case err := <-errCh:
		_ = m.stop(sess.ID)
		return nil, err
	case <-time.After(8 * time.Second):
		_ = m.stop(sess.ID)
		return nil, fmt.Errorf("port-forward timed out (%s)", errBuf.String())
	case <-ctx.Done():
		_ = m.stop(sess.ID)
		return nil, ctx.Err()
	}
}

func (m *pfManager) stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.sessions {
		if s.ID == id {
			s.Stop()
			m.sessions = append(m.sessions[:i], m.sessions[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("port-forward %s not found", id)
}

func (m *pfManager) list() []*PortForwardSession {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]*PortForwardSession(nil), m.sessions...)
}

func (m *pfManager) closeAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		s.Stop()
	}
	m.sessions = nil
}

// Suppress unused import if url is used only indirectly
var _ *url.URL
