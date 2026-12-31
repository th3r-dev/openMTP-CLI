package main

import (
	"bytes"
	"errors"
	"io"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type fake struct {
	files   map[string]bool
	ids     map[string]uint32
	data    map[uint32][]byte
	next    uint32
	ignores bool
	short   bool
	alias   map[uint32]string
	sent    []string
}

func newFake(paths ...string) *fake {
	f := &fake{files: map[string]bool{}, ids: map[string]uint32{}, data: map[uint32][]byte{}, alias: map[uint32]string{}}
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

	return &entry{id: f.ids[k], name: path.Base(k), path: k, size: int64(len(f.data[f.ids[k]])), isDir: f.files[k]}, nil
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
		if name, ok := f.alias[e.id]; ok {
			e.name = name
		}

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

func (f *fake) Fetch(id uint32, out io.Writer) error {
	data := f.data[id]
	if f.short {
		data = data[:len(data)/2]
	}

	_, err := out.Write(data)

	return err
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
	for _, argv := range [][]string{{"nope"}, {"mkdir"}, {"pull", "/a"}, {"ls", "/a", "/b"}, {"info", "-r"}, {"--bad"}} {
		expect(t, newFake(), 2, "omtp -h", argv...)
	}
}

func TestOpenAndStorageC3C4C5(t *testing.T) {
	var out bytes.Buffer

	code := run([]string{"ls"}, func() (phone, error) { return nil, errors.New("busy") }, &out, &out)
	if code != 1 || !strings.Contains(out.String(), "Quit OpenMTP") {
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

func TestPullUnsafeNameC18(t *testing.T) {
	for _, name := range []string{"../../DCIM../.zshrc", "..", ".", "", "a/b"} {
		dir := t.TempDir()
		dest := filepath.Join(dir, "dl")
		victim := write(t, filepath.Join(dir, ".zshrc"))

		if err := os.Mkdir(dest, 0o755); err != nil {
			t.Fatal(err)
		}

		f := newFake("/DCIM/Camera/a.jpg", "/DCIM/Camera/sub/evil")
		f.alias[f.ids["/DCIM/Camera/sub/evil"]] = name
		f.data[f.ids["/DCIM/Camera/sub/evil"]] = []byte("owned")

		expect(t, f, 1, "unsafe file name", "pull", "-f", "/DCIM/Camera", dest)

		if got, err := ioutil.ReadFile(victim); err != nil || string(got) != "x" {
			t.Fatalf("%q overwrote a file outside the folder: %q %v", name, got, err)
		}

		if left, _ := ioutil.ReadDir(dest); len(left) != 0 {
			t.Fatal("something was copied", left)
		}
	}
}

func TestPullKeepsOldFileC19(t *testing.T) {
	dir := t.TempDir()
	old := write(t, filepath.Join(dir, "a.bin"))

	f := newFake("/a.bin", "/Twins/Photo.jpg")
	f.data[f.ids["/a.bin"]] = []byte("0123456789")
	f.short = true
	expect(t, f, 1, "got 5 of 10 bytes", "pull", "-f", "/a.bin", dir)

	if got, _ := ioutil.ReadFile(old); string(got) != "x" {
		t.Fatalf("a short download replaced the file: %q", got)
	}

	if left, _ := ioutil.ReadDir(dir); len(left) != 1 {
		t.Fatal("temp file left behind", left)
	}

	f.add("/Twins/photo.jpg", false)
	expect(t, f, 1, "both named", "pull", "/Twins", dir)
}

func TestHelpC20(t *testing.T) {
	for _, argv := range [][]string{{}, {"-h"}, {"--help"}, {"help"}, {"rm", "-h"}, {"--storage", "2", "ls", "--help"}} {
		code, out := runFake(newFake(), argv...)
		if code != 0 || !strings.Contains(out, banner) || strings.Contains(out, "\033[") {
			t.Fatal(argv, code, out)
		}

		for _, c := range commands {
			if !strings.Contains(out, c.usage) || !strings.Contains(out, c.about) {
				t.Fatal("help is missing", c.name)
			}
		}

		for _, line := range strings.Split(out, "\n") {
			if len(line) > 80 {
				t.Fatal("wider than 80 columns:", line)
			}
		}
	}

	var colored bytes.Buffer

	help(&colored, ansi)

	if !strings.Contains(colored.String(), ansi.warn+"Warning:") {
		t.Fatal(colored.String())
	}
}

func TestConnectC21(t *testing.T) {
	cases := []struct {
		name                    string
		failures                int
		message                 string
		holds                   bool
		opened, freed, released int
		connected               bool
	}{
		{"free at once", 0, "", false, 1, 0, 0, true},
		{"camera service holds it", 0, "", true, 1, 1, 0, true},
		{"busy once", 1, "busy", false, 2, 0, 0, true},
		{"busy once, camera service there", 1, "busy", true, 2, 2, 0, true},
		{"no phone plugged in", 9, "no MTP devices found", false, 1, 0, 0, false},
		{"still busy", 9, "busy", true, 1 + connectTries, 1 + connectTries, 1 + connectTries, false},
	}

	for _, c := range cases {
		opened, freed, released := 0, 0, 0
		open := func() (phone, error) {
			opened++
			if opened <= c.failures {
				return nil, errors.New(c.message)
			}

			return newFake(), nil
		}
		free := func() (func(), bool) {
			freed++

			return func() { released++ }, true
		}

		p, err := connect(open, free, func() bool { return c.holds })
		if err == nil {
			p.Close()
		}

		if (err == nil) != c.connected || opened != c.opened || freed != c.freed || released != c.released {
			t.Fatal(c.name, err, opened, freed, released)
		}
	}
}

func TestHeldByOpenMTPC22(t *testing.T) {
	const registry = `  | |   "UsbExclusiveOwner" = "pid 29171, OpenMTP Helper ("
  | |   "UsbExclusiveOwner" = "pid 746, ptpcamerad"`
	paths := map[string]string{
		"29171": "/Applications/OpenMTP.app/Contents/Frameworks/OpenMTP Helper (Renderer).app/Contents/MacOS/OpenMTP Helper (Renderer)",
		"746":   "/usr/libexec/ptpcamerad",
	}
	pathOf := func(pid string) string { return paths[pid] }

	if got := appHolder(registry, pathOf); got != "29171" {
		t.Fatal("OpenMTP not seen", got)
	}

	paths["29171"] = "/opt/homebrew/Cellar/omtp/0.1.3/bin/omtp"

	if appHolder(registry, pathOf) != "" || appHolder("", pathOf) != "" {
		t.Fatal("seen where there is none")
	}
}

func TestCopyingC24(t *testing.T) {
	const home = "/Users/someone"
	idle := "p1\nfcwd\ntDIR\nn/\nftxt\ntREG\nn/opt/lib.dylib\nf3\ntREG\nn/Applications/OpenMTP.app/Contents/Resources/app.asar\n" +
		"f4\ntREG\nn" + home + "/Library/Application Support/OpenMTP/log\nf5\ntCHR\nn/dev/null\n"

	if hasUserFiles(idle, home) {
		t.Fatal("idle app seen as copying")
	}

	for _, path := range []string{home + "/Downloads/film.mp4", "/Volumes/disk/photo.jpg"} {
		if !hasUserFiles(idle+"f9\ntREG\nn"+path+"\n", home) {
			t.Fatal("copy not seen", path)
		}
	}
}

func TestTakeOverC25(t *testing.T) {
	cases := []struct {
		name           string
		holder         string
		copying, quits bool
		quit, opened   int
		message        string
	}{
		{"nobody holds it", "", false, true, 0, 1, ""},
		{"app is idle", "7", false, true, 1, 1, ""},
		{"app is copying", "7", true, true, 0, 0, "when the copy is done"},
		{"app will not quit", "7", false, false, 1, 0, "did not quit"},
	}

	for _, c := range cases {
		quit, opened, freed := 0, 0, 0
		open := takeOver(func() (phone, error) {
			opened++

			return newFake(), nil
		}, func() string { return c.holder }, func(string) bool { return c.copying }, func() bool {
			quit++

			return c.quits
		})
		free := func() (func(), bool) {
			freed++

			return func() {}, true
		}

		var out bytes.Buffer

		code := run([]string{"info"}, func() (phone, error) { return connect(open, free, func() bool { return false }) }, &out, &out)
		if quit != c.quit || opened != c.opened || freed != 0 || (code == 0) != (c.message == "") || !strings.Contains(out.String(), c.message) || strings.Contains(out.String(), "Plug it in") {
			t.Fatal(c.name, code, quit, opened, freed, out.String())
		}
	}
}

func TestVersionC23(t *testing.T) {
	plist := filepath.Join(t.TempDir(), "Info.plist")
	xml := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleShortVersionString</key><string>9.9.9</string></dict></plist>`

	if err := ioutil.WriteFile(plist, []byte(xml), 0o600); err != nil {
		t.Fatal(err)
	}

	missing := plist + ".missing"

	if got := appVersion([]string{missing, plist}); got != "9.9.9" {
		t.Fatal(got)
	}

	if got := appVersion([]string{missing}); got != "not installed" {
		t.Fatal(got)
	}

	for _, argv := range [][]string{{"-v"}, {"--version"}, {"version"}} {
		var out bytes.Buffer

		opened := 0
		code := run(argv, func() (phone, error) {
			opened++

			return newFake(), nil
		}, &out, &out)

		if code != 0 || opened != 0 || !strings.HasPrefix(out.String(), "omtp    "+version+"\nOpenMTP ") {
			t.Fatal(argv, code, opened, out.String())
		}
	}
}

func (f *fake) Snapshot(sid uint32, _ func(string)) ([]entry, error) {
	return f.List(sid, root, true)
}

func TestOpenC31(t *testing.T) {
	var shown []byte

	original := preview
	preview = func(file string) error {
		data, err := ioutil.ReadFile(file)
		shown = data

		return err
	}

	defer func() { preview = original }()

	f := newFake("/Pictures/a b.png", "/Download/run.command", "/Download/app.apk", "/DCIM/")
	f.data[f.ids["/Pictures/a b.png"]] = []byte("pixels")

	if code, out := runFake(f, "open", "/Pictures/a b.png"); code != 0 || string(shown) != "pixels" || !strings.Contains(out, "a b.png") {
		t.Fatal(code, out, string(shown))
	}

	shown = nil

	expect(t, f, 1, "only photos", "open", "/Download/run.command")
	expect(t, f, 1, "only photos", "open", "/Download/app.apk")
	expect(t, f, 1, "is a folder", "open", "/DCIM")
	expect(t, f, 1, "not on the phone", "open", "/nope.png")
	expect(t, f, 2, "usage", "open")

	if shown != nil {
		t.Fatal("opened something it should not")
	}
}

func TestResumeWhenIdleC33(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "last-use")
	if err := ioutil.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	paused := exec.Command("sleep", "60")
	if err := paused.Start(); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = paused.Process.Kill()
		_ = paused.Wait()
	}()

	pid := paused.Process.Pid
	stopped := func() bool {
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

		return strings.HasPrefix(string(out), "T")
	}

	signal([]int{pid}, syscall.SIGSTOP)

	const gone, idle = 99999999, 3

	guard := watchdog(marker, gone, idle, []int{pid})
	if err := guard.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(time.Second)

	if !stopped() {
		t.Fatal("resumed while still in use")
	}

	if err := guard.Wait(); err != nil {
		t.Fatal(err)
	}

	if stopped() {
		t.Fatal("never resumed")
	}
}
