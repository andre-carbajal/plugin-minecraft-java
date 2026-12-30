package loader

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

func installerCommand(ctx context.Context, javaPath, destDir string) (*exec.Cmd, error) {
	javaPath = strings.TrimSpace(javaPath)
	if javaPath == "" || !filepath.IsAbs(javaPath) {
		return nil, fmt.Errorf("an absolute Java path is required to run the installer")
	}

	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, javaPath, "-jar", installerJarFilename, "--installServer")
	cmd.Dir = destDir
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd, nil
}
