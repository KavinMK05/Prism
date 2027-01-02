package desktop

import (
	"fmt"
	"fyne.io/systray"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ollama-proxy/internal/analytics"
	"ollama-proxy/internal/config"
	"ollama-proxy/internal/oauth"
	"ollama-proxy/internal/platform"
)

var (
	statusItem       *systray.MenuItem
	startItem        *systray.MenuItem
	stopItem         *systray.MenuItem
	mRestart         *systray.MenuItem
	versionItem      *systray.MenuItem
	checkUpdateItem  *systray.MenuItem
	updateAvailItem  *systray.MenuItem
	searxStatusItem  *systray.MenuItem
	searxStartItem   *systray.MenuItem
	searxStopItem    *systray.MenuItem
	searxRestartItem *systray.MenuItem
	logFile          *os.File
	logFileMu        sync.Mutex
	proxyPID         int
	proxyCmd         *exec.Cmd
	proxyRunningMu   sync.Mutex
	updateState      UpdateState
	updateInfo       *UpdateInfo
	updateMu         sync.Mutex
)

func getAdminPort() string {
	port := os.Getenv("PRISM_ADMIN_PORT")
	if port == "" {
		port = "8765"
	}
	return port
}

func RunTray(iconData []byte, cleanup func()) {
	config.SetCurrent(config.Load())

	// Follow the running binary if the user already has auto-start on. An entry
	// left pointing at a dev checkout or a replaced install path keeps winning
	// at sign-in, so the installed copy never starts and the two fight over the
	// instance lock and the proxy port.
	if err := platform.SyncAutoStartPath(); err != nil {
		log.Printf("auto-start path sync failed: %v", err)
	}

	// Start the admin UI server in the tray process.
	adminServerStarter(config.Current(), getAdminPort())

	// The proxy is the core service; don't make it depend on the notification
	// area accepting our tray icon. Windows can reject Shell_NotifyIcon (for
	// example, when the executable is launched from a protected location), in
	// which case systray.Run never invokes its ready callback. Start the proxy
	// first so the API remains available even if tray registration fails.
	if !IsProxyRunning() {
		StartProxyProcess()
	}

	systray.Run(func() {
		setPlatformIcon(iconData)
		systray.SetTooltip("Prism")

		running := IsProxyRunning()

		versionItem = systray.AddMenuItem("Prism "+version, "Current version")
		versionItem.Disable()

		systray.AddSeparator()

		statusItem = systray.AddMenuItem("● Checking...", "Proxy status")
		statusItem.Disable()

		systray.AddSeparator()

		startItem = systray.AddMenuItem("Start Proxy", "Start Prism proxy")
		stopItem = systray.AddMenuItem("Stop Proxy", "Stop Prism proxy")
		mRestart = systray.AddMenuItem("Restart Proxy", "Restart Prism proxy")

		systray.AddSeparator()

		openSettingsItem := systray.AddMenuItem("Open Settings", "Open web-based settings panel")
		showLogsItem := systray.AddMenuItem("Show Logs", "Open a console window with live logs")

		systray.AddSeparator()

		checkUpdateItem = systray.AddMenuItem("Check for Updates", "Check for newer versions")
		updateAvailItem = systray.AddMenuItem("", "Install update")
		updateAvailItem.Hide()

		systray.AddSeparator()

		searxStatusItem = systray.AddMenuItem("SearXNG: \u25cb Stopped", "SearXNG status")
		searxStatusItem.Disable()
		searxStartItem = systray.AddMenuItem("Start SearXNG", "Start managed SearXNG instance")
		searxStopItem = systray.AddMenuItem("Stop SearXNG", "Stop SearXNG instance")
		searxRestartItem = systray.AddMenuItem("Restart SearXNG", "Restart SearXNG instance")

		systray.AddSeparator()

		quitItem := systray.AddMenuItem("Quit", "Quit tray (stops proxy too)")

		UpdateMenu(running)
		updateSearxngMenu(isSearxngRunning())

		if !running {
			StartProxyProcess()
			time.Sleep(500 * time.Millisecond)
			UpdateMenu(IsProxyRunning())
		}

		// Auto-start the managed SearXNG instance only if the user opted in AND
		// it is already installed — never trigger the first-time download on launch.
		if SearxngAutostartEnabled() && SearxngIsInstalled() && !isSearxngRunning() {
			go StartSearxngProcess()
			time.Sleep(500 * time.Millisecond)
			updateSearxngMenu(isSearxngRunning())
		}

		// Start background usage refresh for OAuth accounts
		oauth.StartUsageRefreshLoop()

		// Start background update checker
		startUpdateCheckLoop()

		// Start background anonymous analytics heartbeat (on by default, opt-out)
		analytics.StartLoop(Version())

		go func() {
			for {
				select {
				case <-startItem.ClickedCh:
					StartProxyProcess()
					time.Sleep(500 * time.Millisecond)
					UpdateMenu(IsProxyRunning())
				case <-stopItem.ClickedCh:
					StopProxyProcess()
					time.Sleep(500 * time.Millisecond)
					UpdateMenu(IsProxyRunning())
				case <-mRestart.ClickedCh:
					StopProxyProcess()
					time.Sleep(500 * time.Millisecond)
					StartProxyProcess()
					time.Sleep(500 * time.Millisecond)
					UpdateMenu(IsProxyRunning())
				case <-openSettingsItem.ClickedCh:
					OpenAdminUI(getAdminPort())
				case <-showLogsItem.ClickedCh:
					openLogsConsole()
				case <-checkUpdateItem.ClickedCh:
					go manualUpdateCheck()
				case <-updateAvailItem.ClickedCh:
					go installUpdate()
				case <-searxStartItem.ClickedCh:
					go func() {
						_ = StartSearxngProcess()
						time.Sleep(500 * time.Millisecond)
						updateSearxngMenu(isSearxngRunning())
					}()
				case <-searxStopItem.ClickedCh:
					StopSearxngProcess()
					time.Sleep(500 * time.Millisecond)
					updateSearxngMenu(isSearxngRunning())
				case <-searxRestartItem.ClickedCh:
					_ = RestartSearxngProcess()
					time.Sleep(500 * time.Millisecond)
					updateSearxngMenu(isSearxngRunning())
				case <-quitItem.ClickedCh:
					StopSearxngProcess()
					StopProxyProcess()
					closeLogFile()
					if cleanup != nil {
						cleanup()
					}
					systray.Quit()
				}
			}
		}()
	}, func() {})
}

