//go:build linux

package platform

import (
	"os"
)

// MSIInstallDir is always empty on Linux: the updater replaces the binary or
// AppImage in place, so there is no installer-owned state to reconcile.
func MSIInstallDir() string { return "" }

// PackageManager reports which system package manager owns the running Prism
// executable, or "" when this copy is not package-managed (an AppImage, a
// tarball unpacked by hand, a developer build, or a package installed on the
// machine while this copy runs from somewhere else).
//
// Package-owned installs must not self-update: replacing /usr/bin/prism behind
// pacman's back leaves its file database pointing at bytes it did not install,
// and the next upgrade either fails on a conflicting file or silently reverts
// Prism. See internal/desktop/install_kind.go.
func PackageManager() string {
	data, err := os.ReadFile(packageMarkerFile)
	if err != nil {
		return ""
	}
	marker := parsePackageMarker(data)
	if marker.Manager == "" {
		return ""
	}
	exePath, err := os.Executable()
	if err != nil {
		return ""
	}
	if !marker.ownsExecutable(exePath) {
		return ""
	}
	return marker.Manager
}
