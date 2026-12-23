// Command entropy inspects the Entropy Kubernetes lab and its experiment results.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"sort"
	"syscall"
)

type command struct {
	name, summary, usage string
	run                  func(context.Context, []string, io.Writer, io.Writer) error
}

var commands = map[string]command{}

func register(c command) {
	if _, exists := commands[c.name]; exists {
		panic("duplicate command: " + c.name)
	}
	commands[c.name] = c
}

func init() {
	register(command{name: "version", usage: "version", summary: "Show the CLI version and build revision", run: func(_ context.Context, args []string, out, _ io.Writer) error {
		if len(args) != 0 {
			return usageErrorf("version takes no arguments")
		}
		info, _ := debug.ReadBuildInfo()
		_, err := fmt.Fprintln(out, buildVersion(info))
		return err
	}})
}

var buildRevision string

func buildVersion(info *debug.BuildInfo) string {
	version := "(devel)"
	var revision, dirty string
	if info != nil {
		if info.Main.Version != "" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = " " + s.Value
			case "vcs.modified":
				if s.Value == "true" {
					dirty = " (modified)"
				}
			}
		}
	}
	if revision == "" && buildRevision != "" {
		revision = " " + buildRevision
	}
	return "entropy " + version + revision + dirty
}

type usageError struct{ error }

func usageErrorf(format string, args ...any) error {
	return usageError{fmt.Errorf(format, args...)}
}

func helpFlag(arg string) bool { return arg == "--help" || arg == "-h" }

func help(out io.Writer) {
	fmt.Fprintln(out, "Entropy — Kubernetes chaos engineering lab\n\nUsage: entropy <command> [arguments]\n\nCommands:")
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(out, "  %-14s %s\n", name, commands[name].summary)
	}
	fmt.Fprintln(out, "\nRun 'entropy help <command>' for usage.")
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 0 || len(args) == 1 && (helpFlag(args[0]) || args[0] == "help") {
		help(out)
		return 0
	}
	if args[0] == "help" {
		if len(args) != 2 {
			fmt.Fprintln(errOut, "Usage: entropy help <command>")
			return 2
		}
		args = []string{args[1], "--help"}
	}
	if args[0] == "--version" {
		args[0] = "version"
	}
	c, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(errOut, "entropy: unknown command %q\n", args[0])
		help(errOut)
		return 2
	}
	if len(args) == 2 && helpFlag(args[1]) {
		fmt.Fprintf(out, "Usage: entropy %s\n\n%s\n", c.usage, c.summary)
		return 0
	}
	if err := c.run(ctx, args[1:], out, errOut); err != nil {
		fmt.Fprintf(errOut, "entropy %s: %v\n", c.name, err)
		var usage usageError
		if errors.As(err, &usage) {
			fmt.Fprintf(errOut, "Usage: entropy %s\n", c.usage)
			return 2
		}
		return 1
	}
	return 0
}

func main() {
	signals := []os.Signal{syscall.SIGTERM}
	if len(os.Args) > 1 && os.Args[1] == "tui" {
		signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	} else {
		signals = append(signals, os.Interrupt)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
