// Package alias resolves short names for Kubernetes contexts. Aliases live in
// the yaks config file, next to the hooks.
package alias

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"

	"github.com/todda86/yaks/pkg/hooks"
	"gopkg.in/yaml.v3"
)

// Values of the prompt.context setting.
const (
	PromptName  = "name"
	PromptAlias = "alias"
)

// Config holds the parts of the config file that concern aliases.
type Config struct {
	Aliases map[string]string `yaml:"aliases"`
	Prompt  PromptConfig      `yaml:"prompt"`
}

// PromptConfig controls what the shell prompt shows.
type PromptConfig struct {
	Context string `yaml:"context"`
}

// Load reads the default config file. A missing file gives an empty Config.
func Load() (*Config, error) {
	return LoadFrom(hooks.DefaultConfigPath())
}

// LoadFrom reads the config file at path. A missing file gives an empty Config.
func LoadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("failed to read config %s: %w", path, err)
	}
	cfg, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config %s: %w", path, err)
	}
	return cfg, nil
}

func parse(data []byte) (*Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate reports settings that have an unknown value.
func (c *Config) Validate() error {
	switch c.Prompt.Context {
	case "", PromptName, PromptAlias:
		return nil
	}
	return fmt.Errorf("unknown prompt.context value %q (use %q or %q)", c.Prompt.Context, PromptName, PromptAlias)
}

// Resolve returns the context that name refers to. A real context name always
// wins over an alias. A name that is neither is returned unchanged, so that the
// caller's own "not found" error applies.
func (c *Config) Resolve(name string, contexts []string) (string, error) {
	if contains(contexts, name) {
		return name, nil
	}
	target, ok := c.Aliases[name]
	if !ok {
		return name, nil
	}
	if !contains(contexts, target) {
		return "", fmt.Errorf("alias %q points to context %q, which does not exist", name, target)
	}
	return target, nil
}

// For returns the usable aliases of a context, shortest first and then in
// alphabetical order. Aliases hidden by a real context name are left out:
// showing one would name a different cluster.
func (c *Config) For(context string, contexts []string) []string {
	var names []string
	for name, target := range c.Aliases {
		if target == context && name != "" && !contains(contexts, name) {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) < len(names[j])
		}
		return names[i] < names[j]
	})
	return names
}

// Label returns the text that the prompt shows for a context.
func (c *Config) Label(context string, contexts []string) string {
	if c.Prompt.Context == PromptAlias {
		if names := c.For(context, contexts); len(names) > 0 {
			return names[0]
		}
	}
	return context
}

// Names returns all alias names in alphabetical order.
func (c *Config) Names() []string {
	names := make([]string, 0, len(c.Aliases))
	for name := range c.Aliases {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ValidateName reports whether name can be used for a new alias.
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("alias name is empty")
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("alias name %q must not start with \"-\"", name)
	}
	for _, r := range name {
		if unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return fmt.Errorf("alias name %q must not contain spaces or control characters", name)
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
