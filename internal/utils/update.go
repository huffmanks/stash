package utils

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/huffmanks/stash/internal/config"
	"github.com/yarlson/tap"
)

func HandleUpdate(ctx context.Context, banner string, force bool, currentVersion string, latest string) error {
	tap.Intro(banner)

	savedConf, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading configuration: %w", err)
	}

	if !force {
		msg := fmt.Sprintf("Update to version: [%s]?", Style(latest, "bold", "cyan"))
		confirmed := tap.Confirm(ctx, tap.ConfirmOptions{
			Message:      msg,
			InitialValue: false,
		})

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if !confirmed {
			msg := fmt.Sprintf(
				"%s [%s] %s",
				Style("🛑 [ABORTED]: stash version", "orange"),
				Style(currentVersion, "bold", "green"),
				Style("remains installed.", "bold", "orange"),
			)
			tap.Outro(msg)
			return nil
		}
	}

	savedConf.BinaryPath = tap.Text(ctx, tap.TextOptions{
		Message:      "Where should stash be installed?",
		Placeholder:  "~/.local/bin/stash",
		InitialValue: savedConf.BinaryPath,
		Validate: func(input string) error {
			if strings.TrimSpace(input) == "" {
				return errors.New("Binary path is required.")
			}

			path, err := ExpandPath(input)
			if err != nil {
				return errors.New("Invalid binary path.")
			}

			if filepath.Base(path) != "stash" {
				path = filepath.Join(path, "stash")
			}

			dir := filepath.Dir(path)

			info, err := os.Stat(dir)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return errors.New("Unable to access install directory.")
			}

			if err == nil && !info.IsDir() {
				return errors.New("Install destination must be a directory.")
			}

			return nil
		},
	})

	if ctx.Err() != nil {
		return ctx.Err()
	}

	execPath, err := ExpandPath(savedConf.BinaryPath)
	if err != nil {
		return fmt.Errorf("resolving binary path: %w", err)
	}

	if filepath.Base(execPath) != "stash" {
		execPath = filepath.Join(execPath, "stash")
	}

	savedConf.BinaryPath = execPath

	spinner := tap.NewSpinner(tap.SpinnerOptions{
		Delay: time.Millisecond * 100,
	})
	spinner.Start("Updating...")
	time.Sleep(time.Millisecond * 100)

	versionClean := strings.TrimPrefix(latest, "v")
	binaryName := fmt.Sprintf("stash_%s_%s_%s", versionClean, runtime.GOOS, runtime.GOARCH)
	downloadURL := fmt.Sprintf("https://github.com/huffmanks/stash/releases/download/%s/%s.tar.gz", latest, binaryName)

	tmpDir, err := os.MkdirTemp("", "stash-update-*")
	if err != nil {
		spinner.Stop("❌ [FAILED]: creating temporary directory.", 2)
		return fmt.Errorf("creating temporary directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		spinner.Stop("❌ [FAILED]: creating download request.", 2)
		return fmt.Errorf("creating download request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		spinner.Stop(fmt.Sprintf("❌ [FAILED]: downloading release from %s", downloadURL), 2)
		return fmt.Errorf("downloading release: %w", err)
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		spinner.Stop(fmt.Sprintf("❌ [FAILED]: downloading release from %s", downloadURL), 2)
		return fmt.Errorf("download returned HTTP status %s", resp.Status)
	}

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		spinner.Stop("❌ [FAILED]: reading gzip stream.", 2)
		return fmt.Errorf("reading gzip stream: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	var extractedBinaryPath string

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			spinner.Stop("❌ [FAILED]: reading archive.", 2)
			return fmt.Errorf("reading archive: %w", err)
		}

		target := filepath.Join(tmpDir, header.Name)

		rel, err := filepath.Rel(tmpDir, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			spinner.Stop("❌ [FAILED]: invalid archive path.", 2)
			return fmt.Errorf("invalid archive path: %s", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				spinner.Stop("❌ [FAILED]: creating directory structure.", 2)
				return fmt.Errorf("creating directory structure: %w", err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				spinner.Stop("❌ [FAILED]: creating parent directory.", 2)
				return fmt.Errorf("creating parent directory: %w", err)
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				spinner.Stop("❌ [FAILED]: extracting file.", 2)
				return fmt.Errorf("extracting file: %w", err)
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				spinner.Stop("❌ [FAILED]: writing extracted file.", 2)
				return fmt.Errorf("writing extracted file: %w", err)
			}
			if err := f.Close(); err != nil {
				spinner.Stop("❌ [FAILED]: closing extracted file.", 2)
				return fmt.Errorf("closing extracted file: %w", err)
			}

			if filepath.Base(target) == "stash" {
				extractedBinaryPath = target
			}
		}
	}

	if extractedBinaryPath == "" {
		spinner.Stop("❌ [FAILED]: 'stash' binary not found in archive.", 2)
		return fmt.Errorf("'stash' binary not found in archive")
	}

	spinner.Message("Installing binary...")

	sudoReady := false
	installed := false

	if err := os.MkdirAll(filepath.Dir(execPath), 0755); err != nil {
		if !errors.Is(err, os.ErrPermission) {
			spinner.Stop("❌ [FAILED]: creating install directory.", 2)
			return fmt.Errorf("creating install directory: %w", err)
		}

		if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
			return err
		}
		sudoReady = true

		if err := exec.CommandContext(ctx, "sudo", "mkdir", "-p", filepath.Dir(execPath)).Run(); err != nil {
			spinner.Stop("❌ [FAILED]: creating install directory.", 2)
			return fmt.Errorf("creating install directory with sudo: %w", err)
		}
	}

	if err := os.Chmod(extractedBinaryPath, 0755); err != nil {
		spinner.Stop("❌ [FAILED]: setting executable permissions.", 2)
		return fmt.Errorf("setting executable permissions: %w", err)
	}

	if !sudoReady {
		if err := os.Rename(extractedBinaryPath, execPath); err == nil {
			installed = true
		} else {
			if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
				return err
			}
			sudoReady = true
		}
	}

	if !installed {
		cmd := exec.CommandContext(ctx, "sudo", "mv", "-f", extractedBinaryPath, execPath)
		output, err := cmd.CombinedOutput()
		if err != nil {
			spinner.Stop("❌ [FAILED]: installing binary to destination.", 2)
			return fmt.Errorf("installing binary with sudo: %s: %w", strings.TrimSpace(string(output)), err)
		}
	}

	var legacyPaths []string
	for _, p := range FindStashBinaries() {
		if p != execPath {
			legacyPaths = append(legacyPaths, p)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	for _, legacyPath := range legacyPaths {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := os.Remove(legacyPath)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			continue
		}

		if !errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("removing legacy binary %s: %w", legacyPath, err)
		}

		if !sudoReady {
			if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
				return err
			}
			sudoReady = true
		}

		if err := exec.CommandContext(ctx, "sudo", "rm", "-f", "--", legacyPath).Run(); err != nil {
			return fmt.Errorf("removing legacy binary with sudo %s: %w", legacyPath, err)
		}
	}

	time.Sleep(time.Millisecond * 1000)
	spinner.Stop("Updating...", 0)

	savedConf.Version = latest

	if err := savedConf.Save(); err != nil {
		spinner.Stop("❌ [FAILED]: saving configuration.", 2)
		return fmt.Errorf("saving configuration: %w", err)
	}

	time.Sleep(time.Millisecond * 100)
	tap.Outro(fmt.Sprintf("✅ [UPDATED]: successfully to version [%s]", Style(latest, "bold", "cyan")))
	time.Sleep(time.Millisecond * 100)

	return nil
}
