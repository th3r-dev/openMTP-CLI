package main

import (
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	storageWait  = 90 * time.Second
	storageRetry = 2 * time.Second
)

type adbPhone struct {
	serial, base string
	paths        map[uint32]string
}

func quote(s string) string {
	return "'" + strings.Replace(s, "'", `'\''`, -1) + "'"
}

func (a *adbPhone) adb(args ...string) (string, error) {
	out, err := exec.Command("adb", append([]string{"-s", a.serial}, args...)...).CombinedOutput()
	if err != nil {
		err = fmt.Errorf("adb %v: %v: %s", args, err, out)
	}

	return strings.TrimSpace(string(out)), err
}

func (a *adbPhone) done(command string) error {
	out, err := a.adb("shell", command+" && echo done")
	if err == nil && !strings.HasSuffix(out, "done") {
		err = fmt.Errorf("%s: %s", command, out)
	}

	return err
}

func (a *adbPhone) full(p string) string { return path.Join(a.base, p) }

func (a *adbPhone) Info() (string, error) { return a.adb("shell", "getprop ro.product.model") }

func (a *adbPhone) Storages() ([]storage, error) {
	return []storage{{id: 1, name: a.base}}, nil
}

func (a *adbPhone) Stat(_ uint32, p string) (*entry, error) {
	out, err := a.adb("shell", "stat -c '%F|%s|%Y|%i' "+quote(a.full(p)))
	if strings.Contains(out, "No such file") {
		return nil, errNotFound
	}

	if err != nil {
		return nil, err
	}

	fields := strings.Split(out, "|")
	if len(fields) != 4 {
		return nil, fmt.Errorf("unexpected stat output %q", out)
	}

	bytes, _ := strconv.ParseInt(fields[1], 10, 64)
	seconds, _ := strconv.ParseInt(fields[2], 10, 64)
	inode, err := strconv.ParseUint(fields[3], 10, 64)
	if err != nil {
		return nil, err
	}

	id := uint32(inode)
	a.paths[id] = p

	return &entry{id, path.Base(p), p, bytes, fields[0] == "directory", time.Unix(seconds, 0)}, nil
}

func (a *adbPhone) List(sid uint32, p string, recursive bool) ([]entry, error) {
	command := "find " + quote(a.full(p)) + " -mindepth 1"
	if !recursive {
		command += " -maxdepth 1"
	}

	out, err := a.adb("shell", command)
	if err != nil {
		return nil, err
	}

	var result []entry

	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimRight(line, "\r"); line == "" {
			continue
		}

		e, err := a.Stat(sid, strings.TrimPrefix(line, a.base))
		if err != nil {
			return nil, err
		}

		result = append(result, *e)
	}

	return result, nil
}

func (a *adbPhone) Mkdir(_ uint32, p string) error { return a.done("mkdir -p " + quote(a.full(p))) }

func (a *adbPhone) Delete(id uint32) error { return a.done("rm -rf " + quote(a.full(a.paths[id]))) }

func (a *adbPhone) Rename(_ uint32, p, name string) error {
	return a.done("mv " + quote(a.full(p)) + " " + quote(a.full(path.Join(path.Dir(p), name))))
}

func (a *adbPhone) Push(_ uint32, sources []string, dest string, progress func(string)) (int64, error) {
	for _, source := range sources {
		if _, err := a.adb("push", source, a.full(dest)+"/"); err != nil {
			return 0, err
		}

		progress(source)
	}

	return int64(len(sources)), nil
}

func (a *adbPhone) Fetch(id uint32, out io.Writer) error {
	dir, err := ioutil.TempDir("", "omtp")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	local := filepath.Join(dir, "file")
	if _, err := a.adb("pull", a.full(a.paths[id]), local); err != nil {
		return err
	}

	data, err := ioutil.ReadFile(local)
	if err != nil {
		return err
	}

	_, err = out.Write(data)

	return err
}

func (a *adbPhone) Close() {}

func TestContractADB(t *testing.T) {
	serial := os.Getenv("OPENMTP_ADB")
	if serial == "" {
		t.Skip("set OPENMTP_ADB to an adb serial: tinydroid, an emulator or a phone")
	}

	a := &adbPhone{serial: serial, base: fmt.Sprintf("/sdcard/openmtp-cli-test-%d", time.Now().UnixNano()), paths: map[uint32]string{}}

	if err := a.done("mkdir " + quote(a.base)); err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := a.done("rm -rf " + quote(a.base)); err != nil {
			t.Error(err)
		}
	}()

	a.awaitStorage(t)
	contract(t, func() (phone, error) { return a, nil })
}

func (a *adbPhone) awaitStorage(t *testing.T) {
	t.Helper()

	probe := filepath.Join(t.TempDir(), "probe")
	if err := ioutil.WriteFile(probe, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	for attempt, deadline := 1, time.Now().Add(storageWait); ; attempt++ {
		_, err := a.adb("push", probe, a.base+"/probe")
		if err == nil {
			t.Logf("storage writable after %d attempt(s)", attempt)

			break
		}

		if time.Now().After(deadline) {
			t.Fatal(err)
		}

		time.Sleep(storageRetry)
	}

	if err := a.done("rm " + quote(a.base+"/probe")); err != nil {
		t.Fatal(err)
	}
}

func (a *adbPhone) Snapshot(sid uint32, _ func(string)) ([]entry, error) {
	return a.List(sid, root, true)
}
