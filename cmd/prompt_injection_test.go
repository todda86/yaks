package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/todda86/yaks/pkg/prompt"
)

// TestPromptDoesNotExecuteNames renders the prompt with context and namespace
// names that contain shell syntax. They must be shown literally.
func TestPromptDoesNotExecuteNames(t *testing.T) {
	const (
		context   = "a$(echo RAN >&2)`echo RAN >&2`%n"
		namespace = "b$(echo RAN >&2)%d"
	)
	tests := []struct {
		name, shell, setup, render string
	}{
		{"bash", "bash", "", `__yaks_prompt_command; printf '%s\n' "${PS1@P}"`},
		{"zsh", "zsh", "", `__yaks_update_prompt; print -P -- "$PROMPT"`},
		{"zsh-prompt-subst", "zsh", "setopt prompt_subst", `__yaks_update_prompt; print -P -- "$PROMPT"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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

			script := filepath.Join(t.TempDir(), "test.sh")
			writeFile(t, script, strings.Join([]string{"PS1='> '", tt.setup, prompt.ShellInit(tt.shell), tt.render}, "\n"))
			c := exec.Command(shellPath, script)
			for _, e := range os.Environ() {
				if !strings.HasPrefix(e, "YAKS_") {
					c.Env = append(c.Env, e)
				}
			}
			c.Env = append(c.Env, "YAKS_ACTIVE=1", "YAKS_CONTEXT="+context, "YAKS_NAMESPACE="+namespace)
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			for _, name := range []string{context, namespace} {
				if !strings.Contains(string(out), name) {
					t.Errorf("prompt does not show %q literally:\n%s", name, out)
				}
			}
			if strings.HasPrefix(string(out), "RAN") || strings.Contains(string(out), "\nRAN") {
				t.Errorf("a name was executed:\n%s", out)
			}
		})
	}
}
