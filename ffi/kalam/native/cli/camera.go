package main

import (
	"errors"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	cameraService  = "ptpcamerad"
	noDevice       = "no MTP devices"
	connectTries   = 3
	respawnWait    = 3 * time.Second
	respawnPoll    = 20 * time.Millisecond
	releaseSettle  = time.Second
	idleSeconds    = 300
	resumeWhenIdle = `marker=$0 parent=$1 idle=$2; shift 2
while kill -0 "$parent" 2>/dev/null || /usr/bin/pgrep -x omtp >/dev/null ||
	[ $(($(/bin/date +%s) - $(/usr/bin/stat -f %m "$marker" 2>/dev/null || echo 0))) -lt "$idle" ]; do sleep 2; done
kill -CONT "$@"`
)

type opener func() (phone, error)

type used struct{ phone }

func (u used) Close() {
	u.phone.Close()
	markUsed()
}

func marker() string { return filepath.Join(os.TempDir(), "omtp-last-use") }

func markUsed() { _ = ioutil.WriteFile(marker(), nil, 0o600) }

func connect(open opener, free func() (func(), bool), inTheWay func() bool) (phone, error) {
	var releases []func()

	pause := func() {
		if !inTheWay() {
			return
		}

		if release, ok := free(); ok {
			releases = append(releases, release)
		}
	}

	pause()
	p, err := open()

	for try := 0; err != nil && try < connectTries; try++ {
		if errors.Is(err, errHeldByApp) || strings.Contains(err.Error(), noDevice) {
			break
		}

		pause()
		p, err = open()
	}

	if err != nil {
		for _, release := range releases {
			release()
		}
	}

	return p, err
}

func cameraPids() map[int]bool {
	out, _ := exec.Command("pgrep", "-x", "-U", strconv.Itoa(os.Getuid()), cameraService).Output()
	pids := map[int]bool{}

	for _, field := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(field); err == nil {
			pids[pid] = true
		}
	}

	return pids
}

func signal(pids []int, sig syscall.Signal) {
	for _, pid := range pids {
		_ = syscall.Kill(pid, sig)
	}
}

func watchdog(marker string, parent, idle int, pids []int) *exec.Cmd {
	args := []string{"-c", resumeWhenIdle, marker, strconv.Itoa(parent), strconv.Itoa(idle)}
	for _, pid := range pids {
		args = append(args, strconv.Itoa(pid))
	}

	command := exec.Command("/bin/sh", args...)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	return command
}

func pauseCameraService() (func(), bool) {
	old := cameraPids()
	if len(old) == 0 {
		return nil, false
	}

	for pid := range old {
		signal([]int{pid}, syscall.SIGKILL)
	}

	for deadline := time.Now().Add(respawnWait); time.Now().Before(deadline); time.Sleep(respawnPoll) {
		var fresh []int

		for pid := range cameraPids() {
			if !old[pid] {
				fresh = append(fresh, pid)
			}
		}

		if len(fresh) == 0 {
			continue
		}

		signal(fresh, syscall.SIGSTOP)
		markUsed()
		_ = watchdog(marker(), os.Getpid(), idleSeconds, fresh).Start()
		time.Sleep(releaseSettle)

		return func() { signal(fresh, syscall.SIGCONT) }, true
	}

	return func() {}, true
}
