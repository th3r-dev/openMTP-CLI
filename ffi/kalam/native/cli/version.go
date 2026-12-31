package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var version = "dev"

func appPlists() []string {
	const plist = "Applications/OpenMTP.app/Contents/Info.plist"

	return []string{"/" + plist, filepath.Join(os.Getenv("HOME"), plist)}
}

func appVersion(plists []string) string {
	for _, plist := range plists {
		out, err := exec.Command("plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", plist).Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}

	return "not installed"
}

func printVersion(w io.Writer) {
	fmt.Fprintf(w, "omtp    %s\nOpenMTP %s\n", version, appVersion(appPlists()))
}
