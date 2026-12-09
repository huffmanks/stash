package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/huffmanks/stash/internal/config"
	"github.com/huffmanks/stash/internal/setup"
	"github.com/huffmanks/stash/internal/ui"
	"github.com/huffmanks/stash/internal/utils"
	"github.com/yarlson/tap"
	"golang.org/x/term"
)

func main() {
	os.Exit(runMain())
}

func runMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer restoreTerminal()

	if err := run(ctx); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			tap.Outro(utils.Style("🛑 [ABORTED]: Operation canceled.", "orange"))
			return 130
		}

		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}

	return 0
}

func restoreTerminal() {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return
	}

	cmd := exec.Command("stty", "sane")
	cmd.Stdin = os.Stdin
	_ = cmd.Run()

	fmt.Fprint(os.Stdout, "\x1b[?25h")
}

func run(ctx context.Context) error {

	dryRun := flag.Bool("dry-run", false, "Run without making changes")
	flag.BoolVar(dryRun, "d", false, "Run without making changes (shorthand)")

	showVersion := flag.Bool("version", false, "Show version")
	flag.BoolVar(showVersion, "v", false, "Show version (shorthand)")

	flag.Usage = func() {
		fmt.Println("Usage: stash [command] [flags]")
		fmt.Println("\nCommands:")
		fmt.Println("  (default)   Run setup and configuration")
		fmt.Println("  update      Update stash to the latest version")
		fmt.Println("  uninstall   Remove stash and configs")
		fmt.Println("  version     Show version information")
		fmt.Println("  help        Show this help menu")
		fmt.Println("\nFlags:")
		flag.PrintDefaults()
	}

	flag.Parse()
	args := flag.Args()
	command := ""

	if len(args) > 0 {
		command = args[0]
	}

	latest := utils.GetLatestVersion(config.Version)

	if *showVersion || command == "version" {
		title := fmt.Sprintf("Current version: [%s]", utils.Style(config.Version, "bold", "green"))
		description := fmt.Sprintf(utils.Style("Latest version: [%s]", "bold"), utils.Style(latest, "bold", "cyan"))
		banner := ui.DisplayBanner(title, description)

		utils.HandleVersion(banner)
		return nil
	}

	switch command {
	case "update":
		updateCmd := flag.NewFlagSet("update", flag.ExitOnError)
		force := updateCmd.Bool("force", false, "Force reinstall")
		updateCmd.BoolVar(force, "f", false, "Force reinstall (shorthand)")

		updateCmd.Parse(args[1:])

		description := fmt.Sprintf("Current version: [%s]", utils.Style(config.Version, "bold", "green"))
		banner := ui.DisplayBanner("Update", description)

		return utils.HandleUpdate(ctx, banner, *force, config.Version, latest)

	case "uninstall":
		title := fmt.Sprintf("Uninstalling stash: [%s]", utils.Style(config.Version, "bold", "green"))
		banner := ui.DisplayBanner(title, utils.Style("This will remove the binary from your system.", "dim"))
		return utils.HandleUninstall(ctx, banner)

	case "help":
		flag.Usage()

	case "":
		conf, err := ui.RunPrompts(ctx, *dryRun, config.Version)
		if err != nil {
			return err
		}

		if conf == nil {
			return nil
		}

		return setup.ExecuteSetup(ctx, conf, *dryRun)

	default:
		return fmt.Errorf("unknown command: %s", command)
	}

	return nil
}
