package main

import (
	"context"
	"fmt"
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
		installDir      = defaultInstallDir
		mode            string
		selfManifestURL string
	)

	rootCmd := &cobra.Command{
		Use:   "skillhub",
		Short: "skillhub CLI",
	}
	rootCmd.PersistentFlags().StringVar(&apiBaseURL, "api-base-url", apiBaseURL, "skillhub API base URL")
	rootCmd.PersistentFlags().StringVar(&installDir, "install-dir", installDir, "install root directory")
	rootCmd.PersistentFlags().StringVar(&mode, "mode", "generic", "install mode: generic or openclaw")
	rootCmd.PersistentFlags().StringVar(&selfManifestURL, "self-manifest-url", "", "self-upgrade manifest URL")
	rootCmd.Version = version.Version

	rootCmd.AddCommand(searchCmd(&apiBaseURL, &installDir, &mode))
	rootCmd.AddCommand(installCmd(&apiBaseURL, &installDir, &mode))
	rootCmd.AddCommand(upgradeCmd(&apiBaseURL, &installDir, &mode))
	rootCmd.AddCommand(listCmd(&apiBaseURL, &installDir, &mode))
	rootCmd.AddCommand(selfUpgradeCmd(&selfManifestURL))

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newInstaller(apiBaseURL, installDir string) *cli.Installer {
	return cli.NewInstaller(apiBaseURL, installDir)
}

func searchCmd(apiBaseURL, installDir, mode *string) *cobra.Command {
	var tags []string
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search skills from remote API",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := newInstaller(*apiBaseURL, *installDir).Search(cmd.Context(), args[0], tags)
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

func installCmd(apiBaseURL, installDir, mode *string) *cobra.Command {
	return &cobra.Command{
		Use:   "install <slug>",
		Short: "Install a skill zip and update the lockfile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			item, err := newInstaller(*apiBaseURL, *installDir).Install(context.Background(), args[0], *mode)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "installed %s %s -> %s\n", item.Slug, item.Version, item.InstallDir)
			return nil
		},
	}
}

func upgradeCmd(apiBaseURL, installDir, mode *string) *cobra.Command {
	return &cobra.Command{
		Use:   "upgrade [slug]",
		Short: "Upgrade installed skills using each skill's config.json update_url",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			slug := ""
			if len(args) == 1 {
				slug = args[0]
			}
			items, err := newInstaller(*apiBaseURL, *installDir).Upgrade(context.Background(), slug, *mode)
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

func listCmd(apiBaseURL, installDir, mode *string) *cobra.Command {
	var tags []string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List installed skills from the lockfile",
		RunE: func(cmd *cobra.Command, args []string) error {
			items, err := newInstaller(*apiBaseURL, *installDir).List(*mode, tags)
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
