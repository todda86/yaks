package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/todda86/yaks/pkg/alias"
	"github.com/todda86/yaks/pkg/prompt"
)

func TestContextItems(t *testing.T) {
	aliases := &alias.Config{Aliases: map[string]string{"x": "a", "yy": "a"}}
	items, byItem := contextItems(aliases, []string{"a", "b"}, "a")
	if want := []string{"a [x, yy] (current)", "b"}; !reflect.DeepEqual(items, want) {
		t.Errorf("items = %q, want %q", items, want)
	}
	if byItem[items[0]] != "a" || byItem[items[1]] != "b" {
		t.Errorf("byItem = %v", byItem)
	}
}

func TestDescribeContext(t *testing.T) {
	aliases := &alias.Config{Aliases: map[string]string{"x": "a", "yy": "a"}}
	for _, tt := range []struct{ typed, context, want string }{
		{"", "a", "x → a"}, {"yy", "a", "yy → a"}, {"b", "b", "b"},
	} {
		if got := describeContext(aliases, tt.typed, tt.context, []string{"a", "b"}); got != tt.want {
			t.Errorf("describeContext(%q, %q) = %q, want %q", tt.typed, tt.context, got, tt.want)
		}
	}
}

// aliasEnv returns a runner for the yaks binary with its own kubeconfig and
// config file, and the path of that config file.
func aliasEnv(t *testing.T, bin string) (run func(args ...string) (string, error), configPath string) {
	dir := t.TempDir()
	kubeconfigPath := filepath.Join(dir, "kubeconfig")
	writeFile(t, kubeconfigPath, sessionKubeconfig)
	configPath = filepath.Join(dir, "config.yaml")
	return func(args ...string) (string, error) {
		c := exec.Command(bin, args...)
		c.Env = append(envWithoutYaks(), "KUBECONFIG="+kubeconfigPath, "YAKS_CONFIG="+configPath)
		out, err := c.CombinedOutput()
		return string(out), err
	}, configPath
}

func envWithoutYaks() []string {
	var env []string
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "YAKS_") {
			env = append(env, e)
		}
	}
	return env
}

func TestAliasCommand(t *testing.T) {
	bin := buildYaks(t)
	run, configPath := aliasEnv(t, bin)

	steps := []struct {
		args string
		ok   bool
		want string
	}{
		{"alias", true, "No aliases yet"},
		{"alias first a", true, "first → a"},
		{"alias first b", true, "first → b (was a)"},
		{"alias second first", true, "second → b"}, // stores the full name
		{"alias first", true, "b"},
		{"alias nope", false, `alias "nope" not found`},
		{"alias x missing", false, `context "missing" not found`},
		{"alias a b", false, "already the name of a context"},
		{"alias", true, "second  b"},
		{"list contexts", true, "first, second"},
		{"ctx second --shell-eval bash", true, "YAKS_CONTEXT='b'"},
		{"ctx second --shell-eval bash", true, "second → b"},
		{"ctx second --shell-eval bash", true, "YAKS_CONTEXT_LABEL='b'"},
		{"activate --shell-eval bash", true, "YAKS_CONTEXT_LABEL='a'"},
		{"exec first -- " + filepath.ToSlash(bin) + " info", true, "> b"},
		{"__complete ctx ", true, "second\tb"},
		{"__complete exec ", true, "second\tb"},
		{"__complete alias ", true, "first\tb"},
		{"alias -d first", true, "Removed alias first"},
		{"alias -d first", false, "not found"},
		{"ctx first --shell-eval bash", false, `context "first" not found`},
		{"alias --delete", false, "exactly one"},
	}
	for _, s := range steps {
		out, err := run(strings.Split(s.args, " ")...)
		if (err == nil) != s.ok || !strings.Contains(out, s.want) {
			t.Errorf("yaks %s: err = %v, want %q in output:\n%s", s.args, err, s.want, out)
		}
	}

	// A broken config file must not stop a switch to a real context
	writeFile(t, configPath, "aliases: [\n")
	out, err := run("ctx", "b", "--shell-eval", "bash")
	if err != nil || !strings.Contains(out, "aliases are unavailable") || !strings.Contains(out, "YAKS_CONTEXT_LABEL='b'") {
		t.Errorf("broken config: err = %v, output:\n%s", err, out)
	}
}

