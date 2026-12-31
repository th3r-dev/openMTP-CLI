package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
)

var previewKinds = map[string]bool{"Videos": true, "Photos": true, "Audio": true, "Documents": true}

var preview = func(file string) error { return exec.Command("open", file).Run() }

func runOpen(s *session) error {
	source := phonePath(s.args[0])

	e, err := s.require(source)
	if err != nil {
		return err
	}

	if e.isDir {
		return fmt.Errorf("%s is a folder, use ls", source)
	}

	if !plainName(e.name) || !previewKinds[kindOf(e.name)] {
		return fmt.Errorf("only photos, videos, audio and documents can be opened, use pull for %s", source)
	}

	dir, err := ioutil.TempDir("", "omtp-open-")
	if err != nil {
		return err
	}

	local := filepath.Join(dir, e.name)
	fmt.Fprintf(s.log, "Copying %s\n", size(e.size))

	if err := s.fetch(download{*e, source, local}); err != nil {
		os.RemoveAll(dir)

		return fmt.Errorf("%s: %v", source, err)
	}

	fmt.Fprintln(s.out, local)

	return preview(local)
}
