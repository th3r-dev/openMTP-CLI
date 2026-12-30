package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"strings"
)

type options struct {
	storage   int
	force     bool
	recursive bool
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
	min, max int
	flags    string
	run      func(*session) error
}

const unlimited = -1

var commands = []command{
	{"info", "info", 0, 0, "", runInfo},
	{"storages", "storages", 0, 0, "", runStorages},
	{"ls", "ls [-r] [phone-path]", 0, 1, "r", runList},
	{"pull", "pull [-f] <phone-path>... <mac-folder>", 2, unlimited, "f", runPull},
	{"push", "push [-f] <mac-path>... <phone-folder>", 2, unlimited, "f", runPush},
	{"mkdir", "mkdir <phone-path>", 1, 1, "", runMkdir},
	{"rename", "rename <phone-path> <new-name>", 2, 2, "", runRename},
	{"rm", "rm [-r] <phone-path>...", 1, unlimited, "r", runRemove},
}

var errUsage = errors.New("usage")

func usage() string {
	var b strings.Builder

	b.WriteString("openmtp-cli [--storage N] <command>\n\nPaths on the phone start at the storage root, for example /DCIM.\n\n")

	for _, c := range commands {
		fmt.Fprintf(&b, "  %s\n", c.usage)
	}

	return b.String()
}

func parse(argv []string) (command, options, []string, error) {
	opts := options{}
	global := flag.NewFlagSet("openmtp-cli", flag.ContinueOnError)
	global.SetOutput(ioutil.Discard)
	global.IntVar(&opts.storage, "storage", 1, "")

	if err := global.Parse(argv); err != nil || global.NArg() == 0 {
		return command{}, opts, nil, errUsage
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

		var args []string

		for rest := global.Args()[1:]; ; rest = set.Args()[1:] {
			if err := set.Parse(rest); err != nil {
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

func run(argv []string, open func() (phone, error), out, log io.Writer) int {
	c, opts, args, err := parse(argv)
	if err != nil {
		fmt.Fprint(log, usage())

		return 2
	}

	p, err := open()
	if err != nil {
		fmt.Fprintf(log, "cannot open the phone: %v\nUnlock it and choose File transfer. Only one program can use the phone at a time: quit OpenMTP, and on macOS run `killall ptpcamerad` if Apple's camera service holds it.\n", err)

		return 1
	}
	defer p.Close()

	s := &session{phone: p, opts: opts, args: args, out: out, log: log}

	if err := s.selectStorage(); err != nil {
		fmt.Fprintln(log, err)

		return 1
	}

	if err := c.run(s); err != nil {
		fmt.Fprintf(log, "%s: %v\n", c.name, err)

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
	os.Exit(run(os.Args[1:], openPhone, os.Stdout, os.Stderr))
}
