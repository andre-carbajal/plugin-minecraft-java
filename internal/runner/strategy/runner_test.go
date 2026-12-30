package strategy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGetRunnerAndFilterJVMArgs(t *testing.T) {
	if _, ok := GetRunner("forge").(*ForgeRunner); !ok {
		t.Fatal("expected ForgeRunner for forge")
	}
	if _, ok := GetRunner("neoforge").(*ForgeRunner); !ok {
		t.Fatal("expected ForgeRunner for neoforge")
	}
	if _, ok := GetRunner("calcite").(*CalciteRunner); !ok {
		t.Fatal("expected CalciteRunner for calcite")
	}
	if _, ok := GetRunner("paper").(*VanillaRunner); !ok {
		t.Fatal("expected VanillaRunner for paper")
	}
	if _, ok := GetRunner("unknown").(*VanillaRunner); !ok {
		t.Fatal("expected VanillaRunner default")
	}

	if got := FilterJVMArgs("   "); got != nil {
		t.Fatalf("expected nil for empty args, got %#v", got)
	}
	args := FilterJVMArgs(`-XX:+UseG1GC "-javaagent:/tmp/my agent.jar" -JAVAAGENT:x.jar -Xbootclasspath/a:x -agentpath:x -agentlib:jdwp -Djava.library.path=/tmp -XX:OnOutOfMemoryError=calc -XX:OnError=calc -Dmsg="hello world"`)
	if len(args) != 2 || args[0] != "-XX:+UseG1GC" || args[1] != "-Dmsg=hello world" {
		t.Fatalf("unexpected filtered args: %#v", args)
	}
}

func TestVanillaRunnerBuildCommand(t *testing.T) {
	dir := t.TempDir()
	runner := &VanillaRunner{}
	if _, err := runner.BuildCommand("/usr/bin/java", dir, 2048, ""); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing server jar error, got %v", err)
	}
	jar := filepath.Join(dir, "server.jar")
	if err := os.WriteFile(jar, []byte("jar"), 0644); err != nil {
		t.Fatal(err)
	}
	cmd, err := runner.BuildCommand("/usr/bin/java", dir, 4096, "-XX:+UseG1GC -javaagent:evil.jar")
	if err != nil {
		t.Fatalf("BuildCommand failed: %v", err)
	}
	if cmd.Dir != dir || strings.Join(cmd.Args, " ") != "/usr/bin/java -Xmx4096M -Xms512M -XX:+UseG1GC -jar server.jar nogui" {
		t.Fatalf("unexpected command: dir=%q args=%#v", cmd.Dir, cmd.Args)
	}
}

func TestForgeRunnerBuildCommandAndErrorPropagation(t *testing.T) {
	dir := t.TempDir()
	runner := &ForgeRunner{}
	if _, err := runner.BuildCommand("/usr/bin/java", dir, 2048, ""); err == nil || !strings.Contains(err.Error(), "libraries directory not found") {
		t.Fatalf("expected missing libraries dir error, got %v", err)
	}

	libs := filepath.Join(dir, "libraries")
	if err := os.MkdirAll(libs, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.BuildCommand("/usr/bin/java", dir, 2048, ""); err == nil || !strings.Contains(err.Error(), "args file") {
		t.Fatalf("expected missing args file error, got %v", err)
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		restricted := filepath.Join(libs, "restricted")
		if err := os.MkdirAll(restricted, 0000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(restricted, 0755) })
		_, err := runner.BuildCommand("/usr/bin/java", dir, 2048, "")
		if err == nil || !strings.Contains(err.Error(), "error scanning libraries directory") {
			t.Fatalf("expected WalkDir scan error to be surfaced instead of not-found, got %v", err)
		}
		_ = os.RemoveAll(restricted)
	}

	targetFile := "unix_args.txt"
	if runtime.GOOS == "windows" {
		targetFile = "win_args.txt"
	}
	argsPath := filepath.Join(libs, "net", "minecraftforge", targetFile)
	if err := os.MkdirAll(filepath.Dir(argsPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(argsPath, []byte("-p libs"), 0644); err != nil {
		t.Fatal(err)
	}
	userArgs := filepath.Join(dir, "user_jvm_args.txt")
	if err := os.WriteFile(userArgs, []byte("-Xms1G"), 0644); err != nil {
		t.Fatal(err)
	}

	cmd, err := runner.BuildCommand("/usr/bin/java", dir, 3072, "-XX:+UseZGC -javaagent:bad.jar")
	if err != nil {
		t.Fatalf("ForgeRunner BuildCommand failed: %v", err)
	}
	want := []string{"/usr/bin/java", "-Xmx3072M", "-Xms512M", "@" + userArgs, "-XX:+UseZGC", "@" + argsPath, "nogui"}
	if strings.Join(cmd.Args, "|") != strings.Join(want, "|") {
		t.Fatalf("unexpected forge args: got %#v, want %#v", cmd.Args, want)
	}
}
