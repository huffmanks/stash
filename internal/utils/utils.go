package utils

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/huffmanks/stash/internal/config"
	"github.com/yarlson/tap"
)

func DetectPackageManager() string {
	managers := []string{}

	switch runtime.GOOS {
	case "darwin":
		managers = []string{"homebrew", "macports"}
	case "linux":
		managers = []string{"apk", "apt", "dnf", "homebrew", "pacman"}
	}

	for _, pm := range managers {
		if CommandExists(pm) {
			return pm
		}
	}

	return "unknown"
}

func RunCmd(ctx context.Context, shellCmd string, dryRun bool, progress *tap.Progress) error {
	if dryRun {
		if progress != nil {
			progress.Message(fmt.Sprintf(Style("___ [DRY_RUN]: Would execute: %s ___", "orange"), shellCmd))
		}
		time.Sleep(time.Millisecond * 100)
		return nil
	}

	if strings.Contains(shellCmd, "sudo") {
		if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
			return err
		}
	}

	if progress != nil {
		progress.Message(fmt.Sprintf("🪓 [EXECUTING]: %s", shellCmd))
	}
	time.Sleep(time.Millisecond * 100)

	cmdCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "sh", "-c", shellCmd)
	cmd.Stdin = nil

	output, err := cmd.CombinedOutput()

	if errors.Is(cmdCtx.Err(), context.DeadlineExceeded) {
		msg := fmt.Sprintf("❌ [ERROR]: %s took too long and timed out after 120s", shellCmd)
		if progress != nil {
			progress.Message(msg)
		}
		time.Sleep(time.Millisecond * 100)
		return fmt.Errorf("%s", msg)
	}

	if errors.Is(cmdCtx.Err(), context.Canceled) {
		return cmdCtx.Err()
	}

	if err != nil {
		cleanOut := strings.TrimSpace(string(output))
		var shortErr string

		if cleanOut != "" {
			lines := strings.Split(cleanOut, "\n")
			shortErr = lines[len(lines)-1]
		}

		if shortErr == "" {
			shortErr = "‼️ [EMPTY]: No output returned from command"
		}

		if progress != nil {
			progress.Message(fmt.Sprintf("❌ [ERROR]: %s\n%s", shellCmd, shortErr))
		}
		time.Sleep(time.Millisecond * 100)
		return err
	}

	return nil
}

func WriteFiles(fileName string, content []byte, dryRun bool, spinner *tap.Spinner) error {

	home, _ := os.UserHomeDir()
	finalPath := filepath.Join(home, fileName)

	if dryRun {
		finalPath = filepath.Join(home, "test_"+fileName)
		msg := fmt.Sprintf(Style("___ [DRY_RUN]: Writing test file to: %s  ___", "orange"), finalPath)
		spinner.Message(msg)
		time.Sleep(time.Millisecond * 100)
	} else {
		if _, err := os.Stat(finalPath); err == nil {
			now := time.Now()
			timestamp := now.Format("20060102_150405")

			bakDir := filepath.Join(home, ".config", "stash")
			if err := os.MkdirAll(bakDir, 0755); err != nil {
				spinner.Message(fmt.Sprintf("❌ [ERROR]: Could not create backup dir: %v", err))
				time.Sleep(time.Millisecond * 100)
			}

			bakFileName := fmt.Sprintf("bak_%s_%s", timestamp, fileName)
			bakPath := filepath.Join(bakDir, bakFileName)

			if err := os.Rename(finalPath, bakPath); err == nil {
				os.Chtimes(bakPath, now, now)
				msg := fmt.Sprintf("🚚 [MOVED]: Existing file moved to %s", bakPath)
				spinner.Message(msg)
				time.Sleep(time.Millisecond * 100)
			} else {
				msg := fmt.Sprintf("⚠️ %s %v", Style("[WARNING]: Could not backup existing file:", "orange"), err)
				spinner.Message(msg)
				time.Sleep(time.Millisecond * 100)
			}
		}

		msg := fmt.Sprintf("📝 [WRITING]: file to %s", finalPath)
		spinner.Message(msg)
		time.Sleep(time.Millisecond * 100)
	}

	err := os.WriteFile(finalPath, content, 0644)
	if err != nil {
		errMsg := fmt.Sprintf("❌ [ERROR]: writing %s - %v", finalPath, err)
		spinner.Message(errMsg)
		time.Sleep(time.Millisecond * 100)
		return err
	}

	return nil
}

