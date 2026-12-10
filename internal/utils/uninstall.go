package utils

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"time"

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

	usr, err := user.Current()
	homeDir := os.Getenv("HOME")
	if err == nil {
		homeDir = usr.HomeDir
	}

	configDir := filepath.Join(homeDir, ".config", "stash")
	candidatePaths := FindStashBinaries()

	defaultLocalBin := filepath.Join(homeDir, ".local", "bin", "stash")
	if len(candidatePaths) == 0 {
		candidatePaths = append(candidatePaths, defaultLocalBin)
	}

	var targets []string
	var formattedTargets []string
	seen := make(map[string]struct{})

	for _, path := range candidatePaths {
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}

		if _, err := os.Stat(path); err == nil {
			targets = append(targets, path)
			formattedTargets = append(formattedTargets, Style(fmt.Sprintf("• %s", path), "cyan"))
		}
	}

	if len(targets) == 0 {
		tap.Outro(Style("🛑 [ABORTED]: stash binary not found.", "orange"))
		return nil
	}

	targetsBulletList := strings.Join(formattedTargets, "\n      ")
	errorMsg := fmt.Sprintf("❌ %s\n   %s\n      %s\n      %s",
		Style("[ERROR]: Failed to remove the binary.", "red"),
		Style("To finish the cleanup, you can manually remove:", "dim"),
		targetsBulletList,
		Style(fmt.Sprintf("• %s", configDir), "cyan"),
	)

	for _, path := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err := os.Remove(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}

			if errors.Is(err, os.ErrPermission) {
				command := []string{"rm", "-f", "--", path}
				if err := PromptForSudo(ctx, errorMsg, false, command...); err != nil {
					return err
				}
				continue
			}

			tap.Message(errorMsg)
			return fmt.Errorf("removing binary %s: %w", path, err)
		}
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	var configRemoved bool
	if _, err := os.Stat(configDir); err == nil {
		if err := os.RemoveAll(configDir); err != nil {
			return fmt.Errorf("removing configuration directory %s: %w", configDir, err)
		}
		configRemoved = true
	}

	spinner := tap.NewSpinner(tap.SpinnerOptions{
		Delay: time.Millisecond * 100,
	})

	spinner.Start("Uninstalling stash...")
	time.Sleep(time.Millisecond * 1000)

	spinner.Stop("Uninstalling stash...", 0)
	time.Sleep(time.Millisecond * 100)

	summaryBinary := fmt.Sprintf("%s\n      %s", Style("Removed binary location(s):", "bold"), targetsBulletList)
	tap.Message(summaryBinary)

	if configRemoved {
		summaryConfig := fmt.Sprintf("%s\n      %s",
			Style("Removed configuration directory:", "bold"),
			Style(fmt.Sprintf("• %s", configDir), "cyan"),
		)
		tap.Message(summaryConfig)
	}

	tap.Outro("✅ [UNINSTALLED]: stash has been removed successfully.")
	time.Sleep(time.Millisecond * 100)

	return nil
}
