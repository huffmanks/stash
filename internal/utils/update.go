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

	oldBinaryPath := savedConf.BinaryPath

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

	defaultPath := savedConf.BinaryPath
	if defaultPath == "" {
		defaultPath = "~/.local/bin/stash"
	}

	binaryPath := tap.Text(ctx, tap.TextOptions{
		Message:     "Where should stash be installed?",
		Placeholder: defaultPath,
		Validate: func(input string) error {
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

	savedConf.BinaryPath = strings.TrimSpace(binaryPath)
	if savedConf.BinaryPath == "" {
		savedConf.BinaryPath = defaultPath
	}

	execPath, err := ExpandPath(savedConf.BinaryPath)
	if err != nil {
		return fmt.Errorf("resolving binary path: %w", err)
	}

	if filepath.Base(execPath) != "stash" {
		execPath = filepath.Join(execPath, "stash")
	}

	execPath, err = filepath.Abs(execPath)
	if err != nil {
		return fmt.Errorf("resolving absolute binary path: %w", err)
	}

	savedConf.BinaryPath = execPath

	versionClean := strings.TrimPrefix(latest, "v")
	binaryName := fmt.Sprintf("stash_%s_%s_%s", versionClean, runtime.GOOS, runtime.GOARCH)
	downloadURL := fmt.Sprintf("https://github.com/huffmanks/stash/releases/download/%s/%s.tar.gz", latest, binaryName)

	tmpDir, err := os.MkdirTemp("", "stash-update-*")
	if err != nil {
		return fmt.Errorf("creating temporary directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return fmt.Errorf("creating download request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("downloading release: %w", err)
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP status %s", resp.Status)
	}

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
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
			return fmt.Errorf("reading archive: %w", err)
		}

		target := filepath.Join(tmpDir, header.Name)

		rel, err := filepath.Rel(tmpDir, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid archive path: %s", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return fmt.Errorf("creating directory structure: %w", err)
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return fmt.Errorf("creating parent directory: %w", err)
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, os.FileMode(header.Mode))
			if err != nil {
				return fmt.Errorf("extracting file: %w", err)
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return fmt.Errorf("writing extracted file: %w", err)
			}
			if err := f.Close(); err != nil {
				return fmt.Errorf("closing extracted file: %w", err)
			}

			if filepath.Base(target) == "stash" {
				extractedBinaryPath = target
			}
		}
	}

	if extractedBinaryPath == "" {
		return fmt.Errorf("'stash' binary not found in archive")
	}

	sudoReady := false

	installDir := filepath.Dir(execPath)

	if err := os.MkdirAll(installDir, 0755); err != nil {
		if !isPermissionError(err) {
			return fmt.Errorf("creating install directory: %w", err)
		}

		if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
			return err
		}

		if err := exec.CommandContext(ctx, "sudo", "mkdir", "-p", installDir).Run(); err != nil {
			return fmt.Errorf("creating install directory with sudo: %w", err)
		}

		sudoReady = true
	}

	installed := false

	if !sudoReady {
		tmpFile, err := os.CreateTemp(installDir, ".stash-update-*")
		if err == nil {
			tmpPath := tmpFile.Name()
			defer os.Remove(tmpPath)

			source, err := os.Open(extractedBinaryPath)
			if err != nil {
				tmpFile.Close()
				return fmt.Errorf("opening extracted binary: %w", err)
			}

			_, copyErr := io.Copy(tmpFile, source)
			source.Close()

			if copyErr != nil {
				tmpFile.Close()
				return fmt.Errorf("copying extracted binary: %w", copyErr)
			}

			if err := tmpFile.Close(); err != nil {
				return fmt.Errorf("closing temporary binary: %w", err)
			}

			if err := os.Chmod(tmpPath, 0755); err != nil {
				return fmt.Errorf("setting executable permissions: %w", err)
			}

			if err := os.Rename(tmpPath, execPath); err == nil {
				installed = true
			} else if !isPermissionError(err) {
				return fmt.Errorf("installing binary: %w", err)
			}
		} else if !isPermissionError(err) {
			return fmt.Errorf("creating temporary binary: %w", err)
		}
	}

	if !installed {
		if !sudoReady {
			if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
				return err
			}
		}

		output, err := exec.CommandContext(ctx, "sudo", "install", "-m", "0755", extractedBinaryPath, execPath).CombinedOutput()
		if err != nil {
			return fmt.Errorf("installing binary with sudo: %s: %w", strings.TrimSpace(string(output)), err)
		}
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("getting home directory: %w", err)
	}

	oldBinaryPath, err = ExpandPath(oldBinaryPath)
	if err != nil {
		return fmt.Errorf("resolving previous binary path: %w", err)
	}

	defaultLocalBin := filepath.Join(homeDir, ".local", "bin", "stash")
	legacyPaths := FindStashBinaries([]string{defaultLocalBin, oldBinaryPath})

	for _, path := range legacyPaths {
		if path == execPath {
			continue
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := os.Remove(path)
		if errors.Is(err, os.ErrPermission) {
			if !sudoReady {
				if err := PromptForSudo(ctx, "❌ [ERROR]: sudo authentication failed.", true); err != nil {
					return err
				}
				sudoReady = true
			}

			if err := exec.CommandContext(ctx, "sudo", "rm", "-f", "--", path).Run(); err != nil {
				return fmt.Errorf("removing legacy binary with sudo %s: %w", path, err)
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("removing legacy binary %s: %w", path, err)
		}

		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("legacy binary still exists after removal: %s", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("verifying legacy binary removal %s: %w", path, err)
		}
	}

	savedConf.Version = latest

	if err := savedConf.Save(); err != nil {
		return fmt.Errorf("saving configuration: %w", err)
	}

	time.Sleep(time.Millisecond * 100)
	tap.Outro(fmt.Sprintf("✅ [UPDATED]: successfully to version [%s]", Style(latest, "bold", "cyan")))
	time.Sleep(time.Millisecond * 100)

	return nil
}
