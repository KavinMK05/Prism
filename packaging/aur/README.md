# AUR package: `prism-proxy-bin`

Why not `prism-bin`? That name belongs to muesli's RTMP recaster, and both
packages install `/usr/bin/prism`, so this one declares
`conflicts=('prism' 'prism-bin')`. There is no `provides=` — it is unrelated
software and must not satisfy a dependency on that `prism`.

Installs the prebuilt Linux release binary system-wide:

- `/usr/bin/prism`
- `/usr/share/applications/prism.desktop`
- `/usr/share/icons/hicolor/256x256/apps/prism.png`
- `/usr/share/prism/package-managed` — the ownership marker the binary reads to
  disable its in-app updater (see `internal/platform/package_marker.go`)

## Publishing

```bash
git clone ssh://aur@aur.archlinux.org/prism-proxy-bin.git
# copy PKGBUILD and .SRCINFO from this directory into the clone
cd prism-proxy-bin
git add PKGBUILD .SRCINFO
git commit -m "upgpkg: prism-proxy-bin 0.4.0-1"
git push
```

`.SRCINFO` must be generated on Arch with `makepkg --printsrcinfo > .SRCINFO`
and must match the PKGBUILD exactly; the AUR rejects a mismatch on push.

## Every release

1. `pkgver=<new version without the leading v>`, `pkgrel=1`
2. Recompute the three sums (the desktop file and icon only change if those
   files changed in the tag):
   ```bash
   curl -fsSL -o /tmp/prism.tar.gz https://github.com/KavinMK05/Prism/releases/download/v$pkgver/Prism-$pkgver-Linux.tar.gz
   sha256sum /tmp/prism.tar.gz
   curl -fsSL https://raw.githubusercontent.com/KavinMK05/Prism/v$pkgver/packaging/linux/prism.desktop | sha256sum
   curl -fsSL https://raw.githubusercontent.com/KavinMK05/Prism/v$pkgver/icon.png | sha256sum
   ```
3. Regenerate `.SRCINFO`, then push to the AUR. Users get the release with
   `yay -Syu`; the app itself never writes to `/usr/bin`.

## Omarchy

Once the package is on the AUR it appears in the Omarchy menu under
**Install → AUR** (`omarchy-pkg-aur-install` searches `yay -Slqa`) with no extra
work. Listing it under **Install → Package** requires the package to be in OPR
(Omarchy Package Repository), which is a separate submission to
`omacom/omarchy-pkgs`.
