package desktop

import (
	"os"
	"path/filepath"
	"strings"

	"ollama-proxy/internal/platform"
)

// InstalledViaMSI reports whether this process is running from the directory a
// Prism MSI installed into.
//
// The install directory recorded by the package is compared against the
// running executable rather than merely checking for the registry marker, so a
// portable prism.exe on a machine that also has an MSI install is still treated
// as portable.
//
// The distinction decides how updates are applied: prism.exe in an MSI install
// lives in a directory Windows Installer owns, so replacing it behind the
// installer's back would make the next repair or upgrade roll the file back to
// the version the installed product still believes it is. MSI installs go
// through msiexec instead (see performUpdate in update_windows.go).
func InstalledViaMSI() bool {
	installDir := platform.MSIInstallDir()
	if installDir == "" {
		return false
	}
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(filepath.Dir(exePath)), installDir)
}

// PackageManager reports which system package manager (pacman, apt, dnf) owns
// the running executable, or "" for AppImage, tarball, MSI and portable
// installs.
//
// Package-owned installs are never updated from inside the app: the package
// manager owns those files, and unpacking a release over /usr/bin/prism leaves
// its file database describing bytes it did not install. See
// platform.PackageManager for how ownership is proven.
func PackageManager() string {
	return platform.PackageManager()
}

// InstalledViaPackage reports whether a system package manager owns this copy.
func InstalledViaPackage() bool {
	return PackageManager() != ""
}

// PackageUpdateCommand returns the command a user of a package-owned install
// runs instead of clicking Update. It is deliberately short: the tray menu and
// the admin UI show it beside the version.
func PackageUpdateCommand(manager string) string {
	switch manager {
	case "pacman":
		// prism-bin is an AUR package, so the AUR helper is what refreshes it;
		// pacman -Syu alone would only cover a future OPR version.
		return "yay -Syu"
	case "apt":
		return "sudo apt upgrade prism"
	case "dnf":
		return "sudo dnf upgrade prism"
	default:
		return "your package manager"
	}
}
