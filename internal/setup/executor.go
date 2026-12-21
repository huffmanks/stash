package setup

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/huffmanks/stash/internal/assets"
	"github.com/huffmanks/stash/internal/config"
	"github.com/huffmanks/stash/internal/utils"
	"github.com/yarlson/tap"
)

func ExecuteSetup(ctx context.Context, conf *config.Config, dryRun bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if conf.Operation == "install" && len(conf.SelectedPkgs) == 0 {
		tap.Outro(utils.Style("💡 [INFO]: No packages selected to install. Exiting.", "orange"))
		return nil
	}

	if conf.Operation == "configure" && (len(conf.BuildFiles) == 0 || (len(conf.SelectedPkgs) == 0 && !slices.ContainsFunc(conf.BuildFiles, func(f string) bool { return f != ".zshrc" }))) {
		tap.Outro(utils.Style("💡 [INFO]:  No shell files or packages selected to configure. Exiting.", "orange"))
		return nil
	}

	extraPkgs := 0
	needsSystemTools := false

	if conf.Operation == "install" && len(conf.SelectedPkgs) > 0 {

		if runtime.GOOS == "darwin" {
			if !utils.CommandExists("xcode-select") {
				extraPkgs++
				needsSystemTools = true
			}

			if conf.PackageManager == "brew" && !utils.CommandExists("brew") {
				extraPkgs++
				needsSystemTools = true
			} else if conf.PackageManager == "macports" && !utils.CommandExists("port") {
				extraPkgs++
				needsSystemTools = true
			}
		}

		if runtime.GOOS == "linux" {
			plugins := []string{"zsh-syntax-highlighting", "zsh-autosuggestions"}
			hasPlugin := false

			for _, p := range plugins {
				if slices.Contains(conf.SelectedPkgs, p) {
					hasPlugin = true
					break
				}
			}

			if hasPlugin && !slices.Contains(conf.SelectedPkgs, "zsh") && !utils.CommandExists("zsh") {
				conf.SelectedPkgs = append(conf.SelectedPkgs, "zsh")
				extraPkgs++
			}
		}

		pkgCount := len(conf.SelectedPkgs) + extraPkgs

		if conf.Operation == "install" {
			switch conf.PackageManager {
			case "macports":
				if err := utils.SyncPackageManager(ctx, conf.PackageManager, "sudo port sync", "macports sync", dryRun, nil); err != nil {
					return err
				}
			case "apt":
				if err := utils.SyncPackageManager(ctx, conf.PackageManager, "sudo DEBIAN_FRONTEND=noninteractive apt-get -qq update", "apt update", dryRun, nil); err != nil {
					return err
				}
			case "pacman":
				if err := utils.SyncPackageManager(ctx, conf.PackageManager, "sudo pacman -Syu --noconfirm", "pacman update", dryRun, nil); err != nil {
					return err
				}
			}
		}

		progress := tap.NewProgress(tap.ProgressOptions{
			Max:   pkgCount,
			Style: "heavy",
			Size:  40,
		})

		progress.Start("Installing packages...")
		time.Sleep(time.Millisecond * 100)

		var installedPkgs []string
		var updatedPkgs []string
		var skippedPkgs []string
		var failedPkgs []string

		if needsSystemTools {
			ensureMacOSPrereqs(ctx, conf.PackageManager, dryRun, progress, &failedPkgs, &installedPkgs)
		}

		if err := installSystemPkgs(ctx, conf, dryRun, progress, &installedPkgs, &updatedPkgs, &skippedPkgs, &failedPkgs); err != nil {
			return err
		}

		time.Sleep(time.Millisecond * 100)
		progress.Stop("🏁 [FINISHED]", 0)
		time.Sleep(time.Millisecond * 100)

		if len(installedPkgs) > 0 {
			tap.Message(fmt.Sprintf("📦 [INSTALLED]: %d packages\n\n   %s",
				len(installedPkgs),
				strings.Join(installedPkgs, ", ")))
		}

		if len(updatedPkgs) > 0 {
			tap.Message(fmt.Sprintf("🔄 [UPDATED]: %d packages\n\n   %s",
				len(updatedPkgs),
				strings.Join(updatedPkgs, ", ")))
		}

		if len(skippedPkgs) > 0 {
			tap.Message(fmt.Sprintf("⚠️  [SKIPPED]: %d packages\n\n   %s",
				len(skippedPkgs),
				strings.Join(skippedPkgs, ", ")))
		}

		if len(failedPkgs) > 0 {
			failedGroups := make(map[string][]string)
			var errorOrder []string

			for _, failure := range failedPkgs {
				pkg, errMsg, ok := strings.Cut(failure, ": ")
				if !ok {
					pkg = failure
					errMsg = "Unknown error"
				}

				if _, exists := failedGroups[errMsg]; !exists {
					errorOrder = append(errorOrder, errMsg)
				}
				failedGroups[errMsg] = append(failedGroups[errMsg], pkg)
			}

			var sections []string
			for _, errMsg := range errorOrder {
				sections = append(sections, fmt.Sprintf(
					"   %s\n      - %s",
					errMsg,
					strings.Join(failedGroups[errMsg], "\n      - "),
				))
			}

			tap.Outro(fmt.Sprintf("❌ [FAILED]: %d packages\n\n%s",
				len(failedPkgs),
				strings.Join(sections, "\n\n")))
		} else {
			tap.Outro("🎉 [COMPLETE]: All operations finished successfully.")
		}

		time.Sleep(time.Millisecond * 100)

		return nil
	}

	if conf.Operation == "configure" && len(conf.BuildFiles) > 0 {
		var created []string
		zshProcessed := false

		if slices.Contains(conf.BuildFiles, ".zshrc") {
			zshProcessed = true
		}

		if slices.Contains(conf.BuildFiles, ".zprofile") {
			zshProcessed = true
		}

		if zshProcessed {
			buildZshConfigs(conf, runtime.GOOS, runtime.GOARCH, dryRun, &created)
		}

		if slices.Contains(conf.BuildFiles, ".gitignore") {
			gitignoreSpinner := tap.NewSpinner(tap.SpinnerOptions{
				Delay: time.Millisecond * 100,
			})

			gitignoreSpinner.Start("Creating .gitignore...")
			time.Sleep(time.Millisecond * 100)

			copyGitIgnore(dryRun, &created, gitignoreSpinner)
		}

		if slices.Contains(conf.BuildFiles, ".gitconfig") {
			gitconfigSpinner := tap.NewSpinner(tap.SpinnerOptions{
				Delay: time.Millisecond * 100,
			})

			gitconfigSpinner.Start("Creating .gitconfig...")
			time.Sleep(time.Millisecond * 100)

			createGitConfig(conf, dryRun, &created, gitconfigSpinner)
		}

		success, missed := utils.Diff(conf.BuildFiles, created)
		confMsg := fmt.Sprintf("⚙️  [CONFIGURED]: %d packages\n   🗂️  [FILES]: %d created, %d skipped",
			len(conf.SelectedPkgs),
			len(success),
			len(missed),
		)
		tap.Message(confMsg)

		var sections []string
		prefix := ""
		if dryRun {
			prefix = "test_"
		}

		if len(success) > 0 {
			for i, f := range success {
				success[i] = prefix + f
			}
			msg := fmt.Sprintf("The following files were created in your home directory:\n   %s",
				utils.Style(strings.Join(success, ", "), "cyan"))
			sections = append(sections, msg)
		}

		if len(missed) > 0 {
			msg := fmt.Sprintf("The following files were skipped:\n   %s",
				utils.Style(strings.Join(missed, ", "), "orange"))
			sections = append(sections, msg)
		}

		outroMsg := strings.Join(sections, "\n\n")
		if outroMsg == "" {
			outroMsg = "✨ No files were processed."
		}
		tap.Outro(outroMsg)
		time.Sleep(time.Millisecond * 100)

		return nil
	}

	if conf.Operation == "preset" {
		var report PresetReport
		var failedPresets []string

		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("getting working directory: %w", err)
		}

		for _, name := range conf.Presets {
			if err := ctx.Err(); err != nil {
				return err
			}

			preset := Presets[name]

			spinner := tap.NewSpinner(tap.SpinnerOptions{
				Delay: time.Millisecond * 100,
			})

			spinner.Start("Downloading " + preset.Label + "...")
			time.Sleep(time.Millisecond * 100)

			result, err := DownloadPreset(name, dryRun)

			report.Downloaded = append(report.Downloaded, result.Downloaded...)
			report.Skipped = append(report.Skipped, result.Skipped...)
			report.Failed = append(report.Failed, result.Failed...)

			if err != nil {
				failedPresets = append(failedPresets, preset.Label)
				spinner.Stop("⚠️  [PARTIAL]: "+preset.Label, 1)
			} else {
				spinner.Stop("✅ [COMPLETE]: "+preset.Label, 0)
			}
		}

		var sections []string

		if len(report.Downloaded) > 0 {
			header := fmt.Sprintf("📥 [DOWNLOADED]: %d", len(report.Downloaded))

			if dryRun {
				header = fmt.Sprintf("📥 [DRY_RUN]: Would download: %d", len(report.Downloaded))
			}

			sections = append(sections, header+"\n   "+strings.Join(report.Downloaded, "\n   "))
		}

		if len(report.Skipped) > 0 {
			sections = append(sections,
				fmt.Sprintf("⚠️  [SKIPPED]: %d\n   %s",
					len(report.Skipped),
					strings.Join(report.Skipped, "\n   "),
				),
			)
		}

		if len(report.Failed) > 0 {
			sections = append(sections,
				fmt.Sprintf("❌ [FAILED]: %d\n   %s",
					len(report.Failed),
					strings.Join(report.Failed, "\n   "),
				),
			)
		}

		if len(sections) == 0 {
			tap.Outro("✨ No files were processed.")
		} else {
			tap.Outro(fmt.Sprintf(
				"📁 [DESTINATION]: %s\n\n%s",
				cwd,
				strings.Join(sections, "\n\n"),
			))
		}

		if len(failedPresets) > 0 {
			return fmt.Errorf("failed to download some presets: %s", strings.Join(failedPresets, ", "))
		}

		return nil
	}

	if conf.Operation == "delete" {
		spinner := tap.NewSpinner(tap.SpinnerOptions{
			Delay: time.Millisecond * 100,
		})

		spinner.Start("Scanning for backups...")
		time.Sleep(time.Millisecond * 100)

		report := utils.DeleteFiles(dryRun, spinner)

		spinner.Stop("Cleanup process finished", 0)
		time.Sleep(time.Millisecond * 100)

		var outroMsg string

		if len(report.Failed) > 0 {
			outroMsg += fmt.Sprintf(utils.Style("❌ [FAILED]: %d\n\n", "red"), len(report.Failed))

			for _, f := range report.Failed {
				outroMsg += fmt.Sprintf(utils.Style("     - %s\n", "cyan"), f)
			}
			outroMsg += "\n"
		}

		if len(report.Deleted) > 0 {
			header := fmt.Sprintf("🗑️  [DELETED]: %d\n\n", len(report.Deleted))
			if dryRun {
				header = fmt.Sprintf("___ [DRY_RUN]: Would delete: %d ___\n\n", len(report.Deleted))
			}
			outroMsg += fmt.Sprintf(utils.Style("%s", "orange"), header)

			for _, f := range report.Deleted {
				outroMsg += fmt.Sprintf(utils.Style("     - %s\n", "cyan"), f)
			}

		}

		if len(report.Failed) == 0 && len(report.Deleted) == 0 {
			outroMsg = "✨ [EMPTY]: No files found to delete."
		}

		tap.Outro(strings.TrimSpace(outroMsg))
		time.Sleep(time.Millisecond * 100)

		return nil

	}

	return nil
}