func UpdateMenu(running bool) {
	// Admin API proxy controls can be called even when Windows rejected tray
	// initialization, leaving these menu items unset.
	if statusItem == nil || startItem == nil || stopItem == nil || mRestart == nil {
		return
	}
	if running {
		statusItem.SetTitle("● Running")
		startItem.Disable()
		stopItem.Enable()
		mRestart.Enable()
	} else {
		statusItem.SetTitle("○ Stopped")
		startItem.Enable()
		stopItem.Disable()
		mRestart.Disable()
	}
}

// updateSearxngMenu toggles the SearXNG tray items to reflect running state.
func updateSearxngMenu(running bool) {
	if searxStatusItem == nil {
		return
	}
	if running {
		searxStatusItem.SetTitle("SearXNG: \u25cf Running")
		searxStartItem.Disable()
		searxStopItem.Enable()
		searxRestartItem.Enable()
	} else {
		searxStatusItem.SetTitle("SearXNG: \u25cb Stopped")
		searxStartItem.Enable()
		searxStopItem.Disable()
		searxRestartItem.Disable()
	}
}

func StartProxyProcess() {
	if IsProxyRunning() {
		return
	}

	killOrphanOnPort()

	logFileMu.Lock()
	closeLogFileLocked()

	logDir := platform.LogDir()
	os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, "proxy.log")
	var err error
	logFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		logFileMu.Unlock()
		log.Printf("Failed to create log file: %v", err)
		return
	}
	logFileMu.Unlock()

	exe := getExePath()
	cmd := runHidden(exec.Command(exe, "--serve"))
	env := os.Environ()
	filtered := make([]string, 0, len(env))
	for _, e := range env {
		if !strings.HasPrefix(e, "OLLAMA_API_KEY=") && !strings.HasPrefix(e, "OPENCODE_GO_API_KEY=") {
			filtered = append(filtered, e)
		}
	}
	cmd.Env = append(filtered, "OLLAMA_API_KEY="+config.Current().GetDefaultAPIKey())
	cmd.Dir = filepath.Dir(exe)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		log.Printf("Failed to start proxy: %v", err)
		return
	}

	proxyRunningMu.Lock()
	proxyPID = cmd.Process.Pid
	proxyCmd = cmd
	proxyRunningMu.Unlock()

	go func() {
		err := cmd.Wait()
		proxyRunningMu.Lock()
		proxyPID = 0
		proxyCmd = nil
		proxyRunningMu.Unlock()
		if err != nil {
			log.Printf("Proxy process exited with error: %v", err)
		}
	}()
}

