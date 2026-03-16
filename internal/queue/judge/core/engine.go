package judgecore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"gin_gorm_oj/internal/platform/config"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/domain/models"
)

const (
	defaultCompileTimeoutMs = 10000
	defaultMaxOutputBytes   = 1024 * 1024
)

func Judge(submitID string, codeType int, code []byte, problem *models.ProblemBasic) (status int, srcPath string, timeMs int, memoryKB int, err error) {
	lang, err := languageConfig(codeType)
	if err != nil {
		return define.SubmitStatusCompileError, "", 0, 0, nil
	}
	sandboxDir, srcPath, binPath, err := prepareSandbox(submitID, code, lang.SourceFile)
	if err != nil {
		return define.SubmitStatusInternalErr, "", 0, 0, err
	}
	if !getEnvBool("JUDGE_KEEP_FILES", false) {
		defer os.RemoveAll(sandboxDir)
	}
	if strings.EqualFold(getEnv("JUDGE_SANDBOX_MODE", "process"), "docker") {
		status, timeMs, memoryKB := judgeWithDocker(sandboxDir, srcPath, problem, codeType)
		return status, srcPath, timeMs, memoryKB, nil
	}

	runCmd, err := compileSource(sandboxDir, srcPath, binPath, lang)
	if err != nil {
		return define.SubmitStatusCompileError, srcPath, 0, 0, nil
	}

	memoryLimitKB := problem.MaxMemory
	if memoryLimitKB <= 0 {
		memoryLimitKB = getEnvInt("JUDGE_DEFAULT_MEMORY_KB", 65536)
	}
	// Go programs can fail at startup if virtual memory limit is too low.
	// Keep a configurable floor for process-mode ulimit -v.
	minVmemKB := getEnvInt("JUDGE_MIN_VMEM_KB", 262144)
	if memoryLimitKB < minVmemKB {
		memoryLimitKB = minVmemKB
	}
	maxOutputBytes := getEnvInt("JUDGE_MAX_OUTPUT_BYTES", defaultMaxOutputBytes)
	resultStatus := define.SubmitStatusAccepted
	totalTimeMs := 0
	peakMemoryKB := 0
	for _, testCase := range problem.TestCases {
		status, caseTimeMs, caseMemoryKB := runOneCase(sandboxDir, runCmd, testCase.Input, testCase.Output, problem.MaxRuntime, memoryLimitKB, maxOutputBytes)
		totalTimeMs += caseTimeMs
		if caseMemoryKB > peakMemoryKB {
			peakMemoryKB = caseMemoryKB
		}
		if status != define.SubmitStatusAccepted {
			resultStatus = status
			break
		}
	}
	return resultStatus, srcPath, totalTimeMs, peakMemoryKB, nil
}

func judgeWithDocker(workdir, srcPath string, problem *models.ProblemBasic, codeType int) (status int, timeMs int, memoryKB int) {
	if codeType != define.CodeTypeGo {
		return define.SubmitStatusCompileError, 0, 0
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return define.SubmitStatusInternalErr, 0, 0
	}
	image := getEnv("JUDGE_DOCKER_IMAGE", "golang:1.24-alpine")
	absWorkdir, err := filepath.Abs(workdir)
	if err != nil {
		return define.SubmitStatusInternalErr, 0, 0
	}
	memoryLimitMB := problem.MaxMemory / 1024
	if memoryLimitMB < 64 {
		memoryLimitMB = 64
	}
	totalTimeMs := 0
	for _, tc := range problem.TestCases {
		timeoutSec := problem.MaxRuntime / 1000
		if timeoutSec < 1 {
			timeoutSec = 1
		}
		cmd := exec.Command("docker", "run", "--rm",
			"--network", "none",
			"--cpus", "1",
			"--memory", strconv.Itoa(memoryLimitMB)+"m",
			"-v", absWorkdir+":/work",
			"-w", "/work",
			image,
			"sh", "-lc", "timeout "+strconv.Itoa(timeoutSec)+"s go run "+filepath.Base(srcPath),
		)
		cmd.Stdin = strings.NewReader(tc.Input)
		stdout := newLimitedBuffer(getEnvInt("JUDGE_MAX_OUTPUT_BYTES", defaultMaxOutputBytes))
		cmd.Stdout = stdout
		cmd.Stderr = newLimitedBuffer(16 * 1024)
		start := time.Now()
		if err := cmd.Run(); err != nil {
			if strings.Contains(err.Error(), "124") {
				return define.SubmitStatusTimeLimit, totalTimeMs + int(time.Since(start).Milliseconds()), memoryLimitMB * 1024
			}
			return define.SubmitStatusRuntimeError, totalTimeMs + int(time.Since(start).Milliseconds()), memoryLimitMB * 1024
		}
		totalTimeMs += int(time.Since(start).Milliseconds())
		if stdout.overflow {
			return define.SubmitStatusInternalErr, totalTimeMs, memoryLimitMB * 1024
		}
		if strings.TrimSpace(stdout.String()) != strings.TrimSpace(tc.Output) {
			return define.SubmitStatusWrongAnswer, totalTimeMs, memoryLimitMB * 1024
		}
	}
	return define.SubmitStatusAccepted, totalTimeMs, memoryLimitMB * 1024
}

