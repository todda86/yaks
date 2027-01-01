package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/todda86/yaks/pkg/prompt"
)

// TestPromptSurvivesReload sources the init script three times, as happens when
// a profile is reloaded, and checks that the prefix appears exactly once. It
// then replaces the prompt and checks that the new one is picked up.
func TestPromptSurvivesReload(t *testing.T) {
	const posix = `
%INIT%
PS1='first> '
%INIT%
%HOOK%
%INIT%
%HOOK%
%INIT%
%HOOK%
echo "1:$PS1"
PS1='second> '
%INIT%
%HOOK%
echo "2:$PS1"
echo "hooks:%HOOKS%"
`
	const ps = `
function prompt { 'first> ' }
%INIT%
$null = prompt
%INIT%
%INIT%
"1:$(prompt)"
function prompt { 'second> ' }
%INIT%
"2:$(prompt)"
`
	tests := []struct {
		shell, ext, script, hook, hooks string
	}{
		{"bash", ".sh", posix, "__yaks_prompt_command", "$PROMPT_COMMAND"},
		{"zsh", ".sh", posix, "__yaks_update_prompt", "$precmd_functions"},
		{"pwsh", ".ps1", ps, "", ""},
		{"powershell", ".ps1", ps, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.shell, func(t *testing.T) {
			shellPath, err := exec.LookPath(tt.shell)
			if err != nil {
				t.Skipf("%s not installed", tt.shell)
			}
			if tt.shell == "bash" && isWSLLauncher(shellPath) {
				t.Skip("bash is the WSL launcher")
			}

			initName := tt.shell
			var args []string
			if tt.ext == ".ps1" {
				initName = "powershell"
				args = []string{"-NoProfile"}
				if runtime.GOOS == "windows" {
					args = append(args, "-ExecutionPolicy", "Bypass")
				}
				args = append(args, "-File")
			}
			script := filepath.Join(t.TempDir(), "test"+tt.ext)
			writeFile(t, script, strings.NewReplacer(
				"%INIT%", prompt.ShellInit(initName), "%HOOK%", tt.hook, "%HOOKS%", tt.hooks,
			).Replace(tt.script))

			c := exec.Command(shellPath, append(args, script)...)
			for _, e := range os.Environ() {
				if !strings.HasPrefix(e, "YAKS_") && !strings.HasPrefix(e, "PROMPT_COMMAND=") {
					c.Env = append(c.Env, e)
				}
			}
			c.Env = append(c.Env, "YAKS_ACTIVE=1", "YAKS_CONTEXT=myctx", "YAKS_NAMESPACE=myns")
			raw, err := c.CombinedOutput()
			out := string(raw)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}

			for i, text := range []string{"first> ", "second> "} {
				line := lineWithPrefix(out, string(rune('1'+i))+":")
				// Each prefix has one "|". The names may not be expanded yet in bash.
				if strings.Count(line, "|") != 1 || !strings.HasSuffix(line, text) {
					t.Errorf("prompt %d = %q, want one prefix followed by %q", i+1, line, text)
				}
			}
			if tt.hook != "" && strings.Count(lineWithPrefix(out, "hooks:"), tt.hook) != 1 {
				t.Errorf("prompt hook not registered exactly once:\n%s", out)
			}
		})
	}
}

func lineWithPrefix(out, prefix string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimRight(line, "\r")
		}
	}
	return ""
}
