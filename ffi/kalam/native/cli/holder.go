package main

import (
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

const appBundle = "/OpenMTP.app/"

var (
	errHeldByApp = errors.New("OpenMTP is open and holding the phone. Quit it (Cmd+Q) and run omtp again")
	ownerPattern = regexp.MustCompile(`"UsbExclusiveOwner" = "pid (\d+),`)
)

func usbOwners(registry string) []string {
	var pids []string

	for _, match := range ownerPattern.FindAllStringSubmatch(registry, -1) {
		pids = append(pids, match[1])
	}

	return pids
}

func heldByApp(registry string, pathOf func(pid string) string) bool {
	for _, pid := range usbOwners(registry) {
		if strings.Contains(pathOf(pid), appBundle) {
			return true
		}
	}

	return false
}

func executablePath(pid string) string {
	out, _ := exec.Command("ps", "-o", "comm=", "-p", pid).Output()

	return strings.TrimSpace(string(out))
}

func appHoldsPhone() bool {
	out, _ := exec.Command("ioreg", "-r", "-c", "IOUSBHostDevice", "-l", "-w0").Output()

	return heldByApp(string(out), executablePath)
}

func unlessHeld(open opener, held func() bool) opener {
	return func() (phone, error) {
		if held() {
			return nil, errHeldByApp
		}

		return open()
	}
}
