// FinancePlus: personal finance desktop app. This file is the Wails shell only (window, services,
// bindings); everything that matters lives in internal/ with no Wails imports.
package main

import (
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"financeplus/internal/buildinfo"
	"financeplus/internal/config"
	"financeplus/internal/db"
	"financeplus/internal/ledgers"
	"financeplus/services"
)

// closingEvent asks the frontend to run its close checks; it answers with AppService.Quit.
const closingEvent = "financeplus:closing"

// fileDroppedEvent carries a services.DroppedFile.
const fileDroppedEvent = "financeplus:file-dropped"

// ledgerChangedEvent tells the frontend that a write committed, so open screens reload.
const ledgerChangedEvent = "financeplus:ledger-changed"

// closeRetryWindow is how soon a second close request closes the window without asking.
const closeRetryWindow = 3 * time.Second

// The release version, from the one VERSION file (see docs/decisions/testing.md, versions).
//
//go:embed VERSION
var versionFile string

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// pickFile returns "" when the user cancels.
func pickFile(title, button, filterName, filterPattern string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dialog := app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).
		SetButtonText(button).AddFilter(filterName, filterPattern)
	if w := app.Window.Current(); w != nil {
		dialog.AttachToWindow(w)
	}
	return dialog.PromptForSingleSelection()
}

// pickFolder returns "" when the user cancels.
func pickFolder(title, button string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dialog := app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).
		CanCreateDirectories(true).SetButtonText(button)
	if w := app.Window.Current(); w != nil {
		dialog.AttachToWindow(w)
	}
	return dialog.PromptForSingleSelection()
}

// openURL opens a page in the system browser.
func openURL(url string) error {
	app := application.Get()
	if app == nil {
		return nil
	}
	return app.Browser.OpenURL(url)
}

// removeDataFlag is what the uninstaller passes when the person asked for their data to go too.
const removeDataFlag = "--remove-local-data"

