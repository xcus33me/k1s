package config

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Plugin defines a user-extensible external command shortcut (compatible in spirit with k9s plugins).
type Plugin struct {
	ShortCut    string   `yaml:"shortCut"`
	Description string   `yaml:"description"`
	Scopes      []string `yaml:"scopes"`
	Command     string   `yaml:"command"`
	Args        []string `yaml:"args"`
	Confirm     bool     `yaml:"confirm,omitempty"`
	Background  bool     `yaml:"background,omitempty"`
}

// Config holds persistent k1s user preferences.
type Config struct {
	Theme              string              `yaml:"theme"`
	ReadOnly           bool                `yaml:"readOnly"`
	CompactHeader      bool                `yaml:"compactHeader"`
	InspectorOpen      bool                `yaml:"inspectorOpen"`
	MouseEnabled       bool                `yaml:"mouseEnabled"`
	RefreshIntervalMs  int                 `yaml:"refreshIntervalMs"`
	LogTailLines       int64               `yaml:"logTailLines"`
	LogBufferSize      int                 `yaml:"logBufferSize"`
	ProdContexts       []string            `yaml:"prodContexts"`
	FavoriteNamespaces map[string][]string `yaml:"favoriteNamespaces"`
	Aliases            map[string]string   `yaml:"aliases"`
	Plugins            map[string]Plugin   `yaml:"plugins,omitempty"`
}

// Default returns sensible, stylish defaults for k1s.
func Default() *Config {
	return &Config{
		Theme:             "catppuccin-mocha",
		ReadOnly:          false,
		CompactHeader:     false,
		InspectorOpen:     false,
		MouseEnabled:      true,
		RefreshIntervalMs: 2000,
		LogTailLines:      200,
		LogBufferSize:     5000,
		ProdContexts:      []string{"*prod*", "*production*", "*live*"},
		FavoriteNamespaces: map[string][]string{
			"default": {"default", "kube-system"},
		},
		Aliases: map[string]string{
			"po":     "pods",
			"pod":    "pods",
			"dp":     "deployments",
			"dep":    "deployments",
			"deploy": "deployments",
			"rs":     "replicasets",
			"sts":    "statefulsets",
			"ds":     "daemonsets",
			"svc":    "services",
			"ep":     "endpoints",
			"ing":    "ingresses",
			"cm":     "configmaps",
			"sec":    "secrets",
			"no":     "nodes",
			"ns":     "namespaces",
			"ev":     "events",
			"cj":     "cronjobs",
			"job":    "jobs",
			"pv":     "persistentvolumes",
			"pvc":    "persistentvolumeclaims",
			"sa":     "serviceaccounts",
			"hpa":    "horizontalpodautoscalers",
			"crd":    "customresourcedefinitions",
			"netpol": "networkpolicies",
			"cr":     "clusterroles",
			"crb":    "clusterrolebindings",
			"rb":     "rolebindings",
		},
		Plugins: map[string]Plugin{},
	}
}

// ConfigPath returns the XDG-compliant path to k1s config.yaml.
func ConfigPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "k1s", "config.yaml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "k1s-config.yaml"
	}
	return filepath.Join(home, ".config", "k1s", "config.yaml")
}

// Load reads config.yaml if present, merging onto defaults.
func Load() (*Config, error) {
	cfg := Default()
	path := ConfigPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}

	userCfg := &Config{}
	if err := yaml.Unmarshal(data, userCfg); err != nil {
		return cfg, err
	}

	if userCfg.Theme != "" {
		cfg.Theme = userCfg.Theme
	}
	cfg.ReadOnly = userCfg.ReadOnly
	cfg.CompactHeader = userCfg.CompactHeader
	cfg.InspectorOpen = userCfg.InspectorOpen
	if userCfg.RefreshIntervalMs > 0 {
		cfg.RefreshIntervalMs = userCfg.RefreshIntervalMs
	}
	if userCfg.LogTailLines > 0 {
		cfg.LogTailLines = userCfg.LogTailLines
	}
	if userCfg.LogBufferSize > 0 {
		cfg.LogBufferSize = userCfg.LogBufferSize
	}
	if len(userCfg.ProdContexts) > 0 {
		cfg.ProdContexts = userCfg.ProdContexts
	}
	for k, v := range userCfg.FavoriteNamespaces {
		cfg.FavoriteNamespaces[k] = v
	}
	for k, v := range userCfg.Aliases {
		cfg.Aliases[k] = v
	}
	for k, v := range userCfg.Plugins {
		cfg.Plugins[k] = v
	}
	return cfg, nil
}

// Save writes the current config to disk.
func (c *Config) Save() error {
	path := ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// IsProdContext checks whether a Kubernetes context name matches any prod pattern.
func (c *Config) IsProdContext(ctxName string) bool {
	lower := strings.ToLower(ctxName)
	for _, pat := range c.ProdContexts {
		if ok, err := filepath.Match(strings.ToLower(pat), lower); err == nil && ok {
			return true
		}
	}
	return false
}

// FavoritesForContext returns up to 9 favorite namespaces for the given context.
func (c *Config) FavoritesForContext(ctxName string) []string {
	if favs, ok := c.FavoriteNamespaces[ctxName]; ok && len(favs) > 0 {
		return favs
	}
	if favs, ok := c.FavoriteNamespaces["default"]; ok && len(favs) > 0 {
		return favs
	}
	return []string{"default", "kube-system"}
}

// RecordFavoriteNamespace ensures a namespace is promoted into the context's favorite bar.
func (c *Config) RecordFavoriteNamespace(ctxName, ns string) {
	if ns == "" || ns == "all" {
		return
	}
	if c.FavoriteNamespaces == nil {
		c.FavoriteNamespaces = make(map[string][]string)
	}
	favs := append([]string(nil), c.FavoritesForContext(ctxName)...)
	for _, f := range favs {
		if f == ns {
			return
		}
	}
	favs = append(favs, ns)
	if len(favs) > 9 {
		favs = favs[len(favs)-9:]
	}
	c.FavoriteNamespaces[ctxName] = favs
}
