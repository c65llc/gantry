// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package cli is the gantry command line. Commands describes every command
// and flag; Run parses a command line against it and runs it. The exit
// status is 0 when the command succeeds cleanly, 1 for findings, and 2 for a
// usage error or a command that could not run.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

// The exit statuses Run returns.
const (
	ExitOK       = 0
	ExitFindings = 1
	ExitUsage    = 2
)

// Flag is one command-line flag. A flag with an Arg takes a value; one
// without is a boolean. A value flag without Repeat may be given once.
type Flag struct {
	Name    string // without the leading dashes
	Arg     string // the value's placeholder; empty for a boolean flag
	Repeat  bool   // whether it may be given more than once
	Summary string
}

// dashed is the flag's name as usage writes it: "-o" for a one-letter
// name, else "--name".
func (f Flag) dashed() string {
	if len(f.Name) == 1 {
		return "-" + f.Name
	}
	return "--" + f.Name
}

// spelling is the flag and its placeholder, such as "--dir D".
func (f Flag) spelling() string {
	s := f.dashed()
	if f.Arg != "" {
		s += " " + f.Arg
	}
	return s
}

// synopsis is the flag as a usage line shows it, such as "[--dir D]".
func (f Flag) synopsis() string {
	s := "[" + f.spelling() + "]"
	if f.Repeat {
		s += "..."
	}
	return s
}

// Command is one gantry command. A command with Subcommands is a group,
// such as new. A group with its own Args can still run directly; an exact
// subcommand name takes precedence. Groups do not nest. A Hidden command
// runs but is left out of the usage.
type Command struct {
	Name        string
	Args        string // the positional arguments as the usage shows them; empty for none
	Summary     string
	Flags       []Flag
	Subcommands []Command
	Hidden      bool
}

// Synopsis is the command as its usage line shows it after
// "gantry [--dir D] ", such as "lint [--json] [--fix] [--strict]".
func (c Command) Synopsis() string {
	parts := []string{c.Name}
	for _, f := range c.Flags {
		parts = append(parts, f.synopsis())
	}
	if c.Args != "" {
		parts = append(parts, c.Args)
	}
	return strings.Join(parts, " ")
}

// GlobalFlags come before the command.
var GlobalFlags = []Flag{
	{Name: "dir", Arg: "D", Summary: "work in directory D (default: the working directory)"},
}

// invocation is one parsed command line.
type invocation struct {
	cmd            Command
	dir            string
	args           []string
	bools          map[string]*bool
	lists          map[string]*[]string
	stdin          io.Reader
	stdout, stderr io.Writer
}

// listValue is a flag that collects every value it is given.
type listValue struct{ values *[]string }

func (l listValue) String() string {
	if l.values == nil { // the zero value, which flag may make to print a default
		return ""
	}
	return strings.Join(*l.values, ",")
}

func (l listValue) Set(s string) error {
	*l.values = append(*l.values, s)
	return nil
}

// stickyWriter remembers the first error a write returns, and fails every
// write after it.
type stickyWriter struct {
	w   io.Writer
	err error
}

func (s *stickyWriter) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.w.Write(p)
	s.err = err
	return n, err
}

// Run runs the command line args, which exclude the program name, and
// returns the exit status. stdin reaches every handler. If
// writing to stdout fails, the command's output is incomplete, so Run
// reports the error and returns 2.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	out := &stickyWriter{w: stdout}
	code := dispatch(args, stdin, out, stderr)
	if out.err != nil {
		_, _ = fmt.Fprintf(stderr, "gantry: writing output: %v\n", out.err)
		return ExitUsage
	}
	return code
}

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	global := flag.NewFlagSet("gantry", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	dir := global.String("dir", ".", "")
	if err := global.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage(stdout)
			return ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "gantry: %v\n", err)
		usage(stderr)
		return ExitUsage
	}
	rest := global.Args()
	if len(rest) == 0 {
		usage(stderr)
		return ExitUsage
	}
	if rest[0] == "help" {
		usage(stdout)
		return ExitOK
	}
	i := slices.IndexFunc(Commands, func(c Command) bool { return c.Name == rest[0] })
	if i < 0 {
		_, _ = fmt.Fprintf(stderr, "gantry: unknown command %s\n", rest[0])
		usage(stderr)
		return ExitUsage
	}
	cmd := Commands[i]
	if len(cmd.Subcommands) > 0 {
		selected, code := subcommand(cmd, rest[1:], stdout, stderr)
		if selected.Name == "" {
			return code
		}
		if selected.Name != cmd.Name {
			rest = rest[1:]
		}
		cmd = selected
	}
	inv := &invocation{
		cmd: cmd, dir: *dir, stdin: stdin, stdout: stdout, stderr: stderr,
		bools: map[string]*bool{}, lists: map[string]*[]string{},
	}
	fs := flag.NewFlagSet(inv.cmd.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for _, f := range inv.cmd.Flags {
		if f.Arg == "" {
			inv.bools[f.Name] = fs.Bool(f.Name, false, f.Summary)
			continue
		}
		values := new([]string)
		inv.lists[f.Name] = values
		fs.Var(listValue{values}, f.Name, f.Summary)
	}
	// Flags may come after the arguments: parse, take one argument, and
	// parse what follows it, until the arguments run out or a "--" ends
	// the flags.
	for args := rest[1:]; ; {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				commandUsage(stdout, inv.cmd)
				return ExitOK
			}
			return inv.usageError("%v", err)
		}
		left := fs.Args()
		if n := len(args) - len(left); n > 0 && args[n-1] == "--" {
			inv.args = append(inv.args, left...)
			break
		}
		if len(left) == 0 {
			break
		}
		inv.args = append(inv.args, left[0])
		args = left[1:]
	}
	for _, f := range inv.cmd.Flags {
		if f.Arg != "" && !f.Repeat && len(*inv.lists[f.Name]) > 1 {
			return inv.usageError("%s given more than once", f.dashed())
		}
	}
	return handlers[inv.cmd.Name](inv)
}

