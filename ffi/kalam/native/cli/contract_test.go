package main

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func contract(t *testing.T, open func() (phone, error)) {
	t.Helper()

	dir := t.TempDir()
	out := filepath.Join(dir, "out")

	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}

	local := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := ioutil.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}

		return p
	}

	step := func(want int, text string, argv ...string) string {
		t.Helper()

		var buffer bytes.Buffer

		code := run(argv, open, &buffer, &buffer)
		t.Logf("$ openmtp-cli %s  (exit %d)\n%s", strings.Replace(strings.Join(argv, " "), dir, "<tmp>", -1), code, strings.Replace(buffer.String(), dir, "<tmp>", -1))
		if code != want || !strings.Contains(buffer.String(), text) {
			t.Fatalf("%v: exit %d, want %d with %q, got %q", argv, code, want, text, buffer.String())
		}

		return buffer.String()
	}

	const name = "my file ทดสอบ.txt"
	remote := "/box/" + name

	step(0, "", "info")
	step(0, "", "mkdir", "/box/inner")
	step(0, "1 file(s)", "push", local(name, "one"), "/box")
	step(0, remote, "ls", "-r", "/box")
	step(1, "use -f", "push", local(name, "two"), "/box")
	step(0, "1 file(s)", "push", "-f", local(name, "two"), "/box")
	step(0, "1 file(s)", "pull", remote, out)

	if got, err := ioutil.ReadFile(filepath.Join(out, name)); err != nil || string(got) != "two" {
		t.Fatalf("pulled %q, %v", got, err)
	}

	step(1, "folder on one side", "push", "-f", local("inner", "x"), "/box")
	step(0, "", "rename", remote, "b.txt")

	if listing := step(0, "b.txt", "ls", "/box"); strings.Contains(listing, name) {
		t.Fatal(listing)
	}

	step(1, "use -r", "rm", "/box")
	step(1, "storage root", "rm", "-r", "/")
	step(0, "", "rm", "-r", "/box")
	step(1, "not on the phone", "ls", "/box")
}

func TestContractFake(t *testing.T) {
	f := newFake()
	contract(t, func() (phone, error) { return f, nil })
}
