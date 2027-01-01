# k1s

**k1s** — a modern, stylish Kubernetes TUI built in Go on **Charm v2** (`Bubble Tea v2` + `Lip Gloss v2` + `Bubbles v2`) and `k8s.io/client-go`.

It preserves **k9s muscle memory and full cluster management power** while elevating the interface with clean typography, semantic status badges, a toggleable Split Inspector Drawer, floating Z-ordered overlays, Chroma syntax highlighting, OSC52 clipboard support, and 7 curated themes.

## Features

- **Compact 2-row Header (1-row Zen Mode via `Ctrl-e`)**: context badge (with production warning tint), namespace pill, live CPU/MEM gauges, breadcrumbs, active port-forward counter, and `[0..9]` favorite namespace pills.
- **Virtualized Resource Table**: semantic status badges (`● Running`, `◐ Pending`, `✖ CrashLoopBackOff`, `✓ Completed`), soft full-row highlight, responsive column priority, sorting (`Shift-N/A/S/C/M/R`), wide columns (`Ctrl-w`), unhealthy-only filter (`Ctrl-z`), multi-select (`Space`), and mouse click/scroll support.
- **Split Inspector Drawer (`Tab`)**: inspect `Summary`, `YAML`, `Logs`, and `Events` alongside the table without losing list context (`[` / `]` to switch tabs, `Shift-Tab` to focus).
- **Floating Overlays (Lip Gloss v2 Compositor)**:
  - Spotlight-style **Command Palette (`:`)** with fuzzy autocomplete and full k9s syntax (`:po kube-system`, `:po -A`, `:po -l app=web`, `:xray`, `:pulse`, `:pf`, `:ctx`, `:ns`, `:helm`, `:theme`).
  - **Delete Confirmation (`Ctrl-d`)** with Force/Cascade options and production safety warnings.
  - **Scale Workload (`s`)**, **Port-Forward (`Shift-F`)**, **Live Theme Picker (`:theme`)**, **Aliases (`Ctrl-a`)**, **Help (`?`)**, and bottom-right **Toasts**.
- **Full Kubernetes Backend (`client-go`)**:
  - Automatic Discovery + Dynamic Client support for **all standard resources and CRDs**.
  - Debounced Watch updates + `metrics.k8s.io` CPU/MEM integration.
  - Multi-container streaming logs (`l`/`p`) with JSON pretty-printing, container color gutters, timestamps, wrap, since presets (`0-5`), live search, and save (`Ctrl-s`).
  - Interactive Shell (`s`), Attach (`a`), Node Shell, and `$EDITOR` manifest editing (`e`) via `tea.ExecProcess`.
  - Native SPDY Port-Forwarding (`Shift-F`, `:pf`) for Pods and Services.
  - Native Helm v3 release reader (`:helm`), interactive **XRay** tree (`:xray`), and **Pulse** health dashboard (`:pulse`).
- **Interactive Demo Cluster (`--demo`)**: explore every screen, status, log stream, and action without needing a live kubeconfig.

## Quick Start

```bash
# Build
make build

# Run against your current kubeconfig
./bin/k1s

# Explore with the built-in interactive demo cluster
./bin/k1s --demo

# Start with a specific theme or read-only mode
./bin/k1s --theme tokyo-night --readonly

# List built-in themes
./bin/k1s --list-themes
```

## Configuration

Optional config file at `~/.config/k1s/config.yaml` (or `$XDG_CONFIG_HOME/k1s/config.yaml`):

```yaml
theme: catppuccin-mocha   # or auto, tokyo-night, rose-pine, dracula, nord, gruvbox, catppuccin-latte
readOnly: false
compactHeader: false
inspectorOpen: false
mouseEnabled: true
prodContexts:
  - "*prod*"
  - "*production*"
favoriteNamespaces:
  prod-eu-west:
    - payments
    - default
    - kube-system
aliases:
  po: pods
  dp: deployments
```
