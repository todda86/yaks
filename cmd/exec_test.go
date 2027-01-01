package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/todda86/yaks/pkg/prompt"
)

func TestParseExecArgs(t *testing.T) {
	tests := []struct {
		line      string
		namespace string
		command   string
	}{
		{"dev -- kubectl get pods", "", "kubectl get pods"},
		{"dev web -- kubectl get pods", "web", "kubectl get pods"},
		{"dev -n web -- kubectl get pods", "web", "kubectl get pods"},
		{"dev --namespace web -- kubectl", "web", "kubectl"},
		{"dev --namespace=web -- kubectl", "web", "kubectl"},
		{"dev -nweb -- kubectl", "web", "kubectl"},
		{"dev web kubectl get pods", "web", "kubectl get pods"},
		{"dev -n web kubectl get pods", "web", "kubectl get pods"},
		{"dev positional -n web -- kubectl", "web", "kubectl"},
		{"dev -n web positional -- kubectl", "web", "kubectl"},
		// Flags and dashes after the command belong to the command.
		{"dev web -- kubectl get pods -n other", "web", "kubectl get pods -n other"},
		{"dev web kubectl get pods -n other", "web", "kubectl get pods -n other"},
		{"dev web -- kubectl exec pod -- sh", "web", "kubectl exec pod -- sh"},
		{"dev web kubectl exec pod -- sh", "web", "kubectl exec pod -- sh"},
		{"dev -- kubectl --help", "", "kubectl --help"},
		{"dev web", "web", ""},
		{"dev web --", "web", ""},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			got := parseExecArgs(strings.Fields(tt.line))
			if got.context != "dev" || got.namespace != tt.namespace {
				t.Errorf("context %q namespace %q, want dev %q", got.context, got.namespace, tt.namespace)
			}
			if want := strings.Fields(tt.command); len(got.command)+len(want) > 0 && !reflect.DeepEqual(got.command, want) {
				t.Errorf("command = %q, want %q", got.command, want)
			}
		})
	}
	if !parseExecArgs([]string{"dev", "--help"}).help {
		t.Error("--help after the context should show help")
	}
}

// TestExecThroughPowerShellWrapper checks that "--" survives the PowerShell
// wrapper function, which would otherwise never see it.
func TestExecThroughPowerShellWrapper(t *testing.T) {
	dir := t.TempDir()
	// A stand-in yaks binary that prints the arguments it receives.
	src := filepath.Join(dir, "src", "main.go")
	if err := os.MkdirAll(filepath.Dir(src), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, src, "package main\nimport (\"fmt\"; \"os\"; \"strings\")\nfunc main() { fmt.Println(\"got:\" + strings.Join(os.Args[1:], \"|\")) }\n")
	bin := filepath.Join(dir, "yaks")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	writeFile(t, filepath.Join(dir, "YaksInit.psd1"), prompt.PowerShellModuleManifest())
	writeFile(t, filepath.Join(dir, "YaksInit.psm1"), prompt.PowerShellModuleScript())

	calls := `
yaks exec dev -- kubectl get pods -n other
$x = 1; yaks exec dev web -- kubectl exec pod -- sh
  yaks exec dev -n web -- kubectl
yaks exec dev ` + "`" + `
    -- kubectl
yaks exec dev '--' kubectl
yaks exec dev web kubectl
$rest = 'kubectl', 'get'; yaks exec dev -- @rest
Invoke-Expression 'yaks exec dev -- iex'
yaks list contexts
`
	want := []string{
		"got:exec|dev|--|kubectl|get|pods|-n|other",
		"got:exec|dev|web|--|kubectl|exec|pod|--|sh",
		"got:exec|dev|-n|web|--|kubectl",
		"got:exec|dev|--|kubectl",
		"got:exec|dev|--|kubectl",
		"got:exec|dev|web|kubectl",
		"got:exec|dev|--|kubectl|get",
		"got:exec|dev|--|iex",
		"got:list|contexts",
	}

	inits := map[string]string{
		"inline": prompt.ShellInit("powershell"),
		"module": `Import-Module "` + filepath.Join(dir, "YaksInit.psd1") + `"`,
	}
	for _, shellName := range []string{"pwsh", "powershell"} {
		for mode, init := range inits {
			t.Run(shellName+"-"+mode, func(t *testing.T) {
				shellPath, err := exec.LookPath(shellName)
				if err != nil {
					t.Skipf("%s not installed", shellName)
				}
				script := filepath.Join(t.TempDir(), "test.ps1")
				writeFile(t, script, init+"\n"+calls)
				args := []string{"-NoProfile"}
				if runtime.GOOS == "windows" {
					args = append(args, "-ExecutionPolicy", "Bypass")
				}
				c := exec.Command(shellPath, append(args, "-File", script)...)
				c.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
				out, err := c.CombinedOutput()
				if err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
				got := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r\n", "\n")), "\n")
				if !reflect.DeepEqual(got, want) {
					t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
			})
		}
	}
}
