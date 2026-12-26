package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

const windowsTaskName = `\Duq\duq-node`

const windowsTaskXMLTemplate = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>%s</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>--supervise --env-file "%s"</Arguments>
    </Exec>
  </Actions>
</Task>
`

func escapeXMLText(s string) string {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return s
	}
	return buf.String()
}

// WindowsTaskXML renders the Windows Task Scheduler XML for \Duq\duq-node.
func WindowsTaskXML(executable, envFile, userID string) string {
	uid := escapeXMLText(userID)
	return fmt.Sprintf(windowsTaskXMLTemplate, uid, uid, escapeXMLText(executable), escapeXMLText(envFile))
}

// EncodeUTF16LE encodes s as UTF-16LE with a leading byte-order mark for schtasks.exe /XML.
func EncodeUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(units)*2)
	out[0] = 0xff
	out[1] = 0xfe
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2+i*2:], u)
	}
	return out
}

// IsAbsAnyOS reports whether p is an absolute Unix, Windows drive, or UNC path.
func IsAbsAnyOS(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	if len(p) >= 3 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		return true
	}
	return strings.HasPrefix(p, `\\`)
}

func validateEnvFile(envFile string) error {
	if envFile == "" {
		return errors.New("--env-file is required")
	}
	if !IsAbsAnyOS(envFile) {
		return fmt.Errorf("--env-file must be an absolute path: %s", envFile)
	}
	info, err := os.Stat(envFile)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("--env-file is not a regular file: %s", envFile)
	}
	return nil
}

// TaskRunner executes a Windows Task Scheduler CLI command.
type TaskRunner func(ctx context.Context, name string, args ...string) error

func runBestEffort(ctx context.Context, run TaskRunner, name string, args ...string) {
	if err := run(ctx, name, args...); err != nil {
		return
	}
}

// InstallWindowsTask registers and starts \Duq\duq-node via schtasks.exe.
func InstallWindowsTask(ctx context.Context, envFile, executable, userID string, run TaskRunner) error {
	if err := validateEnvFile(envFile); err != nil {
		return err
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return errors.New("windows task user is required")
	}
	tmp, err := os.CreateTemp("", "duq-node-task-*.xml")
	if err != nil {
		return err
	}
	xmlPath := tmp.Name()
	defer removeBestEffort(xmlPath)
	if _, err := tmp.Write(EncodeUTF16LE(WindowsTaskXML(executable, envFile, userID))); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	runBestEffort(ctx, run, "schtasks.exe", "/End", "/TN", windowsTaskName)
	if err := run(ctx, "schtasks.exe", "/Create", "/F", "/TN", windowsTaskName, "/XML", xmlPath); err != nil {
		return err
	}
	return run(ctx, "schtasks.exe", "/Run", "/TN", windowsTaskName)
}

// UninstallWindowsTask stops and removes \Duq\duq-node and optionally removes envFile.
func UninstallWindowsTask(ctx context.Context, envFile string, run TaskRunner) error {
	runBestEffort(ctx, run, "schtasks.exe", "/End", "/TN", windowsTaskName)
	delErr := run(ctx, "schtasks.exe", "/Delete", "/F", "/TN", windowsTaskName)
	if envFile != "" {
		if err := os.Remove(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.Join(delErr, err)
		}
	}
	return delErr
}
