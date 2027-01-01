package k8s

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"sort"
	"time"

	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type helmSecretPayload struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	Info    struct {
		LastDeployed time.Time `json:"last_deployed"`
		Status       string    `json:"status"`
	} `json:"info"`
	Chart struct {
		Metadata struct {
			Name       string `json:"name"`
			Version    string `json:"version"`
			AppVersion string `json:"appVersion"`
		} `json:"metadata"`
	} `json:"chart"`
	Config   map[string]any `json:"config"`
	Manifest string         `json:"manifest"`
}

// readHelmReleases decodes Helm v3 release secrets (owner=helm) natively without shelling out to helm.
func readHelmReleases(ctx context.Context, cs *kubernetes.Clientset, namespace string) ([]HelmRelease, error) {
	ns := namespace
	if ns == "all" {
		ns = ""
	}
	secrets, err := cs.CoreV1().Secrets(ns).List(ctx, metav1.ListOptions{
		LabelSelector: "owner=helm",
	})
	if err != nil {
		return nil, err
	}

	// Keep the latest revision per (namespace, releaseName)
	type key struct{ ns, name string }
	latest := make(map[key]HelmRelease)

	for _, sec := range secrets.Items {
		raw, ok := sec.Data["release"]
		if !ok || len(raw) == 0 {
			continue
		}
		// Helm double-encodes base64 inside Secret.Data (K8s decodes outer base64, Helm encodes inner base64 + gzip)
		decoded, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil {
			continue
		}
		var payloadBytes []byte
		if len(decoded) >= 2 && decoded[0] == 0x1f && decoded[1] == 0x8b {
			gz, err := gzip.NewReader(bytes.NewReader(decoded))
			if err != nil {
				continue
			}
			payloadBytes, err = io.ReadAll(gz)
			_ = gz.Close()
			if err != nil {
				continue
			}
		} else {
			payloadBytes = decoded
		}

		var rel helmSecretPayload
		if err := json.Unmarshal(payloadBytes, &rel); err != nil {
			continue
		}

		valsYAML := "{}\n"
		if len(rel.Config) > 0 {
			if b, err := yaml.Marshal(rel.Config); err == nil {
				valsYAML = string(b)
			}
		}

		hr := HelmRelease{
			Name:         rel.Name,
			Namespace:    sec.Namespace,
			Revision:     rel.Version,
			Status:       rel.Info.Status,
			Chart:        rel.Chart.Metadata.Name + "-" + rel.Chart.Metadata.Version,
			AppVersion:   rel.Chart.Metadata.AppVersion,
			Updated:      rel.Info.LastDeployed,
			ValuesYAML:   valsYAML,
			ManifestYAML: rel.Manifest,
		}
		k := key{sec.Namespace, rel.Name}
		if prev, exists := latest[k]; !exists || hr.Revision > prev.Revision {
			latest[k] = hr
		}
	}

	out := make([]HelmRelease, 0, len(latest))
	for _, hr := range latest {
		out = append(out, hr)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}
