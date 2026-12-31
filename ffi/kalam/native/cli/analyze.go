package main

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	barWidth      = 20
	labelWidth    = 34
	pathWidth     = 55
	topRows       = 10
	duplicateSize = 5 << 20
	otherKind     = "Other"
	rootFolder    = "(root)"
	folderDepth   = 2
	androidDepth  = 3
)

var kinds = []struct{ label, extensions string }{
	{"Videos", "mp4 mov mkv 3gp webm avi"},
	{"Photos", "jpg jpeg png heic webp gif dng"},
	{"Audio", "mp3 m4a wav aac flac ogg opus amr"},
	{"Documents", "pdf doc docx xls xlsx ppt pptx txt csv md"},
	{"Archives", "zip rar 7z tar gz"},
	{"App packages", "apk apks xapk obb"},
}

var cleanups = []struct {
	label, advice string
	pattern       *regexp.Regexp
}{
	{"Screen recordings", "copy to the Mac with omtp pull, then delete", regexp.MustCompile(`(?i)/(record_|screen[-_ ]?record)[^/]*\.(mp4|mov|mkv|webm)$`)},
	{"Camera videos", "copy to the Mac with omtp pull, then delete", regexp.MustCompile(`(?i)^/DCIM/.*\.(mp4|mov|mkv|3gp|webm)$`)},
	{"App caches", "clear the cache in the app or Settings, never Clear data", regexp.MustCompile(`^/Android/data/.*/(cache|\.cache|blob_cache)/`)},
	{"Thumbnails", "the phone rebuilds them", regexp.MustCompile(`/\.thumbnails/`)},
}

type total struct {
	label string
	bytes int64
	files int
}

type totals map[string]*total

func (t totals) add(label string, bytes int64) {
	if t[label] == nil {
		t[label] = &total{label: label}
	}

	t[label].bytes += bytes
	t[label].files++
}

func (t totals) largest() []total {
	rows := make([]total, 0, len(t))
	for _, row := range t {
		rows = append(rows, *row)
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].bytes != rows[j].bytes {
			return rows[i].bytes > rows[j].bytes
		}

		return rows[i].label < rows[j].label
	})

	return rows
}

func kindOf(name string) string {
	extension := strings.ToLower(name[strings.LastIndex(name, ".")+1:])
	if !strings.Contains(name, ".") {
		return otherKind
	}

	for _, kind := range kinds {
		for _, known := range strings.Fields(kind.extensions) {
			if extension == known {
				return kind.label
			}
		}
	}

	return otherKind
}

func folderOf(path, target string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	parts = parts[:len(parts)-1]

	if len(parts) == 0 {
		return rootFolder
	}

	depth := folderDepth
	if below := len(strings.FieldsFunc(target, func(r rune) bool { return r == '/' })) + 1; below > depth {
		depth = below
	}

	if parts[0] == "Android" && depth < androidDepth {
		depth = androidDepth
	}

	if len(parts) > depth {
		parts = parts[:depth]
	}

	return strings.Join(parts, "/")
}

func printable(r rune) rune {
	if unicode.IsControl(r) {
		return '?'
	}

	return r
}

func fit(text string, width int) string {
	runes := []rune(strings.Map(printable, text))
	if len(runes) > width {
		return "…" + string(runes[len(runes)-width+1:])
	}

	return string(runes) + strings.Repeat(" ", width-len(runes))
}

func bar(part, whole int64) string {
	filled := 0
	if whole > 0 && part > 0 {
		filled = int((part*barWidth + whole/2) / whole)
		if filled == 0 {
			filled = 1
		}
	}

	return strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
}

func title(w io.Writer, c palette, text string) {
	fmt.Fprintf(w, "\n%s%s%s\n", c.heading, text, c.reset)
}

func chart(w io.Writer, c palette, heading string, rows []total) {
	title(w, c, heading)

	var most int64
	for _, row := range rows {
		if row.bytes > most {
			most = row.bytes
		}
	}

	for _, row := range rows {
		fmt.Fprintf(w, "  %s %s%s%s %9s %6d\n", fit(row.label, labelWidth), c.command, bar(row.bytes, most), c.reset, size(row.bytes), row.files)
	}
}

func top(rows []total) []total {
	if len(rows) > topRows {
		return rows[:topRows]
	}

	return rows
}

