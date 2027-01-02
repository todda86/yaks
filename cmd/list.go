package cmd

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/todda86/yaks/pkg/kubeconfig"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List available contexts and namespaces",
	Long:  `List all available Kubernetes contexts from your kubeconfig files.`,
}

var listCtxCmd = &cobra.Command{
	Use:     "contexts",
	Aliases: []string{"ctx"},
	Short:   "List all available contexts",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, _, err := kubeconfig.LoadAll()
		if err != nil {
			return err
		}

		cyan := color.New(color.FgCyan, color.Bold)
		yellow := color.New(color.FgYellow)

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		// The ALIAS column only appears once there are aliases
		aliases := loadAliases()
		contexts := cfg.ListContextNames()
		header, rule := "", ""
		if len(aliases.Aliases) > 0 {
			header, rule = "\tALIAS", "\t-----"
		}
		fmt.Fprintln(w, "  \tCONTEXT\tCLUSTER\tNAMESPACE\tUSER"+header)
		fmt.Fprintln(w, "  \t-------\t-------\t---------\t----"+rule)

		for _, ctx := range cfg.Contexts {
			marker := " "
			if ctx.Name == cfg.CurrentContext {
				marker = ">"
			}
			ns := ctx.Context.Namespace
			if ns == "" {
				ns = "default"
			}
			alias := ""
			if header != "" {
				alias = "\t" + strings.Join(aliases.For(ctx.Name, contexts), ", ")
			}

			if ctx.Name == cfg.CurrentContext {
				fmt.Fprintf(w, "%s\t", marker)
				cyan.Fprintf(w, "%s", ctx.Name)
				fmt.Fprintf(w, "\t%s\t", ctx.Context.Cluster)
				yellow.Fprintf(w, "%s", ns)
				fmt.Fprintf(w, "\t%s%s\n", ctx.Context.User, alias)
			} else {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s%s\n",
					marker, ctx.Name, ctx.Context.Cluster, ns, ctx.Context.User, alias)
			}
		}
		w.Flush()
		return nil
	},
}

var listNsCmd = &cobra.Command{
	Use:     "namespaces",
	Aliases: []string{"ns"},
	Short:   "List all namespaces in the current cluster",
	RunE: func(cmd *cobra.Command, args []string) error {
		namespaces, err := getClusterNamespaces()
		if err != nil {
			return fmt.Errorf("failed to list namespaces: %w", err)
		}

		yellow := color.New(color.FgYellow, color.Bold)
		currentNs := os.Getenv("YAKS_NAMESPACE")
		if currentNs == "" {
			kubeconfigPath := os.Getenv("KUBECONFIG")
			if kubeconfigPath == "" {
				kubeconfigPath = kubeconfig.DefaultKubeconfigPath()
			}
			cfg, err := kubeconfig.Load(kubeconfigPath)
			if err == nil && cfg.CurrentContext != "" {
				ctx, err := cfg.GetContext(cfg.CurrentContext)
				if err == nil {
					currentNs = ctx.Context.Namespace
				}
			}
		}

		for _, ns := range namespaces {
			if ns == currentNs {
				yellow.Printf("> %s\n", ns)
			} else {
				fmt.Printf("  %s\n", ns)
			}
		}
		return nil
	},
}

func init() {
	listCmd.AddCommand(listCtxCmd)
	listCmd.AddCommand(listNsCmd)
}
