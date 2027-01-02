package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/todda86/yaks/pkg/kubeconfig"
	"github.com/todda86/yaks/pkg/shell"
)

var execNamespace string

var execCmd = &cobra.Command{
	Use:   "exec <context> <namespace> -- <command> [args...]",
	Short: "Run a command in a context/namespace without a shell",
	Long: `Execute a command in the specified context and namespace without
spawning an interactive shell. The command runs with an isolated
kubeconfig and inherits stdin/stdout/stderr. The process exits
with the same exit code as the executed command.

Examples:
  yaks exec my-cluster default -- kubectl get pods
  yaks exec prod kube-system -- helm list
  yaks exec staging -n monitoring -- kubectl logs -f deploy/prometheus`,
	Args:              cobra.MinimumNArgs(1),
	ValidArgsFunction: completeExecArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ea := parseExecArgs(args)
		if ea.help {
			return cmd.Help()
		}
		if len(ea.command) == 0 {
			return fmt.Errorf("no command given (usage: yaks %s)", cmd.Use)
		}
		if ea.namespace == "" {
			ea.namespace = execNamespace
		}

		cfg, _, err := kubeconfig.LoadAll()
		if err != nil {
			return err
		}
		contextName, err := loadAliases().Resolve(ea.context, cfg.ListContextNames())
		if err != nil {
			return err
		}

		exitCode, err := shell.ExecCommand(contextName, ea.namespace, ea.command)
		if err != nil {
			return err
		}
		if exitCode != 0 {
			os.Exit(exitCode)
		}
		return nil
	},
}

type execArgs struct {
	context   string
	namespace string
	command   []string
	help      bool
}

// parseExecArgs splits everything from the context name onwards into
//
//	<context> [namespace] [-n namespace] [--] <command> [args...]
//
// Flag parsing stops at the context name (see SetInterspersed below), so that
// flags meant for the child command are never taken as yaks flags. The -n flag
// is therefore handled here when it follows the context. It wins over a
// positional namespace. Without "--", the first word is the namespace unless
// one was given with -n.
func parseExecArgs(args []string) execArgs {
	ea := execArgs{context: args[0]}
	rest := args[1:]
	flagNamespace := execNamespace
	positional := ""

	for len(rest) > 0 {
		arg := rest[0]
		switch {
		case arg == "--":
			ea.command = rest[1:]
			rest = nil
			continue
		case arg == "-h" || arg == "--help":
			ea.help = true
			return ea
		case (arg == "-n" || arg == "--namespace") && len(rest) > 1:
			flagNamespace = rest[1]
			rest = rest[2:]
			continue
		case strings.HasPrefix(arg, "--namespace="):
			flagNamespace = strings.TrimPrefix(arg, "--namespace=")
			rest = rest[1:]
			continue
		case strings.HasPrefix(arg, "-n") && len(arg) > 2:
			flagNamespace = strings.TrimPrefix(strings.TrimPrefix(arg, "-n"), "=")
			rest = rest[1:]
			continue
		case positional == "" && (flagNamespace == "" || len(rest) > 1 && rest[1] == "--"):
			positional = arg
			rest = rest[1:]
			continue
		}
		ea.command = rest
		rest = nil
	}

	ea.namespace = flagNamespace
	if ea.namespace == "" {
		ea.namespace = positional
	}
	return ea
}

// completeExecArgs provides tab-completion for the exec command's positional
// arguments: context name (first arg) and namespace (second arg).
func completeExecArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	switch len(args) {
	case 0:
		// Complete context names
		return contextCompletions()
	case 1:
		// Complete namespace names
		ns, err := getClusterNamespaces()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		return ns, cobra.ShellCompDirectiveNoFileComp
	default:
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
}

func init() {
	execCmd.Flags().SetInterspersed(false)
	execCmd.Flags().StringVarP(&execNamespace, "namespace", "n", "", "Namespace to use (alternative to positional arg)")
}
