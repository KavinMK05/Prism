/**
 * The command a package-owned install runs instead of the in-app updater.
 *
 * Mirrors PackageUpdateCommand in internal/desktop/install_kind.go: the Go side
 * renders the same string in the tray menu and the desktop notification, and
 * the admin UI receives the manager name in `package_manager`.
 */
export function packageUpdateCommand(manager?: string): string {
  switch (manager) {
    case 'pacman':
      // prism-bin is an AUR package, so the AUR helper is what refreshes it.
      return 'yay -Syu';
    case 'apt':
      return 'sudo apt upgrade prism';
    case 'dnf':
      return 'sudo dnf upgrade prism';
    default:
      return 'your package manager';
  }
}
