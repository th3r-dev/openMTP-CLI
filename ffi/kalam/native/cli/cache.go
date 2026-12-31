package main

import (
	"encoding/gob"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type savedEntry struct {
	Path     string
	Size     int64
	Folder   bool
	Modified time.Time
}

type savedScan struct {
	At          time.Time
	Name        string
	Free, Total int64
	Entries     []savedEntry
}

func scanFile(storageNumber int) (string, error) {
	dir, err := os.UserCacheDir()

	return filepath.Join(dir, "omtp", fmt.Sprintf("analyze-%d.gob", storageNumber)), err
}

func saveScan(storageNumber int, st storage, entries []entry) error {
	name, err := scanFile(storageNumber)
	if err != nil {
		return err
	}

	scan := savedScan{At: time.Now(), Name: st.name, Free: st.free, Total: st.total}
	for _, e := range entries {
		scan.Entries = append(scan.Entries, savedEntry{e.path, e.size, e.isDir, e.modified})
	}

	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}

	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()

	return gob.NewEncoder(file).Encode(scan)
}

func loadScan(storageNumber int) (savedScan, []entry, error) {
	var scan savedScan

	name, err := scanFile(storageNumber)
	if err != nil {
		return scan, nil, err
	}

	file, err := os.Open(name)
	if err != nil {
		return scan, nil, err
	}
	defer file.Close()

	if err := gob.NewDecoder(file).Decode(&scan); err != nil {
		return scan, nil, err
	}

	var entries []entry
	for _, e := range scan.Entries {
		entries = append(entries, entry{name: path.Base(e.Path), path: e.Path, size: e.Size, isDir: e.Folder, modified: e.Modified})
	}

	return scan, entries, nil
}

func under(entries []entry, target string) ([]entry, bool) {
	if target == root {
		return entries, true
	}

	prefix := target + "/"
	found := false

	var inside []entry

	for _, e := range entries {
		switch {
		case strings.EqualFold(e.path, target):
			found = true
		case len(e.path) > len(prefix) && strings.EqualFold(e.path[:len(prefix)], prefix):
			inside = append(inside, e)
			found = true
		}
	}

	return inside, found
}

func showSaved(storageNumber int, args []string, out, errs io.Writer) int {
	target := root
	if len(args) == 1 {
		target = phonePath(args[0])
	}

	scan, entries, err := loadScan(storageNumber)
	if err != nil {
		fmt.Fprintln(errs, "analyze: no saved scan yet. Run omtp analyze with the phone plugged in.")

		return 1
	}

	inside, found := under(entries, target)
	if !found {
		fmt.Fprintf(errs, "analyze: %s is not in the saved scan.\n", target)

		return 1
	}

	fmt.Fprintf(errs, "Saved scan from %s. Run omtp analyze to scan again.\n", scan.At.Format("2006-01-02 15:04"))
	report(out, colors(out), storage{name: scan.Name, free: scan.Free, total: scan.Total}, target, inside)

	return 0
}
