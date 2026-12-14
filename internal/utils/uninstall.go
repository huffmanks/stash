package utils

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/huffmanks/stash/internal/config"
	"github.com/yarlson/tap"
)

func HandleUninstall(ctx context.Context, banner string) error {
	tap.Intro(banner)

	noValue := "no"
	confirmed := tap.Select(ctx, tap.SelectOptions[string]{
		Message:      "Are you sure you want to uninstall?",
		InitialValue: &noValue,
		Options: []tap.SelectOption[string]{
			{Value: "yes", Label: "Yes", Hint: "May require root privileges"},
			{Value: "no", Label: "No"},
		},
	})

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if confirmed != "yes" {
		tap.Outro(Style("🛑 [ABORTED]: stash remains installed.", "orange"))
		return nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("getting home directory: %w", err)
	}

	configDir := filepath.Join(homeDir, ".config", "stash")
	defaultLocalBin := filepath.Join(homeDir, ".local", "bin", "stash")

	var binaryPath string

	conf, err := config.Load()
	if err == nil {
		binaryPath = conf.BinaryPath
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("loading configuration: %w", err)
	}

	targets := FindStashBinaries([]string{defaultLocalBin, binaryPath})

	formattedTargets := make([]string, len(targets))
	for i, path := range targets {
		formattedTargets[i] = Style(fmt.Sprintf("• %s", path), "cyan")
	}

	targetsBulletList := strings.Join(formattedTargets, "\n      ")
	errorMsg := fmt.Sprintf("❌ %s\n   %s\n      %s\n      %s",
		Style("[ERROR]: Failed to remove stash.", "red"),
		Style("To finish the cleanup, you can manually remove:", "dim"),
		targetsBulletList,
		Style(fmt.Sprintf("• %s", configDir), "cyan"),
	)

	for _, path := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		err := os.Remove(path)
		if isPermissionError(err) {
			if err := PromptForSudo(ctx, errorMsg, true); err != nil {
				return err
			}

			output, err := exec.CommandContext(ctx, "sudo", "rm", "-f", "--", path).CombinedOutput()
			if err != nil {
				return fmt.Errorf("removing binary with sudo %s: %s: %w", path, strings.TrimSpace(string(output)), err)
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("removing binary %s: %w", path, err)
		}

		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("binary still exists after removal: %s", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("verifying binary removal %s: %w", path, err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	var configRemoved bool

	if _, err := os.Lstat(configDir); err == nil {
		err := os.RemoveAll(configDir)

		if isPermissionError(err) {
			if err := PromptForSudo(ctx, errorMsg, true); err != nil {
				return err
			}

			output, err := exec.CommandContext(ctx, "sudo", "rm", "-rf", "--", configDir).CombinedOutput()
			if err != nil {
				return fmt.Errorf("removing configuration with sudo: %s: %w", strings.TrimSpace(string(output)), err)
			}
		} else if err != nil {
			return fmt.Errorf("removing configuration directory %s: %w", configDir, err)
		}

		if _, err := os.Lstat(configDir); err == nil {
			return fmt.Errorf("configuration directory still exists after removal: %s", configDir)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("verifying configuration removal %s: %w", configDir, err)
		}

		configRemoved = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("checking configuration directory: %w", err)
	}

	spinner := tap.NewSpinner(tap.SpinnerOptions{
		Delay: time.Millisecond * 100,
	})

	spinner.Start("Uninstalling stash...")
	time.Sleep(time.Millisecond * 1000)
	spinner.Stop("Uninstalling stash...", 0)
	time.Sleep(time.Millisecond * 100)

	if len(targets) > 0 {
		tap.Message(fmt.Sprintf("%s\n      %s",
			Style("Removed binary location(s):", "bold"),
			targetsBulletList,
		))
	}

	if configRemoved {
		tap.Message(fmt.Sprintf("%s\n      %s",
			Style("Removed configuration directory:", "bold"),
			Style(fmt.Sprintf("• %s", configDir), "cyan"),
		))
	}

	if len(targets) > 0 || configRemoved {
		tap.Outro("✅ [UNINSTALLED]: stash has been removed successfully.")
	} else {
		tap.Outro("⚠️  [WARNING]: no stash installation was found.")
	}

	time.Sleep(time.Millisecond * 100)

	return nil
}