func DeleteFiles(dryRun bool, spinner *tap.Spinner) config.DeleteResult {
	home, _ := os.UserHomeDir()
	stashDir := filepath.Join(home, ".config", "stash")
	pattern := filepath.Join(stashDir, "bak*")

	res := config.DeleteResult{}

	files, err := filepath.Glob(pattern)
	if err != nil {
		spinner.Message(fmt.Sprintf("❌ [ERROR]: Glob pattern failed: %v", err))
		time.Sleep(time.Millisecond * 100)
		return res
	}

	if len(files) == 0 {
		spinner.Message("‼️ [EMPTY]: No backup files found to delete.")
		time.Sleep(time.Millisecond * 100)
		return res
	}

	for _, f := range files {
		base := filepath.Base(f)

		if dryRun {
			msg := fmt.Sprintf(Style("___ [DRY_RUN]: Would delete: %s ___", "orange"), base)
			spinner.Message(msg)
			time.Sleep(time.Millisecond * 100)
			res.Deleted = append(res.Deleted, base)
			continue
		}

		err := os.Remove(f)
		if err != nil {
			spinner.Message(fmt.Sprintf("❌ [ERROR]: %s", base))
			time.Sleep(time.Millisecond * 100)
			res.Failed = append(res.Failed, fmt.Sprintf("%s (%v)", base, err))
		} else {
			spinner.Message(fmt.Sprintf("🗑️  [DELETED]: %s", base))
			time.Sleep(time.Millisecond * 100)
			res.Deleted = append(res.Deleted, base)
		}
	}

	return res
}

var pkgOverrides = map[string]map[string]string{
	"apt": {
		"binary": "apt-get",
	},
	"fd": {
		"apt":    "fd-find",
		"dnf":    "fd-find",
		"binary": "fdfind",
	},
	"homebrew": {
		"binary": "brew",
	},
	"java-android-studio": {
		"brew":     "--cask zulu@17",
		"homebrew": "--cask zulu@17",
		"macports": "openjdk17-zulu",
	},
	"macports": {
		"binary": "port",
	},
	"nvm": {
		"path": "~/.nvm",
	},
	"ripgrep": {
		"binary": "rg",
	},
}

func ResolvePkgName(pm, pkg string) string {
	if overrides, found := pkgOverrides[pkg]; found {
		if specificName, ok := overrides[pm]; ok {
			return specificName
		}
	}
	return pkg
}

func CommandExists(pkg string) bool {
	if path := ResolvePkgName("path", pkg); path != pkg {
		if strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return false
			}
			path = filepath.Join(home, path[2:])
		}

		_, err := os.Stat(path)
		return err == nil
	}

	if _, err := exec.LookPath(pkg); err == nil {
		return true
	}

	cmd := ResolvePkgName("binary", pkg)
	_, err := exec.LookPath(cmd)
	return err == nil
}

func hasSudoPrivilege() bool {
	err := exec.Command("sudo", "-n", "true").Run()
	return err == nil
}

func PromptForSudo(ctx context.Context, errorMsg string, skipCmd bool, command ...string) error {

	time.Sleep(100 * time.Millisecond)
	var targetCmd string
	if len(command) > 0 {
		targetCmd = command[0]
	}

	if hasSudoPrivilege() {
		if !skipCmd && targetCmd != "" {
			_ = exec.Command("sudo", "-S", "sh", "-c", targetCmd).Run()
		}
		return nil
	}

	tap.Message("Authenticate to continue...")

	maxRetries := 3
	for i := range maxRetries {
		promptCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		password := tap.Password(promptCtx, tap.PasswordOptions{
			Message: "Enter sudo password:",
		})
		promptErr := promptCtx.Err()
		cancel()

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if errors.Is(promptErr, context.DeadlineExceeded) {
			return fmt.Errorf("sudo password prompt timed out")
		}

		if password == "" {
			return context.Canceled
		}

		cmdToRun := targetCmd
		if skipCmd || cmdToRun == "" {
			cmdToRun = "whoami"
		}

		sudoCmd := exec.Command("sudo", "-S", "sh", "-c", cmdToRun)
		sudoCmd.Stdin = strings.NewReader(password + "\n")

		if err := sudoCmd.Run(); err != nil {

			time.Sleep(100 * time.Millisecond)
			if hasSudoPrivilege() {
				return nil
			}
			if i < maxRetries-1 {
				tap.Message(Style("⚠️  [WARNING]: Invalid password, try again.", "orange"))
				continue
			}

			tap.Outro(errorMsg)
			return fmt.Errorf("sudo authentication failed after %d attempts", maxRetries)
		}

		time.Sleep(100 * time.Millisecond)
		return nil
	}

	return fmt.Errorf("sudo authentication failed")
}