func compileSource(workdir, srcPath, binPath string, lang languageRuntime) ([]string, error) {
	if len(lang.CompileCmd) > 0 {
		timeout := time.Duration(getEnvInt("JUDGE_COMPILE_TIMEOUT_MS", defaultCompileTimeoutMs)) * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		compileArgs := replaceTokens(lang.CompileCmd, srcPath, binPath)
		cmd := exec.CommandContext(ctx, compileArgs[0], compileArgs[1:]...)
		cmd.Dir = workdir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if err := cmd.Run(); err != nil {
			return nil, err
		}
		if ctx.Err() == context.DeadlineExceeded {
			return nil, ctx.Err()
		}
	}
	runCmd := replaceTokens(lang.RunCmd, srcPath, binPath)
	return runCmd, nil
}

func runOneCase(workdir string, runCmd []string, input, expectedOutput string, maxRuntimeMs, memoryLimitKB, maxOutputBytes int) (status int, timeMs int, memoryKB int) {
	if len(runCmd) == 0 {
		return define.SubmitStatusCompileError, 0, 0
	}
	timeout := time.Duration(maxRuntimeMs) * time.Millisecond
	if timeout <= 0 {
		timeout = time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cpuLimitSec := int(math.Ceil(float64(maxRuntimeMs)/1000.0)) + 1
	if cpuLimitSec < 1 {
		cpuLimitSec = 1
	}
	fileBlocks := int(math.Ceil(float64(maxOutputBytes) / 512.0))
	if fileBlocks < 1 {
		fileBlocks = 1
	}
	useVmemLimit := getEnvBool("JUDGE_USE_VMEM_LIMIT", false)
	cmdStr := ""
	if useVmemLimit {
		cmdStr = fmt.Sprintf("ulimit -t %d -v %d -f %d; exec %s", cpuLimitSec, memoryLimitKB, fileBlocks, shellJoin(runCmd))
	} else {
		cmdStr = fmt.Sprintf("ulimit -t %d -f %d; exec %s", cpuLimitSec, fileBlocks, shellJoin(runCmd))
	}
	cmd := exec.CommandContext(ctx, "bash", "-lc", cmdStr)
	cmd.Dir = workdir
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C"}
	cmd.Stdin = strings.NewReader(input)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout := newLimitedBuffer(maxOutputBytes)
	cmd.Stdout = stdout
	cmd.Stderr = newLimitedBuffer(16 * 1024)
	start := time.Now()
	err := cmd.Run()
	elapsedMs := int(time.Since(start).Milliseconds())
	peakMemoryKB := extractMaxRSSKB(cmd.ProcessState)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return define.SubmitStatusTimeLimit, elapsedMs, peakMemoryKB
	}
	if stdout.overflow {
		return define.SubmitStatusInternalErr, elapsedMs, peakMemoryKB
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
				sig := status.Signal()
				if sig == syscall.SIGXCPU {
					return define.SubmitStatusTimeLimit, elapsedMs, peakMemoryKB
				}
				if sig == syscall.SIGKILL || sig == syscall.SIGSEGV || status.ExitStatus() == 137 {
					return define.SubmitStatusMemoryLimit, elapsedMs, peakMemoryKB
				}
			}
		}
		return define.SubmitStatusRuntimeError, elapsedMs, peakMemoryKB
	}
	if strings.TrimSpace(stdout.String()) != strings.TrimSpace(expectedOutput) {
		return define.SubmitStatusWrongAnswer, elapsedMs, peakMemoryKB
	}
	return define.SubmitStatusAccepted, elapsedMs, peakMemoryKB
}

