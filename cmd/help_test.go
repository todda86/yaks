package cmd

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestHelpIsNotEvaluated checks that help requested through a shell wrapper,
// which adds --shell-eval and evals stdout, leaves stdout empty.
func TestHelpIsNotEvaluated(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "yaks")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	tests := []struct {
		args   string
		stdout bool
	}{
		{"ctx --shell-eval bash --help", false},
		{"ctx --shell-eval bash -h", false},
		{"ns --shell-eval powershell --help", false},
		{"activate --shell-eval fish --help", false},
		{"ctx --help", true},
		{"help ctx", true},
		{"--help", true},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			c := exec.Command(bin, strings.Fields(tt.args)...)
			c.Stdout, c.Stderr = &stdout, &stderr
			if err := c.Run(); err != nil {
				t.Fatalf("%v\n%s", err, stderr.String())
			}
			help, other := &stderr, &stdout
			if tt.stdout {
				help, other = &stdout, &stderr
			}
			if !strings.Contains(help.String(), "Usage:") {
				t.Errorf("help not on the expected stream\nstdout: %s\nstderr: %s", stdout.String(), stderr.String())
			}
			if other.Len() != 0 {
				t.Errorf("unexpected output on the other stream: %s", other.String())
			}
		})
	}
}
