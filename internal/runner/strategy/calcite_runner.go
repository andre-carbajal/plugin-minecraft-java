package strategy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// CalciteRunner launches the native Calcite binary without a JVM.
type CalciteRunner struct {
	OS string
}

func (r *CalciteRunner) binaryName() string {
	goos := r.OS
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos == "windows" {
		return "calcite.exe"
	}
	return "calcite"
}

func (r *CalciteRunner) BuildCommand(_ string, absServerDir string, _ int, _ string) (*exec.Cmd, error) {
	exePath := filepath.Join(absServerDir, r.binaryName())
	info, err := os.Stat(exePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("calcite executable not found at %s", exePath)
		}
		return nil, fmt.Errorf("error accessing %s: %w", exePath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("calcite executable path is a directory: %s", exePath)
	}

	cmd := exec.Command(exePath, "--nogui")
	cmd.Dir = absServerDir
	return cmd, nil
}