// TestAliasInPrompt switches between contexts with and without an alias in
// every shell installed on this machine, and renders the real prompt. The alias
// contains shell syntax, which must be shown literally.
func TestAliasInPrompt(t *testing.T) {
	const name = "x$(echo RAN >&2)%n"
	const posix = `PS1='> '
@INIT@
yaks ctx @ALIAS@
@SHOW@
yaks ctx b
@SHOW@
yaks ctx a
unset YAKS_CONTEXT_LABEL
@SHOW@
`
	const ps = `@INIT@
yaks ctx @ALIAS@
"P:$(prompt)"
yaks ctx b
"P:$(prompt)"
yaks ctx a
$env:YAKS_CONTEXT_LABEL = $null
"P:$(prompt)"
`
	const fish = `function fish_prompt; echo '> '; end
@INIT@
yaks ctx @ALIAS@
echo P:(fish_prompt)
yaks ctx b
echo P:(fish_prompt)
yaks ctx a
set -e YAKS_CONTEXT_LABEL
echo P:(fish_prompt)
`
	bin := buildYaks(t)
	moduleDir := t.TempDir()
	writeFile(t, filepath.Join(moduleDir, "YaksInit.psd1"), prompt.PowerShellModuleManifest())
	writeFile(t, filepath.Join(moduleDir, "YaksInit.psm1"), prompt.PowerShellModuleScript())
	psInline := prompt.ShellInit("powershell")
	psModule := `Import-Module "` + filepath.Join(moduleDir, "YaksInit.psd1") + `"`
	const zshShow = `__yaks_update_prompt; print -P -- "P:$PROMPT"`

	tests := []struct{ name, shell, ext, init, script, show string }{
		{"bash", "bash", ".sh", prompt.ShellInit("bash"), posix, `__yaks_prompt_command; printf 'P:%s\n' "${PS1@P}"`},
		{"zsh", "zsh", ".sh", prompt.ShellInit("zsh"), posix, zshShow},
		{"zsh-prompt-subst", "zsh", ".sh", "setopt prompt_subst\n" + prompt.ShellInit("zsh"), posix, zshShow},
		{"fish", "fish", ".fish", prompt.ShellInit("fish"), fish, ""},
		{"pwsh", "pwsh", ".ps1", psInline, ps, ""},
		{"pwsh-module", "pwsh", ".ps1", psModule, ps, ""},
		{"powershell", "powershell", ".ps1", psInline, ps, ""},
		{"powershell-module", "powershell", ".ps1", psModule, ps, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			shellPath, err := exec.LookPath(tt.shell)
			if err != nil {
				t.Skipf("%s not installed", tt.shell)
			}
			if tt.shell == "bash" && isWSLLauncher(shellPath) {
				t.Skip("bash is the WSL launcher")
			}
			if tt.shell == "bash" && exec.Command(shellPath, "-c", `x=; : "${x@P}"`).Run() != nil {
				t.Skip("bash is too old to render a prompt in a script")
			}

			dir := t.TempDir()
			kubeconfigPath := filepath.Join(dir, "kubeconfig")
			writeFile(t, kubeconfigPath, sessionKubeconfig)
			configPath := filepath.Join(dir, "config.yaml")
			writeFile(t, configPath, "prompt:\n  context: alias\naliases:\n  '"+name+"': a\n")
			script := filepath.Join(dir, "test"+tt.ext)
			writeFile(t, script, strings.NewReplacer("@INIT@", tt.init, "@SHOW@", tt.show, "@ALIAS@", "'"+name+"'").Replace(tt.script))

			var args []string
			if tt.ext == ".ps1" {
				args = []string{"-NoProfile"}
				if runtime.GOOS == "windows" {
					args = append(args, "-ExecutionPolicy", "Bypass")
				}
				args = append(args, "-File")
			}
			c := exec.Command(shellPath, append(args, script)...)
			c.Env = append(envWithoutYaks(),
				"PATH="+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"),
				"KUBECONFIG="+kubeconfigPath, "YAKS_CONFIG="+configPath, "YAKS_SILENT=1",
				"TMPDIR="+dir, "TMP="+dir, "TEMP="+dir)
			raw, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, raw)
			}

			var prompts []string
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "P:") {
					prompts = append(prompts, line)
				}
			}
			if len(prompts) != 3 {
				t.Fatalf("got %d prompts, want 3:\n%s", len(prompts), raw)
			}
			// The label is followed by a colour reset or the separator
			for i, want := range []string{name, "b", "a"} {
				before, _, _ := strings.Cut(prompts[i], "default")
				before, _, _ = strings.Cut(before, "|")
				if !strings.Contains(before, "m"+want) || (i > 0 && strings.Contains(before, name)) {
					t.Errorf("prompt %d = %q, want context %q", i+1, prompts[i], want)
				}
			}
			if strings.Contains(string(raw), "\nRAN") || strings.HasPrefix(string(raw), "RAN") {
				t.Errorf("the alias was executed:\n%s", raw)
			}
		})
	}
}
