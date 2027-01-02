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

const sessionKubeconfig = `apiVersion: v1
kind: Config
current-context: a
clusters:
- name: c
  cluster: {server: "https://127.0.0.1:1"}
contexts:
- name: a
  context: {cluster: c, user: u}
- name: b
  context: {cluster: c, user: u}
users:
- name: u
  user: {token: t}
`

// Each parent script activates a session, switches context in the same shell,
// then lets a child shell switch twice. It reports whether the directories it
// was using before each step still exist. @INIT@ and @CHILD@ are substituted.
const (
	posixChild = `@INIT@
yaks ctx a && yaks ctx b
`
	posixParent = `@INIT@
report() { if [ -e "$2" ]; then echo "$1=kept"; else echo "$1=gone"; fi; }
eval "$(command yaks activate --shell-eval @SHELL@)"
old="$KUBECONFIG"
yaks ctx b
report own-switch "$old"
"$TEST_SHELL" "@CHILD@"
report child-switch "$KUBECONFIG"
( yaks ctx a && yaks ctx b )
report subshell-switch "$KUBECONFIG"
yaks ctx a | cat
report pipeline-switch "$KUBECONFIG"
`
	fishChild = `@INIT@
yaks ctx a; and yaks ctx b
`
	fishParent = `@INIT@
function report; if test -e $argv[2]; echo $argv[1]=kept; else; echo $argv[1]=gone; end; end
command yaks activate --shell-eval fish | source
set old $KUBECONFIG
yaks ctx b
report own-switch $old
$TEST_SHELL "@CHILD@"
report child-switch $KUBECONFIG
`
	psChild = `@INIT@
yaks ctx a
yaks ctx b
`
	psParent = `@INIT@
function report($name, $path) { if (Test-Path $path) { "$name=kept" } else { "$name=gone" } }
& (Get-Command yaks -CommandType Application | Select-Object -First 1) activate --shell-eval powershell | Out-String | Invoke-Expression
$old = $env:KUBECONFIG
yaks ctx b
report own-switch $old
& $env:TEST_SHELL @PSARGS@ "@CHILD@"
report child-switch $env:KUBECONFIG
`
)

// TestSessionTmpDirOwnership runs the generated integration scripts in every
// shell installed on this machine.
func TestSessionTmpDirOwnership(t *testing.T) {
	binDir := filepath.Dir(buildYaks(t))

	moduleDir := t.TempDir()
	writeFile(t, filepath.Join(moduleDir, "YaksInit.psd1"), prompt.PowerShellModuleManifest())
	writeFile(t, filepath.Join(moduleDir, "YaksInit.psm1"), prompt.PowerShellModuleScript())

	psArgs := []string{"-NoProfile", "-File"}
	if runtime.GOOS == "windows" {
		psArgs = []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File"}
	}
	psInline := prompt.ShellInit("powershell")
	psModule := `Import-Module "` + filepath.Join(moduleDir, "YaksInit.psd1") + `"`

	base := []string{"own-switch=gone", "child-switch=kept"}
	posix := append(append([]string{}, base...), "subshell-switch=kept", "pipeline-switch=kept")

	tests := []struct {
		name, shell, ext, init, parent, child string
		args, want                            []string
	}{
		{"bash", "bash", ".sh", prompt.ShellInit("bash"), posixParent, posixChild, nil, posix},
		{"zsh", "zsh", ".sh", prompt.ShellInit("zsh"), posixParent, posixChild, nil, posix},
		{"fish", "fish", ".fish", prompt.ShellInit("fish"), fishParent, fishChild, nil, base},
		{"pwsh", "pwsh", ".ps1", psInline, psParent, psChild, psArgs, base},
		{"pwsh-module", "pwsh", ".ps1", psModule, psParent, psChild, psArgs, base},
		{"powershell", "powershell", ".ps1", psInline, psParent, psChild, psArgs, base},
		{"powershell-module", "powershell", ".ps1", psModule, psParent, psChild, psArgs, base},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shellPath, err := exec.LookPath(tt.shell)
			if err != nil {
				t.Skipf("%s not installed", tt.shell)
			}
			if tt.shell == "bash" && isWSLLauncher(shellPath) {
				t.Skip("bash is the WSL launcher, which cannot run the Windows test binary setup")
			}

			dir := t.TempDir()
			sessions := filepath.Join(dir, "tmp")
			if err := os.Mkdir(sessions, 0700); err != nil {
				t.Fatal(err)
			}
			kubeconfigPath := filepath.Join(dir, "kubeconfig")
			writeFile(t, kubeconfigPath, sessionKubeconfig)

			// Forward slashes work in every shell, including Git Bash.
			child := filepath.ToSlash(filepath.Join(dir, "child"+tt.ext))
			parent := filepath.Join(dir, "parent"+tt.ext)
			r := strings.NewReplacer("@INIT@", tt.init, "@CHILD@", child, "@SHELL@", tt.shell,
				"@PSARGS@", strings.Join(psArgs, " "))
			writeFile(t, child, r.Replace(tt.child))
			writeFile(t, parent, r.Replace(tt.parent))

			c := exec.Command(shellPath, append(append([]string{}, tt.args...), parent)...)
			for _, e := range os.Environ() {
				if !strings.HasPrefix(e, "YAKS_") {
					c.Env = append(c.Env, e)
				}
			}
			c.Env = append(c.Env,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"KUBECONFIG="+kubeconfigPath,
				"YAKS_CONFIG="+filepath.Join(dir, "no-hooks.yaml"),
				"YAKS_SILENT=1",
				"TEST_SHELL="+shellPath,
				"TMPDIR="+sessions, "TMP="+sessions, "TEMP="+sessions,
			)
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			for _, want := range tt.want {
				if !strings.Contains(string(out), want) {
					t.Errorf("missing %q in output:\n%s", want, out)
				}
			}
		})
	}
}

// buildYaks builds the yaks binary and returns its path.
func buildYaks(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "yaks")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func isWSLLauncher(path string) bool {
	p := strings.ToLower(path)
	return runtime.GOOS == "windows" &&
		(strings.Contains(p, `\system32\`) || strings.Contains(p, `\windowsapps\`))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
