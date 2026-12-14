package ui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/huffmanks/stash/internal/config"
	"github.com/huffmanks/stash/internal/setup"
	"github.com/huffmanks/stash/internal/utils"
	"github.com/yarlson/tap"
)

func RunPrompts(ctx context.Context, dryRun bool, version string) (*config.Config, error) {
	savedConf, _ := config.Load()
	conf := &config.Config{}

	title := fmt.Sprintf("Welcome to stash! [%s]", utils.Style(version, "green"))

	if dryRun {
		title += fmt.Sprintf(" [%s]", utils.Style("DRY_RUN", "cyan"))
	}
	message := DisplayBanner(title, utils.Style("This tool will help you install packages and configure your shell.", "dim"))

	tap.Intro(message)

	step := 1
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		switch step {
		case 1:
			var initialOp *string
			if savedConf.Operation != "" {
				initialOp = &savedConf.Operation
			}

			options := []tap.SelectOption[string]{
				{Value: "install", Label: "Install packages", Hint: "Using your package manager"},
				{Value: "configure", Label: "Configure shell", Hint: ".zshrc, .zprofile, .gitconfig, .gitignore"},
				{Value: "preset", Label: "Download presets", Hint: "ESLint, Prettier, VS Code, etc."},
				{Value: "delete", Label: "Delete backup files", Hint: "~/.config/stash/bak**"},
			}

			conf.Operation = tap.Select(ctx, tap.SelectOptions[string]{
				Message:      "What would you like to do?",
				InitialValue: initialOp,
				Options:      options,
			})

			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			savedConf.Operation = conf.Operation
			savedConf.Save()

			step++
		case 2:
			if conf.Operation == "install" {
				detectedPM := utils.DetectPackageManager()
				var initialPM *string
				if savedConf.PackageManager != "" {
					initialPM = &savedConf.PackageManager
				} else {
					initialPM = &detectedPM
				}
				for {
					conf.PackageManager = tap.Select(ctx, tap.SelectOptions[string]{
						Message:      "Select your package manager:",
						InitialValue: initialPM,
						Options: []tap.SelectOption[string]{
							{Value: "back", Label: "⬅ Back"},
							{Value: "apk", Label: "apk", Hint: "Alpine"},
							{Value: "apt", Label: "apt", Hint: "Debian, Ubuntu"},
							{Value: "dnf", Label: "dnf", Hint: "Fedora, RHEL, AlmaLinux"},
							{Value: "homebrew", Label: "homebrew", Hint: "macOS, Linux"},
							{Value: "macports", Label: "macports", Hint: "macOS"},
							{Value: "pacman", Label: "pacman", Hint: "Arch Linux"},
						},
					})

					if ctx.Err() != nil {
						return nil, ctx.Err()
					}

					if conf.PackageManager == "back" {
						step = 1
						break
					}

					command := utils.ResolvePkgName("binary", conf.PackageManager)
					if !utils.CommandExists(command) {
						tap.Message(utils.Style(
							fmt.Sprintf("❌ [ERROR]: Package manager '%s' was not found in PATH.", conf.PackageManager),
							"orange",
						))
						continue
					}

					step = 5
					break
				}

				if conf.PackageManager == "back" {
					continue
				}
				continue
			}

			if conf.Operation == "configure" {

				if len(savedConf.BuildFiles) > 0 {
					skipConfigure := tap.Confirm(ctx, tap.ConfirmOptions{
						Message:      "Skip ahead and use previously saved configuration settings?",
						InitialValue: savedConf.SkipConfigure,
					})

					if ctx.Err() != nil {
						return nil, ctx.Err()
					}

					conf.SkipConfigure = skipConfigure

					if skipConfigure {
						conf.BuildFiles = savedConf.BuildFiles
						conf.GitName = savedConf.GitName
						conf.GitEmail = savedConf.GitEmail
						conf.GitBranch = savedConf.GitBranch
						conf.SelectedPkgs = savedConf.SelectedPkgs
						step = 5
						continue
					}
				}

				step = 3
				continue
			}

			if conf.Operation == "preset" {
				options := make([]tap.SelectOption[string], 0, len(setup.Presets))

				for key, preset := range setup.Presets {
					options = append(options, tap.SelectOption[string]{
						Value: key,
						Label: preset.Label,
						Hint:  strings.Join(preset.Files, ", "),
					})
				}

				slices.SortFunc(options, func(a, b tap.SelectOption[string]) int {
					return strings.Compare(a.Label, b.Label)
				})

				conf.Presets = tap.MultiSelect(ctx, tap.MultiSelectOptions[string]{
					Message: "What presets would you like to download?",
					Options: options,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				if len(conf.Presets) == 0 {
					fmt.Print("\033[6A\033[J")
					tap.Message(utils.Style("At least one preset must be selected!", "orange"))
					continue
				}

				step = 6
				continue
			}

			if conf.Operation == "delete" {
				conf.Confirm = tap.Confirm(ctx, tap.ConfirmOptions{
					Message:      "Are you sure you want to delete backup files?",
					InitialValue: false,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				if !conf.Confirm {
					tap.Outro(utils.Style("🛑 [ABORTED]: Operation canceled.", "orange"))
					return nil, nil
				}

				step = 7
			}

		case 3:

			options := []tap.SelectOption[string]{
				{Value: ".zshrc", Label: ".zshrc"},
				{Value: ".zprofile", Label: ".zprofile"},
				{Value: ".gitconfig", Label: ".gitconfig", Hint: "Requires name and email"},
				{Value: ".gitignore", Label: ".gitignore"},
			}

			conf.BuildFiles = tap.MultiSelect(ctx, tap.MultiSelectOptions[string]{
				Message:       "What do you want built?",
				Options:       options,
				InitialValues: savedConf.BuildFiles,
			})

			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			if len(conf.BuildFiles) == 0 {
				fmt.Print("\033[6A\033[J")
				tap.Message(utils.Style("At least one file must be selected!", "orange"))
				continue
			}

			step = 4
			continue

		case 4:
			if slices.Contains(conf.BuildFiles, ".gitconfig") {
				conf.GitName = tap.Text(ctx, tap.TextOptions{
					Message:      "Git Name:",
					Placeholder:  "John Doe",
					InitialValue: savedConf.GitName,
					Validate: func(input string) error {
						if strings.TrimSpace(input) == "" {
							return errors.New("Name is required.")
						}
						return nil
					},
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				conf.GitEmail = tap.Text(ctx, tap.TextOptions{
					Message:      "Git Email:",
					Placeholder:  "email@example.com",
					InitialValue: savedConf.GitEmail,
					Validate: func(input string) error {
						if strings.TrimSpace(input) == "" {
							return errors.New("Email is required.")
						}
						if !strings.Contains(input, "@") || !strings.Contains(input, ".") {
							return errors.New("Email is invalid.")
						}
						return nil
					},
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				conf.GitBranch = tap.Text(ctx, tap.TextOptions{
					Message:      "Default Branch:",
					DefaultValue: "main",
					Placeholder:  "main",
					InitialValue: savedConf.GitBranch,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
			step = 5
		case 5:

			if conf.Operation == "configure" && !slices.Contains(conf.BuildFiles, ".zshrc") {
				step = 6
				continue
			}

			categories := map[string][]string{
				"CLI tools": {},
				"Exports":   {"bun", "go", "nvm", "pnpm"},
				"Plugins":   {"fzf", "zsh-autosuggestions", "zsh-syntax-highlighting"},
			}

			if conf.Operation == "install" {
				categories["CLI tools"] = []string{"bat", "croc", "fastfetch", "fd", "ffmpeg", "gh", "git", "jq", "just", "ripgrep", "tree", "uv"}

				if runtime.GOOS == "darwin" {
					categories["CLI tools"] = append(categories["CLI tools"], "lima")
				}
			}

			if runtime.GOOS == "darwin" {
				categories["Exports"] = append(categories["Exports"], "java-android-studio")
			}

			if runtime.GOOS == "linux" || conf.Operation == "configure" {
				categories["Exports"] = append(categories["Exports"], "docker")
			}

			categoryOrder := []string{"CLI tools", "Exports", "Plugins"}

			for _, cat := range categoryOrder {
				pkgs := categories[cat]
				if len(pkgs) == 0 {
					continue
				}

				slices.Sort(pkgs)

				opts := make([]tap.SelectOption[string], len(pkgs))
				for i, p := range pkgs {
					opts[i] = tap.SelectOption[string]{Value: p, Label: p}
				}

				var initial []string

				for _, p := range pkgs {
					if conf.Operation == "configure" && slices.Contains(savedConf.SelectedPkgs, p) {
						initial = append(initial, p)
					}
				}

				selected := tap.MultiSelect(ctx, tap.MultiSelectOptions[string]{
					Message:       "Select " + cat,
					Options:       opts,
					InitialValues: initial,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				conf.SelectedPkgs = append(conf.SelectedPkgs, selected...)

			}

			step = 6
			continue
		case 6:
			headers := []string{"Summary", ""}
			rows := [][]string{
				{"Operation", utils.Style(conf.Operation, "bold", "cyan")},
			}

			if conf.Operation == "install" {
				rows = append(rows, []string{"Package manager", utils.Style(conf.PackageManager, "bold", "cyan")})
			}

			if conf.Operation == "configure" {
				rows = append(rows, []string{"Build files", utils.Style(strings.Join(conf.BuildFiles, ", "), "bold", "cyan")})
			}

			if len(conf.SelectedPkgs) > 0 {
				rows = append(rows, []string{"Packages", utils.Style(strings.Join(conf.SelectedPkgs, ", "), "bold", "cyan")})
			}

			if conf.Operation == "preset" {
				labels := make([]string, 0, len(conf.Presets))

				for _, key := range conf.Presets {
					if preset, ok := setup.Presets[key]; ok {
						labels = append(labels, preset.Label)
					}
				}

				rows = append(rows, []string{
					"Downloading presets",
					utils.Style(strings.Join(labels, ", "), "bold", "cyan"),
				})
			}

			hasPackages := len(conf.SelectedPkgs) > 0
			includesZshrc := slices.Contains(conf.BuildFiles, ".zshrc")

			showSummary := conf.Operation == "preset" ||
				(hasPackages && (conf.Operation == "install" || includesZshrc)) ||
				(conf.Operation == "configure" && !includesZshrc)

			if showSummary {
				tap.Table(headers, rows, tap.TableOptions{
					ShowBorders:   true,
					IncludePrefix: true,
					HeaderStyle:   tap.TableStyleBold,
					HeaderColor:   tap.TableColorGreen,
				})

				conf.Confirm = tap.Confirm(ctx, tap.ConfirmOptions{
					Message:      "Are you sure you want to proceed?",
					InitialValue: conf.SkipConfigure,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				if !conf.Confirm {
					tap.Outro(utils.Style("🛑 [ABORTED]: Operation canceled.", "orange"))
					return nil, nil
				}
			} else {
				var msg string
				if conf.Operation == "install" || (!hasPackages && includesZshrc) {
					msg = utils.Style("No packages selected, do you want to start over?", "orange")
				} else {
					msg = utils.Style("No build files selected, do you want to start over?", "orange")
				}

				conf.StartOver = tap.Confirm(ctx, tap.ConfirmOptions{
					Message:      msg,
					InitialValue: true,
				})

				if ctx.Err() != nil {
					return nil, ctx.Err()
				}

				if !conf.StartOver {
					tap.Outro(utils.Style("🛑 [ABORTED]: Operation canceled.", "orange"))
					return nil, nil
				}

				conf = &config.Config{}
				step = 1
				continue
			}

			step++
		case 7:
			goto end
		}
	}

end:
	if !dryRun {
		if conf.Operation == "install" {
			savedConf.PackageManager = conf.PackageManager
		}
		if conf.Operation == "configure" {
			savedConf.SkipConfigure = conf.SkipConfigure
			savedConf.BuildFiles = conf.BuildFiles

			if slices.Contains(conf.BuildFiles, ".zshrc") {
				savedConf.SelectedPkgs = conf.SelectedPkgs
			}

			if slices.Contains(conf.BuildFiles, ".gitconfig") {
				savedConf.GitName = conf.GitName
				savedConf.GitEmail = conf.GitEmail
				savedConf.GitBranch = conf.GitBranch
			}
		}
		savedConf.Save()
	}

	if dryRun {
		tap.Message(utils.Style("___ [DRY_RUN]: No changes will be made to current files on disk. ___", "orange"))
	}

	return conf, nil
}
