package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/ifuryst/skillhub/internal/cli"
	"github.com/ifuryst/skillhub/internal/config"
	"github.com/ifuryst/skillhub/internal/version"
	"github.com/spf13/cobra"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		cfg.CLIAPIBaseURL = "http://127.0.0.1:8080"
	}

	home, _ := os.UserHomeDir()
	defaultInstallDir := filepath.Join(home, ".skillhub", "skills")

	var (
		apiBaseURL      = cfg.CLIAPIBaseURL
		registryName    = cfg.CLIRegistry
		registryConfig  string
		installDir      = defaultInstallDir
		mode            string
		selfManifestURL string
	)

	rootCmd := &cobra.Command{
		Use:   "skillhub",
		Short: "skillhub CLI",
	}
	rootCmd.PersistentFlags().StringVar(&apiBaseURL, "api-base-url", apiBaseURL, "skillhub API base URL")
	rootCmd.PersistentFlags().StringVar(&registryName, "registry", registryName, "named registry to use")
	rootCmd.PersistentFlags().StringVar(&registryConfig, "registry-config", "", "registry config path")
	rootCmd.PersistentFlags().StringVar(&installDir, "install-dir", installDir, "install root directory")
	rootCmd.PersistentFlags().StringVar(&mode, "mode", "generic", "install mode: generic or openclaw")
	rootCmd.PersistentFlags().StringVar(&selfManifestURL, "self-manifest-url", "", "self-upgrade manifest URL")
	rootCmd.Version = version.Version

	rootCmd.AddCommand(searchCmd(&apiBaseURL, &registryName, &registryConfig, &installDir))
	rootCmd.AddCommand(installCmd(&apiBaseURL, &registryName, &registryConfig, &installDir, &mode))
	rootCmd.AddCommand(upgradeCmd(&apiBaseURL, &registryName, &registryConfig, &installDir, &mode))
	rootCmd.AddCommand(listCmd(&apiBaseURL, &registryName, &registryConfig, &installDir, &mode))
	rootCmd.AddCommand(selfUpgradeCmd(&selfManifestURL))
	rootCmd.AddCommand(registryCmd(&apiBaseURL, &registryName, &registryConfig))

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newInstaller(apiBaseURL, registryName, registryConfig, installDir string) (*cli.Installer, error) {
	resolved, err := cli.RegistryResolver{
		ExplicitBaseURL: apiBaseURL,
		RegistryName:    registryName,
		ConfigPath:      registryConfig,
	}.Resolve()
	if err != nil {
		return nil, err
	}
	return cli.NewInstaller(resolved.APIBaseURL, installDir, resolved.Token), nil
}

func searchCmd(apiBaseURL, registryName, registryConfig, installDir *string) *cobra.Command {
	var tags []string
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search skills from remote API",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			installer, err := newInstaller(*apiBaseURL, *registryName, *registryConfig, *installDir)
			if err != nil {
				return err
			}
			items, err := installer.Search(cmd.Context(), args[0], tags)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "SLUG\tVERSION\tMODE\tDISPLAY\tNAME\tTAGS")
			for _, item := range items {
				display := item.Label
				if display == "" {
					display = item.Name
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Slug, item.Version, item.Mode, display, item.Name, strings.Join(item.Tags, ","))
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "filter by tag, repeatable")
	return cmd
}

func installCmd(apiBaseURL, registryName, registryConfig, installDir, mode *string) *cobra.Command {
	return &cobra.Command{
		Use:   "install <slug>",
		Short: "Install a skill zip and update the lockfile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			installer, err := newInstaller(*apiBaseURL, *registryName, *registryConfig, *installDir)
			if err != nil {
				return err
			}
			item, err := installer.Install(context.Background(), args[0], *mode)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "installed %s %s -> %s\n", item.Slug, item.Version, item.InstallDir)
			return nil
		},
	}
}

func upgradeCmd(apiBaseURL, registryName, registryConfig, installDir, mode *string) *cobra.Command {
	return &cobra.Command{
		Use:   "upgrade [slug]",
		Short: "Upgrade installed skills using each skill's config.json update_url",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			slug := ""
			if len(args) == 1 {
				slug = args[0]
			}
			installer, err := newInstaller(*apiBaseURL, *registryName, *registryConfig, *installDir)
			if err != nil {
				return err
			}
			items, err := installer.Upgrade(context.Background(), slug, *mode)
			if err != nil {
				return err
			}
			for _, item := range items {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\n", item.Slug, item.Version, item.InstallDir)
			}
			return nil
		},
	}
}

func listCmd(apiBaseURL, registryName, registryConfig, installDir, mode *string) *cobra.Command {
	var tags []string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List installed skills from the lockfile",
		RunE: func(cmd *cobra.Command, args []string) error {
			installer, err := newInstaller(*apiBaseURL, *registryName, *registryConfig, *installDir)
			if err != nil {
				return err
			}
			items, err := installer.List(*mode, tags)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "SLUG\tVERSION\tMODE\tDISPLAY\tTAGS\tDIR")
			for _, item := range items {
				display := item.Label
				if display == "" {
					display = item.Name
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", item.Slug, item.Version, item.Mode, display, strings.Join(item.Tags, ","), item.InstallDir)
			}
			return w.Flush()
		},
	}
	cmd.Flags().StringSliceVar(&tags, "tag", nil, "filter installed skills by tag, repeatable")
	return cmd
}

