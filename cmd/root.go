package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var version = "dev"
var commit = "unknown"

var rootCmd = &cobra.Command{
	Use:   "yaks",
	Short: "A Kubernetes context & namespace switcher",
	Long: `yaks (Yet Another Kontext Switcher) is a multiplatform Kubernetes
context and namespace switcher. It uses in-place eval-based switching with
per-session kubeconfig files so context changes don't leak between terminals.

Features:
  - Interactive context switching with fzf support
  - Namespace switching within a context
  - Isolated per-session kubeconfig files
  - Shell prompt integration (bash, zsh, fish, PowerShell)
  - Pre/post/exit hooks with glob matching
  - Multi-kubeconfig file merging`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return err
	}
	return nil
}

func init() {
	// The shell wrappers eval whatever a --shell-eval command writes to stdout,
	// so help must go to stderr there.
	defaultHelp := rootCmd.HelpFunc()
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if f := cmd.Flags().Lookup("shell-eval"); f != nil && f.Value.String() != "" {
			cmd.SetOut(cmd.ErrOrStderr())
		}
		defaultHelp(cmd, args)
	})

	rootCmd.AddCommand(activateCmd)
	rootCmd.AddCommand(ctxCmd)
	rootCmd.AddCommand(nsCmd)
	rootCmd.AddCommand(aliasCmd)
	rootCmd.AddCommand(execCmd)
	rootCmd.AddCommand(infoCmd)
	rootCmd.AddCommand(initShellCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(versionCmd)
	rootCmd.AddCommand(completionCmd)
}