const gitConfigTmpl = `[init]
    defaultBranch = {{.GitBranch}}

[user]
    name = {{.GitName}}
    email = {{.GitEmail}}

[core]
    excludesfile = ~/.gitignore

[http]
    postBuffer = 10485760

[submodule]
	recurse = true
{{if .GHPath}}
[credential "https://github.com"]
    helper =
    helper = !{{.GHPath}} auth git-credential

[credential "https://gist.github.com"]
    helper =
    helper = !{{.GHPath}} auth git-credential
{{end}}`

func createGitConfig(conf *config.Config, dryRun bool, created *[]string, spinner *tap.Spinner) {
	spinner.Message(("🔨 [BUILDING]: .gitconfig from template..."))
	time.Sleep(time.Millisecond * 100)

	ghPath, err := exec.LookPath("gh")
	if err == nil {
		conf.GHPath = ghPath
	} else {
		conf.GHPath = ""
	}

	tmpl, err := template.New("gitconfig").Parse(gitConfigTmpl)
	if err != nil {
		spinner.Stop("❌ [FAILED]: creating .gitconfig", 1)
		time.Sleep(time.Millisecond * 100)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, conf); err != nil {
		spinner.Stop("❌ [FAILED]: creating .gitconfig", 1)
		time.Sleep(time.Millisecond * 100)
		return
	}

	time.Sleep(time.Millisecond * 500)

	err = utils.WriteFiles(".gitconfig", buf.Bytes(), dryRun, spinner)
	if err != nil {
		spinner.Stop("❌ [FAILED]: writing .gitconfig", 1)
		time.Sleep(time.Millisecond * 100)
		return
	}

	*created = append(*created, ".gitconfig")
	spinner.Stop("✅ [CREATED]: .gitconfig", 0)
	time.Sleep(time.Millisecond * 100)
}

func copyGitIgnore(dryRun bool, created *[]string, spinner *tap.Spinner) {
	spinner.Message(("🔍 [SEARCHING]: Looking for .gitignore..."))
	time.Sleep(time.Millisecond * 100)

	sourcePath := ".dotfiles/git/.gitignore"

	data, err := assets.Files.ReadFile(sourcePath)
	if err != nil {
		spinner.Stop(fmt.Sprintf("⚠️  [SKIPPED]: No .gitignore found at: %s", sourcePath), 1)
		time.Sleep(time.Millisecond * 100)
		return
	}

	spinner.Message(fmt.Sprintf("📍 [FOUND]: .gitignore at: %s", sourcePath))
	time.Sleep(time.Millisecond * 500)

	err = utils.WriteFiles(".gitignore", data, dryRun, spinner)
	if err != nil {
		spinner.Stop("❌ [FAILED]: writing .gitignore", 1)
		time.Sleep(time.Millisecond * 100)
		return
	}

	*created = append(*created, ".gitignore")
	spinner.Stop("✅ [CREATED]: .gitignore", 0)
	time.Sleep(time.Millisecond * 100)
}
