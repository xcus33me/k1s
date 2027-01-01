package main

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"k1s/internal/app"
	"k1s/internal/config"
	"k1s/internal/k8s"
	"k1s/internal/k8s/mock"
	"k1s/internal/theme"
)

const version = "0.1.0"

func main() {
	var (
		kubeconfig string
		contextArg string
		namespace  string
		command    string
		themeFlag  string
		readOnly   bool
		demoMode   bool
		listThemes bool
	)

	rootCmd := &cobra.Command{
		Use:     "k1s",
		Short:   "k1s — Stylish Kubernetes TUI powered by Bubble Tea v2",
		Long:    "k1s reimagines k9s on Charm's Bubble Tea v2 & Lip Gloss v2 stack with full k9s muscle memory and a clean, modern interface.",
		Version: version,
		RunE: func(_ *cobra.Command, _ []string) error {
			if listThemes {
				fmt.Println("Available k1s themes:")
				for _, p := range theme.All() {
					mode := "dark"
					if !p.IsDark {
						mode = "light"
					}
					fmt.Printf("  %-18s %-26s (%s)\n", p.Name, p.DisplayName, mode)
				}
				return nil
			}

			cfg, err := config.Load()
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: could not parse config (%v), using defaults\n", err)
				cfg = config.Default()
			}
			if readOnly {
				cfg.ReadOnly = true
			}

			var provider k8s.Provider
			if demoMode {
				provider = mock.New(cfg.ReadOnly)
			} else {
				rp, err := k8s.NewRealProvider(kubeconfig, contextArg, cfg.ReadOnly)
				if err != nil {
					return fmt.Errorf("cannot connect to Kubernetes cluster: %w\n\nTip: run `k1s --demo` to explore the UI with a realistic demo cluster", err)
				}
				provider = rp
			}
			defer provider.Close()

			model := app.New(provider, cfg, app.Options{
				InitialCommand:   command,
				InitialNamespace: namespace,
				ThemeOverride:    themeFlag,
				ReadOnly:         cfg.ReadOnly,
			})

			p := tea.NewProgram(model)
			_, err = p.Run()
			return err
		},
	}

	f := rootCmd.Flags()
	f.StringVar(&kubeconfig, "kubeconfig", "", "Path to kubeconfig file")
	f.StringVar(&contextArg, "context", "", "Kubernetes context to use")
	f.StringVarP(&namespace, "namespace", "n", "", "Initial namespace (or 'all')")
	f.StringVarP(&command, "command", "c", "pods", "Initial resource view (e.g. pods, deploy, svc, nodes)")
	f.StringVar(&themeFlag, "theme", "", "Theme name ("+strings.Join(theme.Names(), ", ")+", auto)")
	f.BoolVar(&readOnly, "readonly", false, "Enable read-only mode (disables destructive mutations)")
	f.BoolVar(&demoMode, "demo", false, "Run with an interactive built-in demo cluster (no kubeconfig required)")
	f.BoolVar(&listThemes, "list-themes", false, "List built-in themes and exit")

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