// removeLocalData opens no window and no log: the log lives in the folder being removed.
func removeLocalData() int {
	dataDir, err := config.DataDir()
	if err == nil {
		err = config.RemoveLocalData(dataDir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func main() {
	if slices.Equal(os.Args[1:], []string{removeDataFlag}) {
		os.Exit(removeLocalData())
	}
	dataDir, err := config.DataDir()
	if err != nil {
		log.Fatalf("data dir: %v", err)
	}
	logger, closeLog, err := config.NewLogger(dataDir, slog.LevelInfo)
	if err != nil {
		log.Fatalf("logger: %v", err)
	}
	defer closeLog.Close()
	slog.SetDefault(logger)
	build := buildinfo.Read(versionFile)
	logger.Info("starting", "version", build.Version, "commit", build.Commit, "data_dir", dataDir)

	// One session holds the open ledger; services never keep a database handle of their own.
	manager := ledgers.NewManager(dataDir)
	manager.SetVault(config.LedgerPasswords{})
	// Plaintext copies of a ledger that a crashed sync step left behind never outlive the next start.
	if err := manager.CleanTmp(); err != nil {
		logger.Warn("could not clean the tmp folder", "error", err)
	}
	session := ledgers.NewSession(manager)
	defer session.Close()

	// Wails (alpha2.117) marshals a service's errors with that service's own options and ignores the
	// application-wide MarshalError, so every service gets it explicitly. Without it the frontend
	// never sees a domain error's {code, params} and every failure reads as "unknown".
	svcOpts := application.ServiceOptions{MarshalError: services.MarshalError}

	// One running copy per machine: a second launch only brings the open window to the front and
	// exits, so the same ledger file is never open in two processes. A dev build has its own id, so
	// it can run next to an installed copy.
	var mainWindow *application.WebviewWindow
	instanceID := "app.financeplus"
	if devBuild {
		instanceID += ".dev"
	}

	app := application.New(application.Options{
		Name:        "FinancePlus",
		Description: "Personal finance with double-entry bookkeeping",
		Icon:        appIcon,
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if mainWindow == nil {
					return
				}
				mainWindow.UnMinimise()
				mainWindow.Show()
				mainWindow.Focus()
			},
		},
		Logger:       logger,
		MarshalError: services.MarshalError,
		Services: []application.Service{
			application.NewServiceWithOptions(services.NewAppService(build, func() { application.Get().Quit() }), svcOpts),
			application.NewServiceWithOptions(services.NewHomeService(session), svcOpts),
			application.NewServiceWithOptions(services.NewPreferenceService(session), svcOpts),
			application.NewServiceWithOptions(services.NewLedgerService(session), svcOpts),
			application.NewServiceWithOptions(services.NewAccountService(session), svcOpts),
			application.NewServiceWithOptions(services.NewBackupService(session), svcOpts),
			application.NewServiceWithOptions(services.NewBatchService(session), svcOpts),
			application.NewServiceWithOptions(services.NewBudgetService(session), svcOpts),
			application.NewServiceWithOptions(services.NewCardService(session), svcOpts),
			application.NewServiceWithOptions(services.NewEntryService(session), svcOpts),
			application.NewServiceWithOptions(services.NewFileService(pickFile, pickFolder), svcOpts),
			application.NewServiceWithOptions(services.NewScheduleService(session), svcOpts),
			application.NewServiceWithOptions(services.NewImportService(session), svcOpts),
			application.NewServiceWithOptions(services.NewInstallmentService(session), svcOpts),
			application.NewServiceWithOptions(services.NewPayeeService(session), svcOpts),
			application.NewServiceWithOptions(services.NewRateService(session), svcOpts),
			application.NewServiceWithOptions(services.NewRegisterService(session), svcOpts),
			application.NewServiceWithOptions(services.NewReportService(session), svcOpts),
			application.NewServiceWithOptions(services.NewReportFilterService(session), svcOpts),
			application.NewServiceWithOptions(services.NewReviewService(session), svcOpts),
			application.NewServiceWithOptions(services.NewRuleService(session), svcOpts),
			application.NewServiceWithOptions(services.NewReconcileService(session), svcOpts),
			application.NewServiceWithOptions(services.NewSyncService(session), svcOpts),
			application.NewServiceWithOptions(services.NewTagService(session), svcOpts),
			application.NewServiceWithOptions(services.NewTransactionService(session), svcOpts),
			application.NewServiceWithOptions(services.NewComputerService(dataDir), svcOpts),
			application.NewServiceWithOptions(services.NewUpdateService(dataDir, build.Version, openURL), svcOpts),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "FinancePlus",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 600,
		// The design system's light `bg`, so the window does not flash dark before the theme loads.
		BackgroundColour: application.NewRGB(245, 243, 250),
		URL:              "/",
		// WebKitGTK gives the page neither the file nor its path, so on Linux the shell takes the drop.
		// Elsewhere the page reads it.
		EnableFileDrop: runtime.GOOS == "linux",
		// On Windows and Linux the app draws its own title bar (TitleBar.svelte) instead of the OS frame.
		// On Windows WebView2 treats the bar's `app-region: drag` areas as the caption (drag,
		// double-click, snapping); on Linux the runtime drags (--wails-draggable) and resizes from the
		// window edges. macOS keeps its frame. WebView2CompositionHosting stays off: it would also let
		// the Snap Layouts flyout open over the bar's maximize button, but on some displays the window
		// then draws nothing at all.
		Frameless: runtime.GOOS == "windows" || runtime.GOOS == "linux",
		Windows: application.WindowsWindow{
			NonClientRegionSupport: true,
		},
	})
	mainWindow = window

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if files := e.Context().DroppedFiles(); len(files) > 0 {
			app.Event.Emit(fileDroppedEvent, services.ReadDropped(files[0]))
		}
	})

	// Closing the window does not close it: the frontend is asked first (a livro with unsent changes
	// asks whether to send) and ends the app with AppService.Quit. If the frontend does not answer,
	// asking to close a second time within a few seconds closes the window anyway.
	var lastCloseRequest time.Time
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !lastCloseRequest.IsZero() && time.Since(lastCloseRequest) < closeRetryWindow {
			return
		}
		lastCloseRequest = time.Now()
		e.Cancel()
		app.Event.Emit(closingEvent)
	})

	db.OnWrite(func() { app.Event.Emit(ledgerChangedEvent) })

	if err := app.Run(); err != nil {
		logger.Error("app stopped", "error", err)
		log.Fatal(err)
	}
}
