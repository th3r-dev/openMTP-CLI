package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const banner = `   ___  __  __ _____ ____
  / _ \|  \/  |_   _|  _ \
 | | | | |\/| | | | | |_) |
 | |_| | |  | | | | |  __/
  \___/|_|  |_| |_| |_|
`

const examples = `omtp analyze
omtp ls /DCIM/Camera
omtp open /DCIM/Camera/photo.jpg
omtp pull /DCIM/Camera ~/Downloads
omtp push report.pdf /Download
omtp rename /Download/report.pdf final.pdf`

type palette struct{ title, heading, command, dim, warn, reset string }

var ansi = palette{"\033[1;36m", "\033[1m", "\033[32m", "\033[2m", "\033[33m", "\033[0m"}

func colors(w io.Writer) palette {
	if !isTerminal(w) || os.Getenv("NO_COLOR") != "" {
		return palette{}
	}

	return ansi
}

func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" {
		return false
	}

	info, err := file.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func help(w io.Writer, c palette) {
	fmt.Fprintf(w, "%s%s%s\n %sAndroid files from your Mac terminal, over USB%s\n\n", c.title, banner, c.reset, c.dim, c.reset)
	fmt.Fprintf(w, "%sBefore you start%s\n  Plug in the phone, unlock it and choose %sFile transfer%s.\n\n", c.heading, c.reset, c.command, c.reset)
	fmt.Fprintf(w, "%sUsage%s\n  omtp [--storage N] <command>\n  omtp -v, --version   Show the omtp and OpenMTP app versions\n\n%sCommands%s\n", c.heading, c.reset, c.heading, c.reset)

	width := 0
	for _, cmd := range commands {
		if len(cmd.usage) > width {
			width = len(cmd.usage)
		}
	}

	for _, cmd := range commands {
		fmt.Fprintf(w, "  %s%-*s%s  %s\n", c.command, width, cmd.usage, c.reset, cmd.about)
	}

	fmt.Fprintf(w, "\n%sExamples%s\n", c.heading, c.reset)

	for _, line := range strings.Split(examples, "\n") {
		fmt.Fprintf(w, "  %s$%s %s\n", c.dim, c.reset, line)
	}

	fmt.Fprintf(w, "\n%sGood to know%s\n", c.heading, c.reset)
	fmt.Fprintln(w, "  Phone paths start at the storage root: /DCIM, not /sdcard/DCIM.")
	fmt.Fprintf(w, "  %sWarning:%s rm has no undo, and push -f removes the old file first.\n", c.warn, c.reset)
	fmt.Fprintln(w, "  omtp pauses macOS's camera service and resumes it 5 minutes after your")
	fmt.Fprintln(w, "  last command. Until then Photos and Image Capture do not see cameras.")
	fmt.Fprintln(w, "  If OpenMTP holds the phone, omtp closes it first, unless it is copying.")
}

func misuse(w io.Writer, cmd command) {
	if cmd.name == "" {
		fmt.Fprintln(w, "omtp: unknown command or option. Run omtp -h to see them.")

		return
	}

	fmt.Fprintf(w, "omtp: usage: omtp %s\n      %s. Run omtp -h for more.\n", cmd.usage, cmd.about)
}