// subcommand resolves the group cmd's subcommand from args, the words after
// the group's name, and returns it named in full ("new ruling"). When
// there is none to run, a group with its own arguments runs directly. Other
// groups print usage and return no command and the corresponding exit status.
func subcommand(cmd Command, args []string, stdout, stderr io.Writer) (Command, int) {
	names := make([]string, len(cmd.Subcommands))
	for i, s := range cmd.Subcommands {
		names[i] = s.Name
	}
	if len(args) > 0 && slices.Contains([]string{"help", "-h", "-help", "--help"}, args[0]) {
		groupUsage(stdout, cmd)
		return Command{}, ExitOK
	}
	problem := "missing subcommand"
	if len(args) > 0 {
		if i := slices.Index(names, args[0]); i >= 0 {
			sub := cmd.Subcommands[i]
			sub.Name = cmd.Name + " " + sub.Name
			return sub, ExitOK
		}
		problem = "unknown subcommand " + args[0]
	}
	if cmd.Args != "" {
		return cmd, ExitOK
	}
	_, _ = fmt.Fprintf(stderr, "gantry %s: %s; use %s\n", cmd.Name, problem, orList(names))
	groupUsage(stderr, cmd)
	return Command{}, ExitUsage
}

// groupUsage writes a group's usage line and its subcommands.
func groupUsage(w io.Writer, cmd Command) {
	var b strings.Builder
	if cmd.Args != "" {
		_, _ = fmt.Fprintf(&b, "usage: gantry [--dir D] %s\n       gantry [--dir D] %s <subcommand>\n\nSubcommands:\n", cmd.Synopsis(), cmd.Name)
	} else {
		_, _ = fmt.Fprintf(&b, "usage: gantry [--dir D] %s <subcommand>\n\nSubcommands:\n", cmd.Name)
	}
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, s := range cmd.Subcommands {
		_, _ = fmt.Fprintf(tw, "  %s\t%s\n", s.Synopsis(), s.Summary)
	}
	_ = tw.Flush()
	_, _ = io.WriteString(w, b.String())
}

// usage writes the full usage.
func usage(w io.Writer) {
	var b strings.Builder
	b.WriteString("Usage: gantry [--dir D] <command> [flags]\n\nCommands:\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, c := range Commands {
		if c.Hidden {
			continue
		}
		if len(c.Subcommands) == 0 || c.Args != "" {
			_, _ = fmt.Fprintf(tw, "  %s\t%s\n", c.Synopsis(), c.Summary)
		}
		for _, s := range c.Subcommands {
			_, _ = fmt.Fprintf(tw, "  %s %s\t%s\n", c.Name, s.Synopsis(), s.Summary)
		}
	}
	_ = tw.Flush()
	b.WriteString("\nFlags:\n")
	writeFlags(&b, GlobalFlags)
	b.WriteString("\nExit status: 0 clean, 1 findings, 2 usage error or no project.\n")
	_, _ = io.WriteString(w, b.String())
}

// commandUsage writes one command's usage line and its flags.
func commandUsage(w io.Writer, c Command) {
	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "usage: gantry [--dir D] %s\n", c.Synopsis())
	if len(c.Flags) > 0 {
		b.WriteString("\n")
		writeFlags(&b, c.Flags)
	}
	_, _ = io.WriteString(w, b.String())
}

// writeFlags writes one aligned line per flag.
func writeFlags(w io.Writer, flags []Flag) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, f := range flags {
		_, _ = fmt.Fprintf(tw, "  %s\t%s\n", f.spelling(), f.Summary)
	}
	_ = tw.Flush()
}

// usageError reports a usage error and the command's usage line.
func (inv *invocation) usageError(format string, args ...any) int {
	_, _ = fmt.Fprintf(inv.stderr, "gantry %s: %s\n", inv.cmd.Name, fmt.Sprintf(format, args...))
	_, _ = fmt.Fprintf(inv.stderr, "usage: gantry [--dir D] %s\n", inv.cmd.Synopsis())
	return ExitUsage
}

// fail reports an error that stopped the command.
func (inv *invocation) fail(err error) int {
	_, _ = fmt.Fprintf(inv.stderr, "gantry: %v\n", err)
	return ExitUsage
}

// noArgs reports a usage error, and returns false, if the command was
// given arguments.
func (inv *invocation) noArgs() bool {
	if len(inv.args) == 0 {
		return true
	}
	inv.usageError("%s takes no arguments", inv.cmd.Name)
	return false
}

// value is the value of the flag name, or "" when it was not given.
func (inv *invocation) value(name string) string {
	if v := *inv.lists[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

// orList joins names as "a, b or c".
func orList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}
