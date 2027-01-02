package platform

import (
	"path/filepath"
	"strings"
)

// This file holds the platform-independent half of Linux package-ownership
// detection so the parser, and what counts as "the package owns this binary",
// can be unit-tested on any host.

// packageMarkerFile is written by a Linux package (AUR prism-bin, and later
// .deb/.rpm) that installs the executable. It is a contract with the package
// recipes under packaging/: renaming the path, or either key below, silently
// turns package installs back into "portable" ones, and the in-app updater then
// writes into a directory the package manager owns.
const packageMarkerFile = "/usr/share/prism/package-managed"

// packageMarker is the parsed content of packageMarkerFile.
type packageMarker struct {
	// Manager is the package manager that owns the install ("pacman", "apt",
	// "dnf"). The tray and admin UI name it so the user knows where to update.
	Manager string
	// BinDir is the directory the package installed prism into.
	BinDir string
}

// parsePackageMarker reads key=value lines, tolerating CRLF, surrounding
// whitespace, and keys it does not know. A marker without both keys is treated
// as absent: a half-written marker must never disable self-updates.
func parsePackageMarker(data []byte) packageMarker {
	var marker packageMarker
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "manager":
			marker.Manager = strings.TrimSpace(value)
		case "bindir":
			marker.BinDir = strings.TrimSpace(value)
		}
	}
	if marker.Manager == "" || marker.BinDir == "" {
		return packageMarker{}
	}
	return marker
}

// ownsExecutable reports whether the marker describes the install the running
// executable belongs to.
//
// Comparing directories rather than merely finding the marker is deliberate: a
// user copy in ~/.local/bin on a machine that also has the package must keep
// self-updating, because the package does not own that file. This mirrors why
// InstalledViaMSI compares the recorded install directory with the running exe
// instead of trusting the registry marker alone.
func (m packageMarker) ownsExecutable(exePath string) bool {
	if m.Manager == "" || m.BinDir == "" {
		return false
	}
	return sameExecutablePath(filepath.Dir(exePath), m.BinDir)
}
