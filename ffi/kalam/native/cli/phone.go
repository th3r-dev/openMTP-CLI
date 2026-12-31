package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ganeshrvel/go-mtpfs/mtp"
	"github.com/ganeshrvel/go-mtpx"
)

type storage struct {
	id          uint32
	name        string
	free, total int64
}

type entry struct {
	id       uint32
	name     string
	path     string
	size     int64
	isDir    bool
	modified time.Time
}

type phone interface {
	Info() (string, error)
	Storages() ([]storage, error)
	Stat(sid uint32, path string) (*entry, error)
	List(sid uint32, path string, recursive bool) ([]entry, error)
	Snapshot(sid uint32, step func(string)) ([]entry, error)
	Mkdir(sid uint32, path string) error
	Delete(id uint32) error
	Rename(sid uint32, path, name string) error
	Push(sid uint32, sources []string, dest string, progress func(string)) (int64, error)
	Fetch(id uint32, out io.Writer) error
	Close()
}

var errNotFound = errors.New("not found")

type mtpPhone struct{ dev *mtp.Device }

const slowConnect = 4 * time.Second

func openPhone() (phone, error) {
	waiting := time.AfterFunc(slowConnect, func() {
		fmt.Fprintln(os.Stderr, "omtp: waiting for the phone to answer, this can take up to a minute.")
	})
	defer waiting.Stop()

	p, err := connect(takeOver(openMTP, currentHolder, appCopying, quitApp), pauseCameraService, cameraHoldsPhone)
	if err != nil {
		return nil, err
	}

	markUsed()

	return used{p}, nil
}

func openMTP() (phone, error) {
	dev, err := mtpx.Initialize(mtpx.Init{})
	if err != nil {
		return nil, err
	}

	return mtpPhone{dev}, nil
}

func (p mtpPhone) Close() { mtpx.Dispose(p.dev) }

func (p mtpPhone) Info() (string, error) {
	info, err := mtpx.FetchDeviceInfo(p.dev)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s %s (%s)", info.Manufacturer, info.Model, info.DeviceVersion), nil
}

func (p mtpPhone) Storages() ([]storage, error) {
	found, err := mtpx.FetchStorages(p.dev)
	if err != nil {
		return nil, err
	}

	var result []storage

	for _, s := range found {
		result = append(result, storage{s.Sid, s.Info.StorageDescription, int64(s.Info.FreeSpaceInBytes), int64(s.Info.MaxCapability)})
	}

	return result, nil
}

func toEntry(f *mtpx.FileInfo) entry {
	return entry{f.ObjectId, f.Name, f.FullPath, f.Size, f.IsDir, f.ModTime}
}

func (p mtpPhone) Stat(sid uint32, path string) (*entry, error) {
	f, err := mtpx.GetObjectFromPath(p.dev, sid, path)
	if _, missing := err.(mtpx.InvalidPathError); missing {
		return nil, errNotFound
	}

	if err != nil {
		return nil, err
	}

	e := toEntry(f)

	return &e, nil
}

func (p mtpPhone) List(sid uint32, path string, recursive bool) ([]entry, error) {
	var result []entry

	_, _, _, err := mtpx.Walk(p.dev, sid, path, recursive, false, false, func(_ uint32, f *mtpx.FileInfo, err error) error {
		if err != nil {
			return err
		}

		result = append(result, toEntry(f))

		return nil
	})

	return result, err
}

func (p mtpPhone) Mkdir(sid uint32, path string) error {
	_, err := mtpx.MakeDirectory(p.dev, sid, path)

	return err
}

func (p mtpPhone) Delete(id uint32) error { return p.dev.DeleteObject(id) }

func (p mtpPhone) Rename(sid uint32, path, name string) error {
	_, err := mtpx.RenameFile(p.dev, sid, mtpx.FileProp{FullPath: path}, name)

	return err
}

func tracker(progress func(string), files *int64) mtpx.ProgressCb {
	current := ""

	return func(p *mtpx.ProgressInfo, err error) error {
		if err != nil {
			return err
		}

		*files = p.FilesSent

		if p.FileInfo != nil && p.FileInfo.FullPath != current {
			current = p.FileInfo.FullPath
			progress(current)
		}

		return nil
	}
}

func (p mtpPhone) Push(sid uint32, sources []string, dest string, progress func(string)) (int64, error) {
	var files int64

	_, _, _, err := mtpx.UploadFiles(p.dev, sid, sources, dest, false, nil, tracker(progress, &files))

	return files, err
}

func (p mtpPhone) Fetch(id uint32, out io.Writer) error {
	return p.dev.GetObject(id, out, func(int64) error { return nil })
}
