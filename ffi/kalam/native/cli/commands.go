package main

import (
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const root = "/"

var skippedByLibrary = map[string]bool{".DS_Store": true, "[-----DS_Store.mtp.test----].txt": true}

func phonePath(p string) string {
	return path.Clean(root + p)
}

func (s *session) find(p string) (*entry, error) {
	e, err := s.phone.Stat(s.sid, p)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}

	return e, err
}

func (s *session) require(p string) (*entry, error) {
	e, err := s.find(p)
	if err == nil && e == nil {
		err = fmt.Errorf("%s is not on the phone (paths start at the storage root, not /sdcard)", p)
	}

	return e, err
}

func runInfo(s *session) error {
	info, err := s.phone.Info()
	if err != nil {
		return err
	}

	fmt.Fprintln(s.out, info)

	return nil
}

func runStorages(s *session) error {
	storages, err := s.phone.Storages()
	if err != nil {
		return err
	}

	for i, st := range storages {
		fmt.Fprintf(s.out, "%d\t%s\t%s free of %s\n", i+1, st.name, size(st.free), size(st.total))
	}

	return nil
}

func size(n int64) string {
	const step = 1024
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0

	for v >= step && i < len(units)-1 {
		v /= step
		i++
	}

	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}

	return fmt.Sprintf("%.1f %s", v, units[i])
}

func runList(s *session) error {
	target := root
	if len(s.args) == 1 {
		target = phonePath(s.args[0])
	}

	if _, err := s.require(target); err != nil {
		return err
	}

	entries, err := s.phone.List(s.sid, target, s.opts.recursive)
	if err != nil {
		return err
	}

	for _, e := range entries {
		name, kind := e.name, size(e.size)
		if s.opts.recursive {
			name = e.path
		}

		if e.isDir {
			name, kind = name+"/", "-"
		}

		fmt.Fprintf(s.out, "%10s  %s  %s\n", kind, e.modified.Format("2006-01-02 15:04"), name)
	}

	return nil
}

func claim(seen map[string]bool, name string) error {
	key := strings.ToLower(name)
	if seen[key] {
		return fmt.Errorf("two sources are both named %s", name)
	}

	seen[key] = true

	return nil
}

func runPull(s *session) error {
	last := len(s.args) - 1

	dest, err := filepath.Abs(s.args[last])
	if err != nil {
		return err
	}

	if info, err := os.Stat(dest); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder on the Mac", dest)
	}

	var sources, folders []string
	seen := map[string]bool{}

	for _, arg := range s.args[:last] {
		source := phonePath(arg)
		if source == root {
			return errors.New("cannot pull the whole storage at once, pull its folders")
		}

		e, err := s.require(source)
		if err != nil {
			return err
		}

		name := path.Base(source)
		if err := claim(seen, name); err != nil {
			return err
		}

		target := filepath.Join(dest, name)
		if _, err := os.Lstat(target); err == nil && !s.opts.force {
			return fmt.Errorf("%s already exists, use -f to overwrite", target)
		}

		sources = append(sources, source)

		if e.isDir {
			folders = append(folders, target)
		}
	}

	for _, folder := range folders {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}

	return s.report(s.phone.Pull(s.sid, sources, dest, s.progress))
}

func (s *session) progress(name string) {
	fmt.Fprintln(s.log, name)
}

func (s *session) report(files int64, err error) error {
	if err != nil {
		return err
	}

	fmt.Fprintf(s.out, "%d file(s) copied\n", files)

	return nil
}

func runPush(s *session) error {
	last := len(s.args) - 1
	dest := phonePath(s.args[last])

	if e, err := s.find(dest); err != nil {
		return err
	} else if e != nil && !e.isDir {
		return fmt.Errorf("%s is a file, not a folder", dest)
	}

	var sources []string
	seen := map[string]bool{}

	for _, arg := range s.args[:last] {
		source, err := filepath.Abs(arg)
		if err != nil {
			return err
		}

		info, err := os.Lstat(source)
		if err != nil {
			return err
		}

		name := filepath.Base(source)

		switch {
		case info.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("%s is a symlink, give the real path", arg)
		case skippedByLibrary[name]:
			return fmt.Errorf("%s is never copied to phones", name)
		case source == string(filepath.Separator):
			return errors.New("cannot push the whole Mac disk")
		}

		if err := claim(seen, name); err != nil {
			return err
		}

		if err := s.checkTarget(source, info, path.Join(dest, name)); err != nil {
			return err
		}

		sources = append(sources, source)
	}

	return s.report(s.phone.Push(s.sid, sources, dest, s.progress))
}

func (s *session) checkTarget(source string, info os.FileInfo, target string) error {
	e, err := s.find(target)
	if err != nil || e == nil {
		return err
	}

	if !s.opts.force {
		return fmt.Errorf("%s already exists on the phone, use -f to overwrite", target)
	}

	if e.isDir != info.IsDir() {
		return fmt.Errorf("%s is a folder on one side and a file on the other", target)
	}

	if !info.IsDir() {
		return nil
	}

	children, err := ioutil.ReadDir(source)
	if err != nil {
		return err
	}

	for _, child := range children {
		if child.Mode()&os.ModeSymlink != 0 || skippedByLibrary[child.Name()] {
			continue
		}

		if err := s.checkTarget(filepath.Join(source, child.Name()), child, path.Join(target, child.Name())); err != nil {
			return err
		}
	}

	return nil
}

func runMkdir(s *session) error {
	return s.phone.Mkdir(s.sid, phonePath(s.args[0]))
}

func runRename(s *session) error {
	source, name := phonePath(s.args[0]), s.args[1]

	if source == root {
		return errors.New("cannot rename the storage root")
	}

	if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return fmt.Errorf("%q is not a plain file name", name)
	}

	e, err := s.require(source)
	if err != nil {
		return err
	}

	target := path.Join(path.Dir(source), name)

	taken, err := s.find(target)
	if err != nil {
		return err
	}

	if taken != nil && taken.id != e.id {
		return fmt.Errorf("%s already exists on the phone", target)
	}

	if err := s.phone.Rename(s.sid, source, name); err != nil {
		return err
	}

	renamed, err := s.find(target)
	if err == nil && (renamed == nil || renamed.name != name) {
		err = fmt.Errorf("the phone did not rename %s", source)
	}

	return err
}

func runRemove(s *session) error {
	var targets []string

	for _, arg := range s.args {
		target := phonePath(arg)
		if target == root {
			return errors.New("refusing to delete the storage root")
		}

		e, err := s.require(target)
		if err != nil {
			return err
		}

		if e.isDir && !s.opts.recursive {
			return fmt.Errorf("%s is a folder, use -r", target)
		}

		targets = append(targets, target)
	}

	for _, target := range targets {
		e, err := s.find(target)
		if err != nil {
			return err
		}

		if e == nil {
			continue
		}

		if err := s.phone.Delete(e.id); err != nil {
			return err
		}

		left, err := s.find(target)
		if err != nil {
			return err
		}

		if left != nil {
			return fmt.Errorf("the phone did not delete %s", target)
		}
	}

	return nil
}