func prepareSandbox(submitID string, code []byte, sourceFile string) (string, string, string, error) {
	base := filepath.Join("code", "sandbox")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", "", "", err
	}
	dir, err := os.MkdirTemp(base, "submit-"+submitID+"-")
	if err != nil {
		return "", "", "", err
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", "", "", err
	}
	srcPath := filepath.Join(absDir, sourceFile)
	binPath := filepath.Join(absDir, "main.bin")
	if err := os.WriteFile(srcPath, code, 0o600); err != nil {
		return "", "", "", err
	}
	return absDir, srcPath, binPath, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func shellJoin(parts []string) string {
	quoted := make([]string, 0, len(parts))
	for _, p := range parts {
		quoted = append(quoted, shellQuote(p))
	}
	return strings.Join(quoted, " ")
}

type languageRuntime struct {
	SourceFile string
	CompileCmd []string
	RunCmd     []string
}

func languageConfig(codeType int) (languageRuntime, error) {
	switch codeType {
	case define.CodeTypeC:
		return languageRuntime{
			SourceFile: "main.c",
			CompileCmd: []string{"gcc", "-O2", "-o", "{BIN}", "{SRC}"},
			RunCmd:     []string{"{BIN}"},
		}, nil
	case define.CodeTypeCpp:
		return languageRuntime{
			SourceFile: "main.cpp",
			CompileCmd: []string{"g++", "-std=c++17", "-O3", "-o", "{BIN}", "{SRC}"},
			RunCmd:     []string{"{BIN}"},
		}, nil
	case define.CodeTypeJava:
		return languageRuntime{
			SourceFile: "Main.java",
			CompileCmd: []string{"javac", "{SRC}"},
			RunCmd:     []string{"java", "-cp", "{DIR}", "Main"},
		}, nil
	case define.CodeTypePython:
		return languageRuntime{
			SourceFile: "main.py",
			RunCmd:     []string{"python3", "{SRC}"},
		}, nil
	case define.CodeTypeCSharp:
		return languageRuntime{
			SourceFile: "Program.cs",
			CompileCmd: []string{"mcs", "-out:{DIR}/main.exe", "{SRC}"},
			RunCmd:     []string{"mono", "{DIR}/main.exe"},
		}, nil
	case define.CodeTypeGo:
		return languageRuntime{
			SourceFile: "main.go",
			CompileCmd: []string{"go", "build", "-o", "{BIN}", "{SRC}"},
			RunCmd:     []string{"{BIN}"},
		}, nil
	case define.CodeTypePHP:
		return languageRuntime{
			SourceFile: "main.php",
			RunCmd:     []string{"php", "{SRC}"},
		}, nil
	case define.CodeTypeRust:
		return languageRuntime{
			SourceFile: "main.rs",
			CompileCmd: []string{"rustc", "-O", "{SRC}", "-o", "{BIN}"},
			RunCmd:     []string{"{BIN}"},
		}, nil
	default:
		return languageRuntime{}, errors.New("unsupported code type")
	}
}

func replaceTokens(parts []string, srcPath, binPath string) []string {
	dir := filepath.Dir(srcPath)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.ReplaceAll(p, "{SRC}", srcPath)
		v = strings.ReplaceAll(v, "{BIN}", binPath)
		v = strings.ReplaceAll(v, "{DIR}", dir)
		out = append(out, v)
	}
	return out
}

func extractMaxRSSKB(state *os.ProcessState) int {
	if state == nil {
		return 0
	}
	usage := state.SysUsage()
	if usage == nil {
		return 0
	}
	r, ok := usage.(*syscall.Rusage)
	if !ok || r == nil {
		return 0
	}
	if r.Maxrss < 0 {
		return 0
	}
	return int(r.Maxrss)
}

type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func newLimitedBuffer(limit int) *limitedBuffer {
	return &limitedBuffer{limit: limit}
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.overflow {
		return len(p), nil
	}
	remaining := l.limit - l.buf.Len()
	if remaining <= 0 {
		l.overflow = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = l.buf.Write(p[:remaining])
		l.overflow = true
		return len(p), nil
	}
	_, _ = l.buf.Write(p)
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	return l.buf.String()
}

func getEnvInt(key string, fallback int) int {
	return config.GetInt(key, fallback)
}

func getEnv(key, fallback string) string {
	return config.GetString(key, fallback)
}

func getEnvBool(key string, fallback bool) bool {
	return config.GetBool(key, fallback)
}