func GetLatestVersion(version string) string {
	cmd := `curl -s "https://api.github.com/repos/huffmanks/stash/releases/latest" | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/'`
	out, err := exec.Command("sh", "-c", cmd).Output()
	if err != nil {
		return version
	}
	return string(bytes.TrimSpace(out))
}

var styles = map[string]string{
	"reset":  "\033[0m",
	"bold":   "\033[1m",
	"dim":    "\033[2m",
	"unbold": "\033[22m",
	"red":    "\033[31m",
	"green":  "\033[32m",
	"orange": "\033[33m",
	"cyan":   "\033[36m",
}

func Style(s string, keys ...string) string {
	var builder strings.Builder

	for _, key := range keys {
		if code, ok := styles[key]; ok {
			builder.WriteString(code)
		}
	}

	builder.WriteString(s)
	builder.WriteString(styles["reset"])

	return builder.String()
}

func IsAndroid() bool {
	if version, err := os.ReadFile("/proc/version"); err == nil {
		if strings.Contains(strings.ToLower(string(version)), "android") {
			return true
		}
	}

	return false
}

func Diff[T comparable](original, results []T) (matched, missed []T) {
	resMap := make(map[T]bool)
	for _, item := range results {
		resMap[item] = true
	}

	for _, item := range original {
		if resMap[item] {
			matched = append(matched, item)
		} else {
			missed = append(missed, item)
		}
	}

	return matched, missed
}

func GenerateSourceSnippet(pkgName string, pkg config.DynamicPackage, goos, pm string) string {
	var resolved []string
	homeDir, _ := os.UserHomeDir()

	for _, group := range pkg.CandidateGroups {
		for _, p := range group {
			expanded := p
			if strings.HasPrefix(p, "~/") && homeDir != "" {
				expanded = filepath.Join(homeDir, strings.TrimPrefix(p, "~/"))
			}

			if info, err := os.Stat(expanded); err == nil && !info.IsDir() {
				resolved = append(resolved, p)
				break
			}
		}
	}

	hasResolved := len(resolved) > 0
	var prefix []string
	if pkg.GetPrefix != nil {
		prefix = pkg.GetPrefix(goos, pm, hasResolved)
	}

	if !hasResolved && len(prefix) == 0 {
		return ""
	}

	label := pkg.Label
	if label == "" {
		label = pkgName
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "# ----- %s -----\n", label)

	for _, line := range prefix {
		sb.WriteString(line)
		sb.WriteByte('\n')
	}

	if len(prefix) > 0 && hasResolved {
		sb.WriteByte('\n')
	}

	for _, p := range resolved {
		fmt.Fprintf(&sb, "source %s\n", p)
	}

	return sb.String()
}

func FindStashBinaries(paths []string) []string {
	defaultPaths := []string{
		"/usr/local/bin/stash",
		"/usr/bin/stash",
		"/opt/homebrew/bin/stash",
		"/opt/local/bin/stash",
	}

	paths = append(paths, defaultPaths...)

	var binaries []string
	seen := make(map[string]bool)

	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}

		seen[path] = true

		if _, err := os.Lstat(path); err == nil {
			binaries = append(binaries, path)
		}
	}

	return binaries
}

func SyncPackageManager(ctx context.Context, pkgManager, syncCmd, failLabel string, dryRun bool, progress *tap.Progress) error {
	if dryRun {
		return nil
	}

	if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
		return err
	}

	if err := RunCmd(ctx, syncCmd, dryRun, progress); err != nil {
		if progress != nil {
			progress.Message(fmt.Sprintf("❌ [ERROR]: %s failed: %v", failLabel, err))
		}
		time.Sleep(time.Millisecond * 100)
		return err
	}

	return nil
}

func ExpandPath(path string) (string, error) {
	path = strings.TrimSpace(path)

	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("getting home directory: %w", err)
		}

		path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolving path: %w", err)
	}

	return filepath.Clean(absPath), nil
}

func isPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPERM)
}
