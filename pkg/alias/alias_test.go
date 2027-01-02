package alias

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var contexts = []string{"prod-long-name", "dev-long-name", "staging"}

func TestResolve(t *testing.T) {
	c := &Config{Aliases: map[string]string{
		"p":       "prod-long-name",
		"staging": "prod-long-name", // hidden by the real context
		"gone":    "deleted",
		"chain":   "p",
	}}
	tests := []struct{ name, want, err string }{
		{"p", "prod-long-name", ""},
		{"staging", "staging", ""},
		{"dev-long-name", "dev-long-name", ""},
		{"unknown", "unknown", ""},
		{"gone", "", `alias "gone" points to context "deleted"`},
		{"chain", "", `alias "chain" points to context "p"`},
	}
	for _, tt := range tests {
		got, err := c.Resolve(tt.name, contexts)
		if tt.err == "" && (err != nil || got != tt.want) {
			t.Errorf("Resolve(%q) = %q, %v, want %q", tt.name, got, err, tt.want)
		}
		if tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
			t.Errorf("Resolve(%q) error = %v, want %q", tt.name, err, tt.err)
		}
	}
}

func TestLabel(t *testing.T) {
	c := &Config{Aliases: map[string]string{
		"prod": "prod-long-name", "pz": "prod-long-name", "pa": "prod-long-name",
		"staging": "dev-long-name", // must never be shown while on dev
	}}
	if got := c.Label("prod-long-name", contexts); got != "prod-long-name" {
		t.Errorf("default label = %q, want the full name", got)
	}
	c.Prompt.Context = PromptAlias
	for context, want := range map[string]string{
		"prod-long-name": "pa", "dev-long-name": "dev-long-name", "staging": "staging",
	} {
		if got := c.Label(context, contexts); got != want {
			t.Errorf("Label(%q) = %q, want %q", context, got, want)
		}
	}
}

func TestLoadFrom(t *testing.T) {
	dir := t.TempDir()
	if c, err := LoadFrom(filepath.Join(dir, "missing")); err != nil || len(c.Aliases) != 0 {
		t.Errorf("missing file = %v, %v", c, err)
	}
	path := filepath.Join(dir, "config.yaml")
	write(t, path, "aliases:\n  p: prod\n  1: one\nprompt:\n  context: alias\nhooks:\n  pre: []\n")
	c, err := LoadFrom(path)
	if err != nil || c.Validate() != nil || c.Prompt.Context != PromptAlias ||
		!reflect.DeepEqual(c.Aliases, map[string]string{"p": "prod", "1": "one"}) {
		t.Errorf("LoadFrom = %+v, %v", c, err)
	}
	write(t, path, "aliases: [a, b]\n")
	if _, err := LoadFrom(path); err == nil {
		t.Error("a list of aliases should be an error")
	}
	if (&Config{Prompt: PromptConfig{Context: "both"}}).Validate() == nil {
		t.Error("an unknown prompt.context should be an error")
	}
}

func TestValidateName(t *testing.T) {
	for name, ok := range map[string]bool{
		"pay": true, "a:b/c": true, "é": true, "": false, "-d": false, "a b": false, "a\nb": false, "a\x1bb": false,
	} {
		if err := ValidateName(name); (err == nil) != ok {
			t.Errorf("ValidateName(%q) = %v", name, err)
		}
	}
}

func TestEdit(t *testing.T) {
	const hooks = "# my config\nhooks:\n    pre:\n        - name: x   # note\n\n          command: \"echo 'hi'\"\n"
	tests := []struct {
		name, before, alias, target, after string
	}{
		{"new file", "", "p", "prod", "aliases:\n  p: prod\n"},
		{"new section", hooks, "p", "prod", hooks + "\naliases:\n  p: prod\n"},
		{"no final newline", "prompt: {}", "p", "prod", "prompt: {}\n\naliases:\n  p: prod\n"},
		{"add", "aliases:\n    a: one # first\n\n" + hooks, "p", "prod", "aliases:\n    a: one # first\n    p: prod\n\n" + hooks},
		{"replace", "aliases:\n  a: one # keep\n  b: two\n", "a", "new", "aliases:\n  a: new  # keep\n  b: two\n"},
		{"remove", "aliases:\n  a: one\n  # about b\n  b: two\n", "a", "", "aliases:\n  # about b\n  b: two\n"},
		{"remove last", "aliases:\n  a: one\n" + hooks, "a", "", "aliases: {}\n" + hooks},
		{"empty braces", "aliases: {}\n" + hooks, "p", "prod", "aliases:\n  p: prod\n" + hooks},
		{"empty", "aliases: # short names\n" + hooks, "p", "prod", "aliases: # short names\n  p: prod\n" + hooks},
		{"crlf", "aliases:\r\n  a: one\r\n", "p", "prod", "aliases:\r\n  a: one\r\n  p: prod\r\n"},
		{"quoting", "", "on", "a: b #c", "aliases:\n  \"on\": 'a: b #c'\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sub", "config.yaml")
			if tt.before != "" {
				write(t, path, tt.before)
			}
			var err error
			if tt.target == "" {
				_, err = Remove(path, tt.alias)
			} else {
				_, err = Set(path, tt.alias, tt.target)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, path); got != tt.after {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.after)
			}
		})
	}
}

// Layouts that cannot be edited line by line must be refused and left alone.
func TestEditRefusesUnsafeLayouts(t *testing.T) {
	for name, content := range map[string]string{
		"flow aliases":     "aliases: {a: one, b: two}\n",
		"flow root":        "{aliases: {a: one}}\n",
		"multi-line value": "aliases:\n  a: one\n    more\n  b: two\n",
		"two documents":    "hooks: {}\n---\nhooks: {}\n",
		"invalid":          "aliases: [\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			write(t, path, content)
			if _, err := Set(path, "a", "new"); err == nil {
				t.Errorf("Set succeeded:\n%s", read(t, path))
			}
			if got := read(t, path); got != content {
				t.Errorf("file changed to:\n%s", got)
			}
		})
	}
}

func TestRemoveUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := Remove(path, "x"); err == nil {
		t.Error("removing an unknown alias should be an error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a config file was created")
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
