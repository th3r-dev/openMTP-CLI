package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	appName     = "OpenMTP"
	appBundle   = "/" + appName + ".app/"
	busySamples = 4
	busyPause   = 500 * time.Millisecond
	quitWait    = 10 * time.Second
	quitPoll    = 200 * time.Millisecond
)

var (
	errHeldByApp = errors.New(appName + " is holding the phone")
	ownerPattern = regexp.MustCompile(`"UsbExclusiveOwner" = "pid (\d+),`)
	systemDirs   = []string{"/System/", "/Library/", "/usr/", "/private/var/", "/dev/"}
)

func usbOwners(registry string) []string {
	var pids []string

	for _, match := range ownerPattern.FindAllStringSubmatch(registry, -1) {
		pids = append(pids, match[1])
	}

	return pids
}

func appHolder(registry string, pathOf func(pid string) string) string {
	for _, pid := range usbOwners(registry) {
		if strings.Contains(pathOf(pid), appBundle) {
			return pid
		}
	}

	return ""
}

func executablePath(pid string) string {
	out, _ := exec.Command("ps", "-o", "comm=", "-p", pid).Output()

	return strings.TrimSpace(string(out))
}

func usbRegistry() string {
	out, _ := exec.Command("ioreg", "-r", "-c", "IOUSBHostDevice", "-l", "-w0").Output()

	return string(out)
}

func currentHolder() string {
	return appHolder(usbRegistry(), executablePath)
}

func cameraHoldsPhone() bool {
	for _, pid := range usbOwners(usbRegistry()) {
		if filepath.Base(executablePath(pid)) == cameraService {
			return true
		}
	}

	return false
}

func isOwnFile(path, home string) bool {
	if strings.Contains(path, appBundle) || strings.HasPrefix(path, home+"/Library/") {
		return true
	}

	for _, dir := range systemDirs {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}

	return false
}

func hasUserFiles(listing, home string) bool {
	descriptor, regular := false, false

	for _, line := range strings.Split(listing, "\n") {
		if line == "" {
			continue
		}

		switch value := line[1:]; line[0] {
		case 'f':
			_, err := strconv.Atoi(value)
			descriptor, regular = err == nil, false
		case 't':
			regular = value == "REG"
		case 'n':
			if descriptor && regular && !isOwnFile(value, home) {
				return true
			}
		}
	}

	return false
}

func appCopying(pid string) bool {
	for sample := 0; sample < busySamples; sample++ {
		out, _ := exec.Command("/usr/sbin/lsof", "-w", "-a", "-p", pid, "-Fftn").Output()
		if len(out) == 0 || hasUserFiles(string(out), os.Getenv("HOME")) {
			return true
		}

		time.Sleep(busyPause)
	}

	return false
}

func quitApp() bool {
	_ = exec.Command("osascript", "-e", `quit app "`+appName+`"`).Run()

	for deadline := time.Now().Add(quitWait); time.Now().Before(deadline); time.Sleep(quitPoll) {
		if currentHolder() == "" {
			fmt.Fprintf(os.Stderr, "omtp: closed %s to use the phone.\n", appName)

			return true
		}
	}

	return false
}

func takeOver(open opener, holder func() string, copying func(pid string) bool, quit func() bool) opener {
	return func() (phone, error) {
		if pid := holder(); pid != "" {
			if copying(pid) {
				return nil, fmt.Errorf("%w and copying files, so omtp left it running. Run omtp again when the copy is done", errHeldByApp)
			}

			if !quit() {
				return nil, fmt.Errorf("%w and did not quit. Quit it (Cmd+Q) and run omtp again", errHeldByApp)
			}
		}

		return open()
	}
}
