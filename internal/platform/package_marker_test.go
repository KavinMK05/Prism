package platform

import (
	"path/filepath"
	"testing"
)

func TestParsePackageMarker(t *testing.T) {
	tests := []struct {
		name string
		data string
		want packageMarker
	}{
		{
			name: "installed by the package",
			data: "manager=pacman\nbindir=/usr/bin\n",
			want: packageMarker{Manager: "pacman", BinDir: "/usr/bin"},
		},
		{
			name: "crlf and padding",
			data: "manager = apt \r\nbindir = /usr/bin \r\n",
			want: packageMarker{Manager: "apt", BinDir: "/usr/bin"},
		},
		{
			name: "unknown keys are ignored",
			data: "comment=hi\nmanager=dnf\nbindir=/usr/bin\n",
			want: packageMarker{Manager: "dnf", BinDir: "/usr/bin"},
		},
		{
			name: "missing bindir disables the marker",
			data: "manager=pacman\n",
			want: packageMarker{},
		},
		{
			name: "missing manager disables the marker",
			data: "bindir=/usr/bin\n",
			want: packageMarker{},
		},
		{
			name: "empty file",
			data: "",
			want: packageMarker{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parsePackageMarker([]byte(tc.data)); got != tc.want {
				t.Fatalf("parsePackageMarker(%q) = %+v, want %+v", tc.data, got, tc.want)
			}
		})
	}
}

func TestPackageMarkerOwnsExecutable(t *testing.T) {
	packageBin := t.TempDir()
	userBin := t.TempDir()

	marker := packageMarker{Manager: "pacman", BinDir: packageBin}
	if !marker.ownsExecutable(filepath.Join(packageBin, "prism")) {
		t.Fatal("marker should own prism in its bindir")
	}
	if marker.ownsExecutable(filepath.Join(userBin, "prism")) {
		t.Fatal("marker must not own a copy outside its bindir")
	}
	if (packageMarker{Manager: "pacman"}).ownsExecutable(filepath.Join(packageBin, "prism")) {
		t.Fatal("marker without bindir must own nothing")
	}
	if (packageMarker{BinDir: packageBin}).ownsExecutable(filepath.Join(packageBin, "prism")) {
		t.Fatal("marker without manager must own nothing")
	}
}
