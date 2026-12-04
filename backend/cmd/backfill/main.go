// Command backfill runs one-off and scheduled data population jobs.
//
//	go run ./cmd/backfill <subcommand> [flags]
//
// Each subcommand lives in its own file and registers itself in init().
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"syscall"
)

type command struct {
	usage string
	run   func(ctx context.Context, args []string) error
}

var commands = map[string]command{}

// register adds a subcommand. Call it from an init() in the subcommand's file.
func register(name, usage string, run func(ctx context.Context, args []string) error) {
	if _, dup := commands[name]; dup {
		panic("backfill: duplicate subcommand " + name)
	}
	commands[name] = command{usage: usage, run: run}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: backfill <subcommand> [flags]")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(os.Stderr, "  %-12s %s\n", n, commands[n].usage)
	}
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		printUsage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cmd.run(ctx, os.Args[2:]); err != nil {
		log.Fatalf("backfill %s: %v", os.Args[1], err)
	}
}
