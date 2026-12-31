package main

import (
	"errors"
	"os"
	"os/exec"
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
	resumeWhenGone = `while kill -0 "$0" 2>/dev/null; do sleep 1; done; kill -CONT "$@"`
)

type opener func() (phone, error)

type held struct {
	phone
	release func()
}

func (h held) Close() {
	h.phone.Close()
	h.release()
}

func connect(open opener, free func() (func(), bool)) (phone, error) {
	p, err := open()

	for try := 0; err != nil && try < connectTries; try++ {
		if errors.Is(err, errHeldByApp) || strings.Contains(err.Error(), noDevice) {
			break
		}

		release, ok := free()
		if !ok {
			break
		}

		if p, err = open(); err == nil {
			return held{p, release}, nil
		}

		release()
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

func resumeAfterExit(pids []int) {
	args := []string{"-c", resumeWhenGone, strconv.Itoa(os.Getpid())}
	for _, pid := range pids {
		args = append(args, strconv.Itoa(pid))
	}

	watchdog := exec.Command("/bin/sh", args...)
	watchdog.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	_ = watchdog.Start()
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
		resumeAfterExit(fresh)
		time.Sleep(releaseSettle)

		return func() { signal(fresh, syscall.SIGCONT) }, true
	}

	return func() {}, true
}
