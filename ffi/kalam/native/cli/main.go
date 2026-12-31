package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"os"
	"strings"
)

type options struct {
	storage   int
	force     bool
	recursive bool
	version   bool
	cached    bool
}

type session struct {
	phone phone
	sid   uint32
	opts  options
	args  []string
	out   io.Writer
	log   io.Writer
}

type command struct {
	name     string
	usage    string
	about    string
	min, max int
	flags    string
	run      func(*session) error
}

const unlimited = -1

var commands []command

func init() {
	commands = []command{
		{"info", "info", "Show the connected phone", 0, 0, "", runInfo},
		{"storages", "storages", "Show free space on each storage", 0, 0, "", runStorages},
		{"ls", "ls [-r] [phone-path]", "List a folder on the phone", 0, 1, "r", runList},
		{"analyze", "analyze [--cached] [phone-path]", "Chart what fills the phone", 0, 1, "c", runAnalyze},
		{"open", "open <phone-path>", "Preview a phone file on the Mac", 1, 1, "", runOpen},
		{"pull", "pull [-f] <phone-path>... <mac-folder>", "Copy to the Mac", 2, unlimited, "f", runPull},
		{"push", "push [-f] <mac-path>... <phone-folder>", "Copy to the phone", 2, unlimited, "f", runPush},
		{"mkdir", "mkdir <phone-path>", "Make a folder", 1, 1, "", runMkdir},
		{"rename", "rename <phone-path> <new-name>", "Rename in place", 2, 2, "", runRename},
		{"rm", "rm [-r] <phone-path>...", "Delete for good", 1, unlimited, "r", runRemove},
	}
}

var errUsage = errors.New("usage")

func parse(argv []string) (command, options, []string, error) {
	opts := options{}
	global := flag.NewFlagSet("omtp", flag.ContinueOnError)
	global.SetOutput(ioutil.Discard)
	global.IntVar(&opts.storage, "storage", 1, "")
	global.BoolVar(&opts.version, "v", false, "")
	global.BoolVar(&opts.version, "version", false, "")

	if err := global.Parse(argv); err != nil {
		if err == flag.ErrHelp {
			return command{}, opts, nil, err
		}

		return command{}, opts, nil, errUsage
	}

	if opts.version || global.Arg(0) == "version" {
		return command{}, options{version: true}, nil, nil
	}

	if global.NArg() == 0 || global.Arg(0) == "help" {
		return command{}, opts, nil, flag.ErrHelp
	}

	for _, c := range commands {
		if c.name != global.Arg(0) {
			continue
		}

		set := flag.NewFlagSet(c.name, flag.ContinueOnError)
		set.SetOutput(ioutil.Discard)
		set.IntVar(&opts.storage, "storage", opts.storage, "")

		if strings.Contains(c.flags, "f") {
			set.BoolVar(&opts.force, "f", false, "")
		}

		if strings.Contains(c.flags, "r") {
			set.BoolVar(&opts.recursive, "r", false, "")
		}

		if strings.Contains(c.flags, "c") {
			set.BoolVar(&opts.cached, "cached", false, "")
		}

		var args []string

		for rest := global.Args()[1:]; ; rest = set.Args()[1:] {
			if err := set.Parse(rest); err != nil {
				if err == flag.ErrHelp {
					return c, opts, nil, err
				}

				return c, opts, nil, errUsage
			}

			if set.NArg() == 0 {
				break
			}

			args = append(args, set.Arg(0))
		}

		if len(args) < c.min || (c.max != unlimited && len(args) > c.max) {
			return c, opts, nil, errUsage
		}

		return c, opts, args, nil
	}

	return command{}, opts, nil, errUsage
}

func run(argv []string, open opener, out, errs io.Writer) int {
	c, opts, args, err := parse(argv)
	if err == flag.ErrHelp {
		help(out, colors(out))

		return 0
	}

	if err != nil {
		misuse(errs, c)

		return 2
	}

	if opts.version {
		printVersion(out)

		return 0
	}

	if opts.cached {
		return showSaved(opts.storage, args, out, errs)
	}

	p, err := open()
	if err != nil {
		if errors.Is(err, errHeldByApp) {
			fmt.Fprintf(errs, "omtp: %v.\n", err)
		} else {
			fmt.Fprintf(errs, "omtp: cannot open the phone: %v\nPlug it in, unlock it and choose File transfer. Quit OpenMTP if it is open.\n", err)
		}

		return 1
	}
	defer p.Close()

	s := &session{phone: p, opts: opts, args: args, out: out, log: errs}

	if err := s.selectStorage(); err != nil {
		fmt.Fprintln(errs, err)

		return 1
	}

	if err := c.run(s); err != nil {
		fmt.Fprintf(errs, "%s: %v\n", c.name, err)

		return 1
	}

	return 0
}

func (s *session) selectStorage() error {
	storages, err := s.phone.Storages()
	if err != nil {
		return fmt.Errorf("cannot read storages (is the phone unlocked?): %v", err)
	}

	if s.opts.storage < 1 || s.opts.storage > len(storages) {
		return fmt.Errorf("no storage %d, the phone has %d", s.opts.storage, len(storages))
	}

	s.sid = storages[s.opts.storage-1].id

	return nil
}

func main() {
	log.SetOutput(ioutil.Discard)
	os.Exit(run(os.Args[1:], openPhone, os.Stdout, os.Stderr))
}