func registryCmd(apiBaseURL, registryName, registryConfig *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "registry",
		Short: "Manage skillhub registries and auth tokens",
	}
	cmd.AddCommand(registryAddCmd(registryConfig))
	cmd.AddCommand(registryListCmd(registryConfig))
	cmd.AddCommand(registryUseCmd(registryConfig))
	cmd.AddCommand(registryRemoveCmd(registryConfig))
	cmd.AddCommand(registryLoginCmd(registryConfig))
	cmd.AddCommand(registryLogoutCmd(registryConfig))
	cmd.AddCommand(registryCurrentCmd(apiBaseURL, registryName, registryConfig))
	return cmd
}

func registryAddCmd(registryConfig *string) *cobra.Command {
	var (
		baseURL     string
		makeDefault bool
	)
	cmd := &cobra.Command{
		Use:   "add <name>",
		Short: "Add or update a registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			entry, err := cli.UpsertRegistry(*registryConfig, args[0], baseURL, makeDefault)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "saved registry %s -> %s\n", entry.Name, entry.APIBaseURL)
			return nil
		},
	}
	cmd.Flags().StringVar(&baseURL, "api-base-url", "", "registry API base URL")
	_ = cmd.MarkFlagRequired("api-base-url")
	cmd.Flags().BoolVar(&makeDefault, "default", false, "set as current default registry")
	return cmd
}

func registryListCmd(registryConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured registries",
		RunE: func(cmd *cobra.Command, args []string) error {
			items, current, err := cli.ListRegistries(*registryConfig)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "CURRENT\tNAME\tAPI_BASE_URL\tAUTH")
			for _, item := range items {
				currentFlag := ""
				if item.Name == current {
					currentFlag = "*"
				}
				authFlag := "no"
				if strings.TrimSpace(item.Token) != "" {
					authFlag = "yes"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", currentFlag, item.Name, item.APIBaseURL, authFlag)
			}
			return w.Flush()
		},
	}
}

func registryUseCmd(registryConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "use <name>",
		Short: "Set the current default registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cli.SetCurrentRegistry(*registryConfig, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "current registry set to %s\n", strings.ToLower(strings.TrimSpace(args[0])))
			return nil
		},
	}
}

func registryRemoveCmd(registryConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a configured registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cli.RemoveRegistry(*registryConfig, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed registry %s\n", strings.ToLower(strings.TrimSpace(args[0])))
			return nil
		},
	}
}

func registryLoginCmd(registryConfig *string) *cobra.Command {
	var (
		token      string
		tokenStdin bool
	)
	cmd := &cobra.Command{
		Use:   "login <name>",
		Short: "Store a bearer token for a registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if tokenStdin {
				data, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				token = strings.TrimSpace(string(data))
			}
			if err := cli.SaveRegistryToken(*registryConfig, args[0], token); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "stored token for %s\n", strings.ToLower(strings.TrimSpace(args[0])))
			return nil
		},
	}
	cmd.Flags().StringVar(&token, "token", "", "bearer token")
	cmd.Flags().BoolVar(&tokenStdin, "token-stdin", false, "read bearer token from stdin")
	return cmd
}

func registryLogoutCmd(registryConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "logout <name>",
		Short: "Remove the stored token for a registry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cli.ClearRegistryToken(*registryConfig, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed token for %s\n", strings.ToLower(strings.TrimSpace(args[0])))
			return nil
		},
	}
}

func registryCurrentCmd(apiBaseURL, registryName, registryConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "current",
		Short: "Show the effective registry",
		RunE: func(cmd *cobra.Command, args []string) error {
			resolved, err := cli.RegistryResolver{
				ExplicitBaseURL: *apiBaseURL,
				RegistryName:    *registryName,
				ConfigPath:      *registryConfig,
			}.Resolve()
			if err != nil {
				return err
			}
			name := resolved.Name
			if name == "" {
				name = "(direct)"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "name: %s\napi_base_url: %s\nauth: %t\n", name, resolved.APIBaseURL, resolved.HasAuth())
			return nil
		},
	}
}

func selfUpgradeCmd(selfManifestURL *string) *cobra.Command {
	return &cobra.Command{
		Use:   "self-upgrade",
		Short: "Upgrade the skillhub CLI binary",
		RunE: func(cmd *cobra.Command, args []string) error {
			if *selfManifestURL == "" {
				return fmt.Errorf("--self-manifest-url is required")
			}
			versionValue, err := cli.SelfUpgrade(cmd.Context(), *selfManifestURL)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "upgraded skillhub CLI to %s\n", versionValue)
			return nil
		},
	}
}
