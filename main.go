// FinancePlus: personal finance desktop app. This file is the Wails shell only (window, services,
// bindings); everything that matters lives in internal/ with no Wails imports.
package main

import (
	"embed"
	"log"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"financeplus/internal/config"
	"financeplus/internal/ledgers"
	"financeplus/services"
)

// closingEvent asks the frontend to run its close checks; it answers with AppService.Quit.
const closingEvent = "financeplus:closing"

// closeRetryWindow is how soon a second close request closes the window without asking.
const closeRetryWindow = 3 * time.Second

// Set at build time with -ldflags "-X main.version=...".
var version = "dev"

//go:embed all:frontend/dist
var assets embed.FS

// pickFile is the native "open file" dialog behind services.FileService, attached to the window in
// front. It returns "" when the user cancels.
func pickFile(title, filterName, filterPattern string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dialog := app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).
		AddFilter(filterName, filterPattern)
	if w := app.Window.Current(); w != nil {
		dialog.AttachToWindow(w)
	}
	return dialog.PromptForSingleSelection()
}

// pickFolder is the native "choose folder" dialog behind services.FileService, attached to the
// window in front. It returns "" when the user cancels.
func pickFolder(title string) (string, error) {
	app := application.Get()
	if app == nil {
		return "", nil
	}
	dialog := app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).
		CanCreateDirectories(true)
	if w := app.Window.Current(); w != nil {
		dialog.AttachToWindow(w)
	}
	return dialog.PromptForSingleSelection()
}

func main() {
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
	logger.Info("starting", "version", version, "data_dir", dataDir)

	// One session holds the open ledger; services never keep a database handle of their own.
	manager := ledgers.NewManager(dataDir)
	// Plaintext copies of a ledger that a crashed sync step left behind never outlive the next start.
	if err := manager.CleanTmp(); err != nil {
		logger.Warn("could not clean the tmp folder", "error", err)
	}
	session := ledgers.NewSession(manager)
	defer session.Close()

	app := application.New(application.Options{
		Name:        "FinancePlus",
		Description: "Personal finance with double-entry bookkeeping",
		Logger:      logger,
		// Failed service calls reach the frontend as {code, params} (see services/errors.go).
		MarshalError: services.MarshalError,
		Services: []application.Service{
			application.NewService(services.NewAppService(version, func() { application.Get().Quit() })),
			application.NewService(services.NewHomeService(session)),
			application.NewService(services.NewLedgerService(session)),
			application.NewService(services.NewAccountService(session)),
			application.NewService(services.NewBackupService(session)),
			application.NewService(services.NewBatchService(session)),
			application.NewService(services.NewEntryService(session)),
			application.NewService(services.NewFileService(pickFile, pickFolder)),
			application.NewService(services.NewImportService(session)),
			application.NewService(services.NewPayeeService(session)),
			application.NewService(services.NewRegisterService(session)),
			application.NewService(services.NewReviewService(session)),
			application.NewService(services.NewRuleService(session)),
			application.NewService(services.NewReconcileService(session)),
			application.NewService(services.NewSyncService(session)),
			application.NewService(services.NewTagService(session)),
			application.NewService(services.NewTransactionService(session)),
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
	})

	// Closing the window does not close it: the frontend is asked first (a livro with unsent changes
	// asks whether to send) and ends the app with AppService.Quit. If the frontend does not answer,
	// asking to close a second time within a few seconds closes the window anyway.
	var lastCloseRequest time.Time
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !lastCloseRequest.IsZero() && time.Since(lastCloseRequest) < closeRetryWindow {
			return // the second request: let the window close
		}
		lastCloseRequest = time.Now()
		e.Cancel()
		app.Event.Emit(closingEvent)
	})

	if err := app.Run(); err != nil {
		logger.Error("app stopped", "error", err)
		log.Fatal(err)
	}
}