func closeLogFileMutex() {
	logFileMu.Lock()
	defer logFileMu.Unlock()
	if logFile != nil {
		logFile.Close()
		logFile = nil
	}
}

func closeLogFile() {
	logFileMu.Lock()
	defer logFileMu.Unlock()
	closeLogFileLocked()
}

func closeLogFileLocked() {
	if logFile != nil {
		logFile.Close()
		logFile = nil
	}
}

func GetLogFilePath() string {
	return filepath.Join(platform.LogDir(), "proxy.log")
}

func startUpdateCheckLoop() {
	go func() {
		// Check on startup (after a brief delay)
		time.Sleep(10 * time.Second)
		doUpdateCheck()

		// Then check every 24 hours
		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for range ticker.C {
			doUpdateCheck()
		}
	}()
}

func doUpdateCheck() {
	updateMu.Lock()
	if updateState == UpdateDownloading || updateState == UpdateReady || updateState == UpdateChecking {
		updateMu.Unlock()
		return
	}
	updateState = UpdateChecking
	updateMu.Unlock()

	checkUpdateItem.SetTitle("Checking for updates...")
	checkUpdateItem.Disable()
	notifyUpdateStatus()

	info, err := checkForUpdate()

	updateMu.Lock()
	if err != nil {
		updateState = UpdateIdle
		updateInfo = nil
		updateAvailItem.Hide()
		checkUpdateItem.SetTitle("Check for Updates")
		checkUpdateItem.Enable()
		log.Printf("[Update] Check failed: %v", err)
		updateMu.Unlock()
		notifyUpdateStatus()
		return
	}

	if info == nil {
		updateState = UpdateIdle
		updateInfo = nil
		updateAvailItem.Hide()
		checkUpdateItem.SetTitle("Up to date (" + version + ")")
		checkUpdateItem.Enable()
		updateMu.Unlock()
		notifyUpdateStatus()
		return
	}

	updateState = UpdateAvailable
	updateInfo = info
	if manager := PackageManager(); manager != "" {
		// A package manager owns this copy, so there is nothing to click: show
		// the command instead of an install action (see installUpdate).
		updateAvailItem.SetTitle("Update " + info.Version + " available — " + PackageUpdateCommand(manager))
		updateAvailItem.SetTooltip("Prism is installed by " + manager + ". Update it outside the app so its package database stays consistent.")
		updateAvailItem.Disable()
	} else {
		updateAvailItem.SetTitle("Update Available: " + info.Version)
		updateAvailItem.SetTooltip("Click to download and install version " + info.Version)
		updateAvailItem.Enable()
	}
	updateAvailItem.Show()
	checkUpdateItem.SetTitle("Check for Updates")
	checkUpdateItem.Enable()
	updateMu.Unlock()

	notifyUpdateStatus()
	showUpdateNotification(info.Version)
}

func manualUpdateCheck() {
	updateMu.Lock()
	if updateState == UpdateDownloading || updateState == UpdateChecking {
		updateMu.Unlock()
		return
	}
	updateMu.Unlock()

	doUpdateCheck()
}

func installUpdate() {
	// Last line of defence: the tray item for a package-owned install is
	// disabled and TriggerAppUpdate refuses, but the admin API reaches this
	// function too. Unpacking a release over /usr/bin/prism behind pacman would
	// desync its file database, so refuse regardless of how we got here.
	if manager := PackageManager(); manager != "" {
		log.Printf("[Update] Refusing in-app install: Prism is managed by %s (use %s)", manager, PackageUpdateCommand(manager))
		return
	}

	updateMu.Lock()
	if updateInfo == nil {
		updateMu.Unlock()
		return
	}
	info := updateInfo

	if updateState == UpdateDownloading {
		updateMu.Unlock()
		return
	}
	updateState = UpdateDownloading
	updateMu.Unlock()
	notifyUpdateStatus()

	updateAvailItem.SetTitle("Downloading update... 0%")
	updateAvailItem.Disable()
	checkUpdateItem.Disable()

	progressFn := func(percent int) {
		updateAvailItem.SetTitle(fmt.Sprintf("Downloading update... %d%%", percent))
	}

	err := performUpdate(info, progressFn)

	if err != nil {
		updateMu.Lock()
		updateState = UpdateFailed
		updateMu.Unlock()
		notifyUpdateStatus()
		updateAvailItem.SetTitle("Update failed - click to retry")
		updateAvailItem.Enable()
		checkUpdateItem.Enable()
		log.Printf("[Update] Install failed: %v", err)
	}
}
