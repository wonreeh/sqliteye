package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/wonreeh/sqliteye/internal/db"
	"github.com/wonreeh/sqliteye/internal/tui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sqliteye:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("sqliteye", flag.ContinueOnError)
	themeName := flags.String("theme", "dark", "color theme: dark or light")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: sqliteye [--theme dark|light] <database.db>\n\nBrowse an existing SQLite database in read-only mode.\n\nOptions:")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return errors.New("provide one database file")
	}
	theme, err := tui.ParseTheme(*themeName)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	openCtx, openCancel := context.WithTimeout(ctx, 5*time.Second)
	store, err := db.Open(openCtx, flags.Arg(0))
	openCancel()
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		_ = store.Close()
	}()

	_, err = tea.NewProgram(tui.New(ctx, store, flags.Arg(0), theme), tea.WithContext(ctx)).Run()
	return err
}
