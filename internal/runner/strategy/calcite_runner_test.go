package strategy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalciteRunnerBuildCommand(t *testing.T) {
	dir := t.TempDir()
	runner := &CalciteRunner{OS: "linux"}
	if _, err := runner.BuildCommand("", dir, 2048, ""); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing binary error, got %v", err)
	}

	exe := filepath.Join(dir, "calcite")
	if err := os.WriteFile(exe, []byte("bin"), 0755); err != nil {
		t.Fatal(err)
	}
	cmd, err := runner.BuildCommand("/ignored/java", dir, 4096, "-Xmx4G")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != exe || cmd.Dir != dir {
		t.Fatalf("unexpected command path/dir: path=%q dir=%q", cmd.Path, cmd.Dir)
	}
	if len(cmd.Args) != 2 || cmd.Args[1] != "--nogui" {
		t.Fatalf("unexpected args: %#v", cmd.Args)
	}

	winRunner := &CalciteRunner{OS: "windows"}
	winExe := filepath.Join(dir, "calcite.exe")
	if err := os.WriteFile(winExe, []byte("pe"), 0644); err != nil {
		t.Fatal(err)
	}
	winCmd, err := winRunner.BuildCommand("", dir, 2048, "")
	if err != nil {
		t.Fatal(err)
	}
	if winCmd.Path != winExe {
		t.Fatalf("expected %q, got %q", winExe, winCmd.Path)
	}
}
