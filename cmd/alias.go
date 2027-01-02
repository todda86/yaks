package cmd

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/todda86/yaks/pkg/alias"
	"github.com/todda86/yaks/pkg/hooks"
	"github.com/todda86/yaks/pkg/kubeconfig"
	"github.com/todda86/yaks/pkg/state"
)

var aliasDelete bool

var aliasCmd = &cobra.Command{
	Use:   "alias [name] [context]",
	Short: "List, add or remove short names for contexts",
	Long: `Manage short names for long context names. An alias works wherever yaks
takes a context name. Aliases are stored in the yaks config file.

  yaks alias                     List all aliases
  yaks alias pay                 Show the context that "pay" stands for
  yaks alias pay <context>       Add or change an alias
  yaks alias --delete pay        Remove an alias

To show aliases in the shell prompt, add this to the config file:

  prompt:
    context: alias`,
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completeAliasArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if aliasDelete {
			if len(args) != 1 {
				return fmt.Errorf("--delete needs exactly one alias name")
			}
			target, err := alias.Remove(hooks.DefaultConfigPath(), args[0])
			if err != nil {
				return err
			}
			aliasStatus("Removed alias %s (was %s)\n", args[0], target)
			return nil
		}

		if len(args) == 2 {
			return setAlias(args[0], args[1])
		}

		aliases, err := alias.Load()
		if err != nil {
			return err
		}
		if len(args) == 1 {
			target, ok := aliases.Aliases[args[0]]
			if !ok {
				return fmt.Errorf("alias %q not found", args[0])
			}
			fmt.Println(target)
			return nil
		}
		return listAliases(aliases)
	},
}

func setAlias(name, context string) error {
	if err := alias.ValidateName(name); err != nil {
		return err
	}
	aliases, err := alias.Load()
	if err != nil {
		return err
	}
	cfg, _, err := kubeconfig.LoadAll()
	if err != nil {
		return err
	}
	if _, err := cfg.GetContext(name); err == nil {
		return fmt.Errorf("%q is already the name of a context", name)
	}

	// Another alias may be given as the context; the full name is stored
	context, err = aliases.Resolve(context, cfg.ListContextNames())
	if err != nil {
		return err
	}
	if _, err := cfg.GetContext(context); err != nil {
		return err
	}

	previous, err := alias.Set(hooks.DefaultConfigPath(), name, context)
	if err != nil {
		return err
	}
	if previous != "" && previous != context {
		aliasStatus("%s → %s (was %s)\n", name, context, previous)
	} else {
		aliasStatus("%s → %s\n", name, context)
	}
	return nil
}

func aliasStatus(format string, args ...any) {
	if !state.Quiet() {
		fmt.Printf(format, args...)
	}
}

func listAliases(aliases *alias.Config) error {
	if len(aliases.Aliases) == 0 {
		fmt.Fprintln(os.Stderr, "No aliases yet. Add one with: yaks alias <name> <context>")
		return nil
	}
	cfg, _, err := kubeconfig.LoadAll()
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ALIAS\tCONTEXT")
	fmt.Fprintln(w, "-----\t-------")
	for _, name := range aliases.Names() {
		target := aliases.Aliases[name]
		note := ""
		if _, err := cfg.GetContext(name); err == nil {
			note = " (ignored: a context has this name)"
		} else if _, err := cfg.GetContext(target); err != nil {
			note = " (context not found)"
		}
		fmt.Fprintf(w, "%s\t%s%s\n", name, target, note)
	}
	return w.Flush()
}

// loadAliases loads the aliases for a command that also works without them, so
// a broken config file is only a warning.
func loadAliases() *alias.Config {
	aliases, err := alias.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "yaks: warning: aliases are unavailable: %v\n", err)
		return &alias.Config{}
	}
	if err := aliases.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "yaks: warning: %v\n", err)
	}
	return aliases
}

// describeContext returns "alias → context", or just the context if it has no
// alias. The alias the user typed is preferred.
func describeContext(aliases *alias.Config, typed, context string, contexts []string) string {
	names := aliases.For(context, contexts)
	if len(names) == 0 {
		return context
	}
	name := names[0]
	for _, n := range names {
		if n == typed {
			name = n
		}
	}
	return name + " → " + context
}

// contextItems returns the lines of the context selector, and the context that
// each line stands for.
func contextItems(aliases *alias.Config, contexts []string, current string) ([]string, map[string]string) {
	items := make([]string, len(contexts))
	byItem := make(map[string]string, len(contexts))
	for i, c := range contexts {
		item := c
		if names := aliases.For(c, contexts); len(names) > 0 {
			item += " [" + strings.Join(names, ", ") + "]"
		}
		if c == current {
			item += " (current)"
		}
		items[i] = item
		byItem[strings.TrimSpace(item)] = c // the selector trims its result
	}
	return items, byItem
}

// contextCompletions returns all context names, and the aliases with the
// context they stand for as the description.
func contextCompletions() ([]string, cobra.ShellCompDirective) {
	cfg, _, err := kubeconfig.LoadAll()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	contexts := cfg.ListContextNames()
	completions := append([]string{}, contexts...)
	if aliases, err := alias.Load(); err == nil {
		for _, name := range aliases.Names() {
			if target, err := aliases.Resolve(name, contexts); err == nil && target != name {
				completions = append(completions, name+"\t"+target)
			}
		}
	}
	return completions, cobra.ShellCompDirectiveNoFileComp
}

func completeAliasArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	switch {
	case len(args) == 0:
		aliases, err := alias.Load()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		var completions []string
		for _, name := range aliases.Names() {
			completions = append(completions, name+"\t"+aliases.Aliases[name])
		}
		return completions, cobra.ShellCompDirectiveNoFileComp
	case len(args) == 1 && !aliasDelete:
		cfg, _, err := kubeconfig.LoadAll()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		return cfg.ListContextNames(), cobra.ShellCompDirectiveNoFileComp
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

func init() {
	aliasCmd.Flags().BoolVarP(&aliasDelete, "delete", "d", false, "Remove the alias")
}
