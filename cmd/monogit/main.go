package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/adapters/git"
	"github.com/joaooliveiratech/monogit/internal/adapters/tui"
	"github.com/joaooliveiratech/monogit/internal/pkg/config"
	"github.com/joaooliveiratech/monogit/internal/pkg/logging"
	"github.com/joaooliveiratech/monogit/internal/usecase"
)

var (
	version = "0.4.0"
	commit  = "none"
	date    = "unknown"
)

func main() {
	tui.Version = version

	rootPath := flag.String("path", ".", "Root directory to scan for Git repos")
	interval := flag.Duration("interval", 5*time.Minute, "Auto-fetch interval (e.g. 5m, 10m, 1h)")
	showVersion := flag.Bool("version", false, "Show version information")
	rebaseTodo := flag.String("rebase-todo", "", "Internal: install a prepared rebase todo file (used as GIT_SEQUENCE_EDITOR)")
	flag.Parse()

	if *rebaseTodo != "" {
		if err := installRebaseTodo(*rebaseTodo, flag.Args()); err != nil {
			fmt.Fprintf(os.Stderr, "monogit: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *showVersion {
		fmt.Printf("monogit %s\n", tui.Version)
		fmt.Printf("commit: %s\n", commit)
		fmt.Printf("built at: %s\n", date)
		return
	}

	logging.Init()
	defer logging.Close()

	fetchInterval := *interval
	if fetchInterval <= 0 {
		fetchInterval = 5 * time.Minute
	}

	cfg := config.LoadConfig()
	git.SetConcurrency(cfg.Concurrency)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gitAdapter := git.NewGitCLIAdapterWithContext(ctx)
	gitUseCase := usecase.NewGitUseCase(gitAdapter)

	m := tui.NewModelWithConfig(*rootPath, fetchInterval, gitUseCase, cfg)
	p := tea.NewProgram(&m, tea.WithContext(ctx))

	if _, err := p.Run(); err != nil {
		logging.Error("program exited with error", "error", err)
		fmt.Fprintf(os.Stderr, "monogit: %v\n", err)
		os.Exit(1)
	}
	logging.Info("program exited normally")
}

const maxRebaseTodoBytes = 1 * 1024 * 1024

// installRebaseTodo copies a prepared todo file over the todo file Git passes as
// the final argument. Git invokes GIT_SEQUENCE_EDITOR through a shell, so this
// indirection keeps every user-controlled value out of that shell command.
func installRebaseTodo(source string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("rebase-todo: missing destination file")
	}
	destination := args[len(args)-1]

	srcInfo, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("rebase-todo: inspect prepared todo: %w", err)
	}
	if srcInfo.Mode()&os.ModeSymlink != 0 || !srcInfo.Mode().IsRegular() {
		return fmt.Errorf("rebase-todo: refusing non-regular source file")
	}
	if srcInfo.Size() > maxRebaseTodoBytes {
		return fmt.Errorf("rebase-todo: source file exceeds size limit")
	}

	if dstInfo, err := os.Lstat(destination); err == nil {
		if dstInfo.Mode()&os.ModeSymlink != 0 || !dstInfo.Mode().IsRegular() {
			return fmt.Errorf("rebase-todo: refusing non-regular destination file")
		}
	}

	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("rebase-todo: read prepared todo: %w", err)
	}
	if err := os.WriteFile(destination, data, 0600); err != nil {
		return fmt.Errorf("rebase-todo: write todo: %w", err)
	}
	return nil
}
