package main

import (
	"bytes"
	"errors"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type fake struct {
	files   map[string]bool
	ids     map[string]uint32
	data    map[uint32][]byte
	next    uint32
	ignores bool
	sent    []string
}

func newFake(paths ...string) *fake {
	f := &fake{files: map[string]bool{}, ids: map[string]uint32{}, data: map[uint32][]byte{}}
	f.add("/", true)

	for _, p := range paths {
		isDir := strings.HasSuffix(p, "/")
		clean := path.Clean(p)

		for dir := path.Dir(clean); dir != "/"; dir = path.Dir(dir) {
			f.add(dir, true)
		}

		f.add(clean, isDir)
	}

	return f
}

func (f *fake) add(p string, isDir bool) {
	if _, ok := f.files[p]; !ok {
		f.next++
		f.ids[p] = f.next
	}

	f.files[p] = isDir
}

func (f *fake) lookup(p string) (string, bool) {
	for k := range f.files {
		if strings.EqualFold(k, p) {
			return k, true
		}
	}

	return "", false
}

func (f *fake) Info() (string, error) { return "acme phone", nil }
func (f *fake) Storages() ([]storage, error) {
	return []storage{{id: 7, name: "Internal", free: 1536, total: 2048}}, nil
}
func (f *fake) Close() {}

func (f *fake) Stat(_ uint32, p string) (*entry, error) {
	k, ok := f.lookup(p)
	if !ok {
		return nil, errNotFound
	}

	return &entry{id: f.ids[k], name: path.Base(k), path: k, isDir: f.files[k]}, nil
}

func (f *fake) List(sid uint32, p string, recursive bool) ([]entry, error) {
	var keys []string

	for k := range f.files {
		under := strings.HasPrefix(k, strings.TrimSuffix(p, "/")+"/") && k != p
		if under && (recursive || path.Dir(k) == p) {
			keys = append(keys, k)
		}
	}

	sort.Strings(keys)

	var result []entry

	for _, k := range keys {
		e, _ := f.Stat(sid, k)
		result = append(result, *e)
	}

	return result, nil
}

func (f *fake) Mkdir(_ uint32, p string) error {
	for ; p != "/"; p = path.Dir(p) {
		f.add(p, true)
	}

	return nil
}

func (f *fake) Delete(id uint32) error {
	if f.ignores {
		return nil
	}

	for k, v := range f.ids {
		if v != id {
			continue
		}

		for other := range f.files {
			if other == k || strings.HasPrefix(other, k+"/") {
				delete(f.files, other)
				delete(f.ids, other)
			}
		}
	}

	return nil
}

func (f *fake) Rename(_ uint32, p, name string) error {
	if f.ignores {
		return nil
	}

	k, _ := f.lookup(p)
	target := path.Join(path.Dir(k), name)
	id, isDir := f.ids[k], f.files[k]
	delete(f.files, k)
	delete(f.ids, k)
	f.files[target], f.ids[target] = isDir, id

	return nil
}

func (f *fake) Push(_ uint32, sources []string, dest string, progress func(string)) (int64, error) {
	for _, s := range sources {
		f.sent = append(f.sent, s)
		target := path.Join(dest, filepath.Base(s))
		f.add(target, false)

		data, err := ioutil.ReadFile(s)
		if err != nil {
			return 0, err
		}

		f.data[f.ids[target]] = data
		progress(target)
	}

	return int64(len(sources)), nil
}

func (f *fake) Pull(_ uint32, sources []string, dest string, _ func(string)) (int64, error) {
	for _, s := range sources {
		f.sent = append(f.sent, s)

		if k, _ := f.lookup(s); !f.files[k] {
			if err := ioutil.WriteFile(filepath.Join(dest, path.Base(s)), f.data[f.ids[k]], 0o644); err != nil {
				return 0, err
			}
		}
	}

	return int64(len(sources)), nil
}

func runFake(f *fake, argv ...string) (int, string) {
	var out bytes.Buffer

	code := run(argv, func() (phone, error) { return f, nil }, &out, &out)

	return code, out.String()
}

func expect(t *testing.T, f *fake, want int, text string, argv ...string) {
	t.Helper()

	code, out := runFake(f, argv...)
	if code != want || !strings.Contains(out, text) {
		t.Fatalf("%v: exit %d, want %d with %q, got %q", argv, code, want, text, out)
	}
}

func has(f *fake, p string) bool {
	_, ok := f.lookup(p)

	return ok
}

func write(t *testing.T, p string) string {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := ioutil.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestUsageC1C2(t *testing.T) {
	for _, argv := range [][]string{{}, {"nope"}, {"mkdir"}, {"pull", "/a"}, {"ls", "/a", "/b"}, {"info", "-r"}} {
		expect(t, newFake(), 2, "openmtp-cli", argv...)
	}
}

func TestOpenAndStorageC3C4C5(t *testing.T) {
	var out bytes.Buffer

	code := run([]string{"ls"}, func() (phone, error) { return nil, errors.New("busy") }, &out, &out)
	if code != 1 || !strings.Contains(out.String(), "quit OpenMTP") {
		t.Fatal(code, out.String())
	}

	expect(t, newFake(), 1, "no storage 9", "--storage", "9", "ls")
	expect(t, newFake(), 1, "no storage 0", "ls", "--storage", "0")
	expect(t, newFake(), 0, "acme phone", "info")
	expect(t, newFake(), 0, "1.5 KB free of 2.0 KB", "storages")
}

func TestListC6(t *testing.T) {
	f := newFake("/DCIM/a.jpg", "/DCIM/sub/b.jpg", "/empty/")
	expect(t, f, 0, "a.jpg", "ls", "DCIM")
	expect(t, f, 0, "/DCIM/sub/b.jpg", "ls", "/DCIM", "-r")
	expect(t, f, 1, "not on the phone", "ls", "/sdcard")

	if _, out := runFake(f, "ls", "/empty"); out != "" {
		t.Fatal(out)
	}
}

func TestPushC7C8(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"))
	write(t, filepath.Join(dir, "b.txt"))

	previous, _ := os.Getwd()
	defer os.Chdir(previous)

	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	f := newFake("/Download/")
	expect(t, f, 0, "2 file(s)", "push", "a.txt", "b.txt", "/Download")

	for _, s := range f.sent {
		if !filepath.IsAbs(s) {
			t.Fatal("relative source reached the library", s)
		}
	}

	expect(t, f, 1, "use -f", "push", "a.txt", "/Download")
	expect(t, f, 0, "1 file(s)", "push", "-f", "a.txt", "/Download")
	expect(t, f, 0, "1 file(s)", "push", "a.txt", "/Download", "-f")
}

func TestPushTypeClashC9(t *testing.T) {
	dir := t.TempDir()
	file := write(t, filepath.Join(dir, "DCIM"))
	nested := filepath.Dir(filepath.Dir(write(t, filepath.Join(dir, "tree", "album", "inner"))))

	f := newFake("/DCIM/a.jpg", "/x/tree/album/inner/keep.jpg")
	expect(t, f, 1, "folder on one side", "push", "-f", file, "/")
	expect(t, f, 1, "folder on one side", "push", "-f", nested, "/x")

	if len(f.sent) != 0 {
		t.Fatal(f.sent)
	}
}

func TestPushRejectsC10(t *testing.T) {
	dir := t.TempDir()
	one := write(t, filepath.Join(dir, "one", "same.txt"))
	two := write(t, filepath.Join(dir, "two", "same.txt"))
	link := filepath.Join(dir, "link")

	if err := os.Symlink(one, link); err != nil {
		t.Fatal(err)
	}

	f := newFake("/Download/", "/note.txt")
	expect(t, f, 1, "no such file", "push", one, filepath.Join(dir, "gone"), "/Download")
	expect(t, f, 1, "symlink", "push", link, "/Download")
	expect(t, f, 1, "both named", "push", one, two, "/Download")
	expect(t, f, 1, "never copied", "push", write(t, filepath.Join(dir, ".DS_Store")), "/Download")
	expect(t, f, 1, "not a folder", "push", one, "/note.txt")

	if len(f.sent) != 0 {
		t.Fatal(f.sent)
	}
}

func TestPullC11C12(t *testing.T) {
	dir := t.TempDir()
	f := newFake("/DCIM/a.jpg", "/DCIM/empty/")

	expect(t, f, 0, "1 file(s)", "pull", "/DCIM/a.jpg", dir)
	expect(t, f, 1, "use -f", "pull", "/DCIM/a.jpg", dir)
	expect(t, f, 0, "1 file(s)", "pull", "-f", "/DCIM/a.jpg", dir)
	expect(t, f, 0, "copied", "pull", "/DCIM/empty", dir)

	if info, err := os.Stat(filepath.Join(dir, "empty")); err != nil || !info.IsDir() {
		t.Fatal("empty folder not created", err)
	}

	expect(t, f, 1, "whole storage", "pull", "/", dir)
	expect(t, f, 1, "not on the phone", "pull", "/nope", dir)
	expect(t, f, 1, "not a folder", "pull", "/DCIM/a.jpg", filepath.Join(dir, "missing"))
}

func TestMkdirRenameC13C14(t *testing.T) {
	f := newFake("/a/one.txt", "/a/two.txt")
	expect(t, f, 0, "", "mkdir", "/a/b/c")
	expect(t, f, 0, "", "mkdir", "/a/b/c")
	expect(t, f, 1, "already exists", "rename", "/a/one.txt", "two.txt")
	expect(t, f, 1, "plain file name", "rename", "/a/one.txt", "x/y")
	expect(t, f, 1, "storage root", "rename", "/", "x")
	expect(t, f, 0, "", "rename", "/a/one.txt", "ONE.txt")
	expect(t, f, 0, "", "rename", "/a/ONE.txt", "three.txt")

	if !has(f, "/a/b/c") || !has(f, "/a/three.txt") || has(f, "/a/one.txt") {
		t.Fatal(f.files)
	}
}

func TestRemoveC15C16(t *testing.T) {
	f := newFake("/a/one.txt", "/b/two.txt")
	expect(t, f, 1, "storage root", "rm", "-r", "/")
	expect(t, f, 1, "storage root", "rm", "-r", "/a/..")
	expect(t, f, 1, "storage root", "rm", "-r", "")
	expect(t, f, 1, "not on the phone", "rm", "/a/one.txt", "/nope")
	expect(t, f, 1, "use -r", "rm", "/a/one.txt", "/b")

	if !has(f, "/a/one.txt") || !has(f, "/b/two.txt") {
		t.Fatal("deleted after a refusal", f.files)
	}

	expect(t, f, 0, "", "rm", "/a/one.txt")
	expect(t, f, 0, "", "rm", "-r", "/b", "/b/two.txt")

	if has(f, "/a/one.txt") || has(f, "/b") {
		t.Fatal(f.files)
	}
}

func TestSilentFailureC17(t *testing.T) {
	f := newFake("/a.txt")
	f.ignores = true
	expect(t, f, 1, "did not delete", "rm", "/a.txt")
	expect(t, f, 1, "did not rename", "rename", "/a.txt", "b.txt")
}
