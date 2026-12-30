//go:build windows

package host

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"syscall"
	"unsafe"
)

type winUnitProcs struct {
	attachConsole   *syscall.LazyProc
	createJobObject *syscall.LazyProc
	setJobInfo      *syscall.LazyProc
	assignJob       *syscall.LazyProc
}

func loadWinUnitProcs() winUnitProcs {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	return winUnitProcs{
		attachConsole:   k32.NewProc("AttachConsole"),
		createJobObject: k32.NewProc("CreateJobObjectW"),
		setJobInfo:      k32.NewProc("SetInformationJobObject"),
		assignJob:       k32.NewProc("AssignProcessToJobObject"),
	}
}

const (
	createNoWindow            = 0x08000000
	jobObjectExtendedLimit    = 9
	jobObjectLimitKillOnClose = 0x2000
	processTerminate          = 0x0001
	processSetQuota           = 0x0100
)

type jobExtendedLimitInfo struct {
	basicLimit struct {
		perProcessUserTimeLimit int64
		perJobUserTimeLimit     int64
		limitFlags              uint32
		minimumWorkingSetSize   uintptr
		maximumWorkingSetSize   uintptr
		activeProcessLimit      uint32
		affinity                uintptr
		priorityClass           uint32
		schedulingClass         uint32
	}
	ioInfo          [6]uint64
	processMemLimit uintptr
	jobMemLimit     uintptr
	peakProcMemUsed uintptr
	peakJobMemUsed  uintptr
}

func currentWindowsUser() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	if name := strings.TrimSpace(u.Username); name != "" {
		return name
	}
	return strings.TrimSpace(u.Uid)
}

// InstallUnit registers and starts the Windows Task Scheduler job \Duq\duq-node.
func InstallUnit(ctx context.Context, envFile, _, executable string, _ io.Writer) error {
	return InstallWindowsTask(ctx, envFile, executable, currentWindowsUser(), windowsExec())
}

// InstallUserUnit registers and starts the Windows Task Scheduler job \Duq\duq-node.
func InstallUserUnit(ctx context.Context, envFile, _, executable string, _ io.Writer) error {
	return InstallWindowsTask(ctx, envFile, executable, currentWindowsUser(), windowsExec())
}

// UninstallUnit stops and deletes \Duq\duq-node and removes envFile when non-empty.
func UninstallUnit(ctx context.Context, _ bool, _, envFile string, _ io.Writer) error {
	return UninstallWindowsTask(ctx, envFile, windowsExec())
}

func windowsExec() TaskRunner {
	return func(ctx context.Context, name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: fixed Windows system utility.
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
			}
			return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
		}
		return nil
	}
}

// Supervise runs duq-node as a supervised child process inside a per-run Windows Job Object until ctx is canceled.
func Supervise(ctx context.Context, executable, envFile string) error {
	logFile, logErr := os.OpenFile(envFile+".log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // user envFile path.
	if logErr == nil {
		defer closeFileBestEffort(logFile)
	}
	SuperviseLoop(ctx, SuperviseUpgradeDelay, SuperviseFailureDelay, func(childCtx context.Context) error {
		return runSupervisedChild(childCtx, executable, envFile, logFile)
	})
	return nil
}

func runSupervisedChild(ctx context.Context, executable, envFile string, logFile *os.File) error {
	procs := loadWinUnitProcs()
	job := createKillOnCloseJob(procs)
	if job != 0 {
		defer closeHandleBestEffort(job)
	}
	cmd := exec.CommandContext(ctx, executable, "--env-file", envFile) //nolint:gosec // G204: self executable.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if logFile != nil {
		cmd.Stdout, cmd.Stderr = logFile, logFile
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if job != 0 && cmd.Process != nil {
		if h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(cmd.Process.Pid)); err == nil { //nolint:gosec // Pid is positive.
			winCall(procs.assignJob, uintptr(job), uintptr(h))
			closeHandleBestEffort(h)
		}
	}
	return cmd.Wait()
}

func closeHandleBestEffort(h syscall.Handle) {
	if err := syscall.CloseHandle(h); err != nil {
		return
	}
}

func closeFileBestEffort(f *os.File) {
	if err := f.Close(); err != nil {
		return
	}
}

func createKillOnCloseJob(procs winUnitProcs) syscall.Handle {
	h := winCall(procs.createJobObject, 0, 0)
	if h == 0 {
		return 0
	}
	var info jobExtendedLimitInfo
	info.basicLimit.limitFlags = jobObjectLimitKillOnClose
	winCall(procs.setJobInfo, h, jobObjectExtendedLimit, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)) //nolint:gosec // Win32 API struct pointer.
	return syscall.Handle(h)
}

func validStdFile(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := f.Stat()
	return err == nil
}

// AttachParentConsole attaches the parent console when a Windows GUI binary is invoked with CLI subcommands.
func AttachParentConsole() {
	if len(os.Args) <= 1 || strings.HasPrefix(os.Args[1], "-") {
		return
	}
	stdoutMissing := !validStdFile(os.Stdout)
	stderrMissing := !validStdFile(os.Stderr)
	if !stdoutMissing && !stderrMissing {
		return
	}
	if winCall(loadWinUnitProcs().attachConsole, ^uintptr(0)) == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		if stdoutMissing {
			os.Stdout = f
		}
		if stderrMissing {
			os.Stderr = f
		}
	}
}