func report(w io.Writer, c palette, st storage, target string, entries []entry) {
	var files []entry

	var seen int64

	folders := 0

	for _, e := range entries {
		if e.isDir {
			folders++

			continue
		}

		files = append(files, e)
		seen += e.size
	}

	used := st.total - st.free
	title(w, c, "Storage  "+st.name)

	if st.total > 0 {
		fmt.Fprintf(w, "  %s%s%s  %s used of %s (%d%%)\n", c.title, bar(used, st.total), c.reset, size(used), size(st.total), used*100/st.total)
	}

	if target == root && used > seen {
		fmt.Fprintf(w, "  Files omtp can see      %9s\n", size(seen))
		fmt.Fprintf(w, "  Apps, system and other  %9s   see Settings > Storage on the phone\n", size(used-seen))
	}

	where := target
	if target == root {
		where = "Files"
	}

	fmt.Fprintf(w, "\n%s: %d in %d folders, %s\n", where, len(files), folders, size(seen))

	if len(files) == 0 {
		fmt.Fprintln(w, "No files found.")

		return
	}

	byKind, byFolder, byYear := totals{}, totals{}, totals{}
	for _, f := range files {
		byKind.add(kindOf(f.name), f.size)
		byFolder.add(folderOf(f.path, target), f.size)
		byYear.add(f.modified.Format("2006"), f.size)
	}

	years := byYear.largest()
	sort.Slice(years, func(i, j int) bool { return years[i].label > years[j].label })

	chart(w, c, "By type", byKind.largest())
	chart(w, c, "Top folders", top(byFolder.largest()))
	chart(w, c, "By year", top(years))

	sort.SliceStable(files, func(i, j int) bool { return files[i].size > files[j].size })
	title(w, c, "Largest files")

	for i := 0; i < len(files) && i < topRows; i++ {
		fmt.Fprintf(w, "  %9s  %s  %s\n", size(files[i].size), files[i].modified.Format("2006-01-02"), strings.TrimRight(fit(files[i].path, pathWidth), " "))
	}

	freeable(w, c, files)
	duplicates(w, c, files)
}

func freeable(w io.Writer, c palette, files []entry) {
	title(w, c, "Could free up (a file can count in more than one line)")

	found := false

	for _, cleanup := range cleanups {
		var sum total

		for _, f := range files {
			if cleanup.pattern.MatchString(f.path) {
				sum.bytes += f.size
				sum.files++
			}
		}

		if sum.files == 0 {
			continue
		}

		found = true
		fmt.Fprintf(w, "  %s %9s %6d\n    %s%s%s\n", fit(cleanup.label, labelWidth), size(sum.bytes), sum.files, c.dim, cleanup.advice, c.reset)
	}

	if !found {
		fmt.Fprintln(w, "  nothing obvious")
	}
}

func duplicates(w io.Writer, c palette, files []entry) {
	title(w, c, "Possible duplicates (same name and size, 5 MB or more)")

	type key struct {
		name string
		size int64
	}

	same := map[key][]string{}

	var order []key

	for _, f := range files {
		if f.size < duplicateSize {
			continue
		}

		k := key{strings.ToLower(f.name), f.size}
		if len(same[k]) == 1 {
			order = append(order, k)
		}

		same[k] = append(same[k], f.path)
	}

	if len(order) == 0 {
		fmt.Fprintln(w, "  none")
	}

	for i := 0; i < len(order) && i < topRows; i++ {
		paths := same[order[i]]
		fmt.Fprintf(w, "  %d copies of %s each\n", len(paths), size(order[i].size))

		for _, path := range paths {
			fmt.Fprintf(w, "    %s\n", strings.TrimRight(fit(path, pathWidth), " "))
		}
	}
}

func scanProgress(w io.Writer) (func(string), func()) {
	const started = "Scanning the phone"

	if !isTerminal(w) {
		fmt.Fprintln(w, started+".")

		return func(string) {}, func() {}
	}

	fmt.Fprint(w, started)

	return func(what string) { fmt.Fprintf(w, "\r\033[K%s: %s", started, what) }, func() { fmt.Fprint(w, "\r\033[K") }
}

func runAnalyze(s *session) error {
	target := root
	if len(s.args) == 1 {
		target = phonePath(s.args[0])
	}

	if _, err := s.require(target); err != nil {
		return err
	}

	storages, err := s.phone.Storages()
	if err != nil {
		return err
	}

	current := storages[s.opts.storage-1]
	step, done := scanProgress(s.log)
	entries, err := s.phone.Snapshot(s.sid, step)

	done()

	if err != nil {
		return err
	}

	if err := saveScan(s.opts.storage, current, entries); err != nil {
		fmt.Fprintf(s.log, "analyze: the scan was not saved: %v\n", err)
	}

	inside, _ := under(entries, target)
	report(s.out, colors(s.out), current, target, inside)

	return nil
}
