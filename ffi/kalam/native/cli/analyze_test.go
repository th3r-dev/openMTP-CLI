package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/ganeshrvel/go-mtpfs/mtp"
)

func tempHome(t *testing.T) {
	old := os.Getenv("HOME")
	os.Setenv("HOME", t.TempDir())
	t.Cleanup(func() { os.Setenv("HOME", old) })
}

func sample() []entry {
	at := func(year int) time.Time { return time.Date(year, 3, 4, 5, 6, 0, 0, time.UTC) }
	file := func(path string, size int64, year int) entry {
		return entry{name: path[strings.LastIndex(path, "/")+1:], path: path, size: size, modified: at(year)}
	}

	return []entry{
		{name: "DCIM", path: "/DCIM", isDir: true},
		file("/DCIM/Camera/clip.MP4", 3<<30, 2025),
		file("/DCIM/Camera/photo.jpg", 1<<20, 2026),
		file("/Pictures/Screenshots/Record_2026.mp4", 2<<30, 2026),
		file("/Android/data/com.example.app/cache/blob", 1<<30, 2026),
		file("/Android/data/com.example.app/files/blob_cache/tile.0", 1<<20, 2026),
		file("/Pictures/.thumbnails/1.jpg", 1<<20, 2026),
		file("/Download/a/big.zip", 6<<20, 2024),
		file("/Documents/big.zip", 6<<20, 2024),
		file("/notes-ชื่อยาวมากๆ-"+strings.Repeat("x", 90)+".pdf", 1<<10, 2023),
	}
}

func rendered(c palette, target string, entries []entry) string {
	var out bytes.Buffer

	report(&out, c, storage{name: "Internal", free: 90 << 30, total: 200 << 30}, target, entries)

	return out.String()
}

func TestReportC26(t *testing.T) {
	out := rendered(palette{}, root, sample())
	for _, want := range []string{
		"110.0 GB used of 200.0 GB (55%)", "Files omtp can see", "Apps, system and other", "9 in 1 folders",
		"By type", "Videos", "Photos", "Archives", "Documents", "Other",
		"Top folders", "DCIM/Camera", "Android/data/com.example.app", "Download/a", "(root)",
		"By year", "2025", "2023",
		"Largest files", "/DCIM/Camera/clip.MP4", "2025-03-04",
		"Could free up", "Screen recordings", "Camera videos", "App caches", "Thumbnails",
		"Possible duplicates", "/Download/a/big.zip", "/Documents/big.zip",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}

	for _, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 80 {
			t.Fatal("wider than 80 columns:", line)
		}
	}

	if strings.Contains(out, "\033[") || !strings.Contains(rendered(ansi, root, sample()), ansi.heading) {
		t.Fatal("colour wrong")
	}
}

func TestReportSubfolderAndEmptyC27(t *testing.T) {
	out := rendered(palette{}, "/DCIM", sample()[1:3])
	if strings.Contains(out, "Apps, system and other") || !strings.Contains(out, "/DCIM: 2 in 0 folders") {
		t.Fatal(out)
	}

	if out = rendered(palette{}, root, nil); !strings.Contains(out, "No files found") || strings.Contains(out, "By type") {
		t.Fatal(out)
	}
}

func TestAnalyzeC28(t *testing.T) {
	tempHome(t)

	f := newFake("/DCIM/Camera/a.jpg")

	for _, argv := range [][]string{{"analyze"}, {"analyze", "/DCIM"}} {
		if code, out := runFake(f, argv...); code != 0 || !strings.Contains(out, "By type") || !strings.Contains(out, "Scanning") {
			t.Fatal(argv, code, out)
		}
	}

	expect(t, f, 1, "not on the phone", "analyze", "/nope")
	expect(t, f, 2, "usage", "analyze", "/a", "/b")
}

func reply(kind uint16, values ...interface{}) []byte {
	var out bytes.Buffer

	put := func(v interface{}) { _ = binary.Write(&out, binary.LittleEndian, v) }
	put(uint32(len(values)))

	for i, value := range values {
		put(uint32(i + 1))
		put(uint16(0))
		put(kind)

		if text, ok := value.(string); ok {
			units := append(utf16.Encode([]rune(text)), 0)
			put(uint8(len(units)))
			put(units)

			continue
		}

		put(value)
	}

	return out.Bytes()
}

func TestBulkReplyC29(t *testing.T) {
	var names []string

	collect := func(_ uint32, _ uint64, text string) { names = append(names, text) }
	data := reply(mtp.DTC_STR, "DCIM", "รูป.jpg")

	if err := decodeProperties(data, collect); err != nil || strings.Join(names, ",") != "DCIM,รูป.jpg" {
		t.Fatal(err, names)
	}

	var size uint64

	if err := decodeProperties(reply(mtp.DTC_UINT64, uint64(5<<32)), func(_ uint32, n uint64, _ string) { size = n }); err != nil || size != 5<<32 {
		t.Fatal(err, size)
	}

	for _, broken := range [][]byte{nil, data[:len(data)-3], reply(0x1234, uint16(1))} {
		if decodeProperties(broken, collect) == nil {
			t.Fatal("accepted", broken)
		}
	}

	entries := tree(map[uint32]*object{
		1: {name: "DCIM", folder: true},
		2: {name: "a.jpg", parent: 1, size: 7, modified: "20260304T050607"},
		3: {name: "orphan", parent: 99},
		4: {name: "loop", parent: 4},
	}, 0)

	if len(entries) != 2 || entries[1].path != "/DCIM/a.jpg" || entries[1].size != 7 || entries[1].modified.Year() != 2026 {
		t.Fatal(entries)
	}
}

func TestSavedScanC30(t *testing.T) {
	tempHome(t)

	offline := func(argv ...string) (int, string) {
		var out bytes.Buffer

		code := run(argv, func() (phone, error) {
			t.Fatal("--cached opened the phone")

			return nil, nil
		}, &out, &out)

		return code, out.String()
	}

	if code, out := offline("analyze", "--cached"); code != 1 || !strings.Contains(out, "no saved scan") {
		t.Fatal(code, out)
	}

	if code, out := runFake(newFake("/DCIM/Camera/a.jpg", "/Music/b.mp3"), "analyze"); code != 0 {
		t.Fatal(code, out)
	}

	if code, out := offline("analyze", "--cached"); code != 0 || !strings.Contains(out, "Saved scan from") || !strings.Contains(out, "Files: 2 in 3 folders") {
		t.Fatal(code, out)
	}

	if code, out := offline("analyze", "--cached", "/dcim"); code != 0 || !strings.Contains(out, "/dcim: 1 in 1 folders") {
		t.Fatal(code, out)
	}

	if code, out := offline("analyze", "--cached", "/nope"); code != 1 || !strings.Contains(out, "not in the saved scan") {
		t.Fatal(code, out)
	}
}
