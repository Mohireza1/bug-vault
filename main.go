// Command bug-vault launches the Bug Vault desktop application.
package main

import (
	"embed"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"bug-vault/internal/core/runner"
	"bug-vault/internal/platform"
	"bug-vault/internal/services"
)

// The built frontend is embedded into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

// bgColour matches the --color-bg theme token, so there is no white flash
// while the webview loads.
var bgColour = application.NewRGB(22, 22, 24)

// ignoreDialogCancel normalizes native dialog cancel errors into ("", nil)
// because Wails v3 on Windows returns a "cancelled by user" error instead of
// an empty selection when the user dismisses a file or folder picker.
func ignoreDialogCancel(path string, err error) (string, error) {
	if err == nil {
		return path, nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "cancel") {
		return "", nil
	}
	return "", err
}

func main() {
	dataDir, err := platform.DataDir()
	if err != nil {
		slog.Error("cannot resolve data dir", "err", err)
		os.Exit(1)
	}

	logger, closeLog := platform.NewLogger(dataDir, slog.LevelInfo)
	slog.SetDefault(logger)
	slog.Info("bug-vault starting", "dataDir", dataDir)
	defer closeLog.Close() //nolint:errcheck // nothing useful to do on close failure

	var (
		app *application.App
		win *application.WebviewWindow
	)

	pickDir := func(title, startDir string) (string, error) {
		dlg := app.Dialog.OpenFile().
			CanChooseDirectories(true).
			CanChooseFiles(false).
			CanCreateDirectories(true).
			SetTitle(title)
		if startDir != "" {
			dlg.SetDirectory(startDir)
		}
		if win != nil {
			dlg.AttachToWindow(win)
		}
		return ignoreDialogCancel(dlg.PromptForSingleSelection())
	}

	pickFile := func(title, startDir string) (string, error) {
		dlg := app.Dialog.OpenFile().
			CanChooseDirectories(false).
			CanChooseFiles(true).
			SetTitle(title)
		if startDir != "" {
			dlg.SetDirectory(startDir)
		}
		if win != nil {
			dlg.AttachToWindow(win)
		}
		return ignoreDialogCancel(dlg.PromptForSingleSelection())
	}

	vaultSvc := services.NewVaultServiceWithPickers(dataDir, pickDir, pickFile)
	services.SetOnEntryRenamed(vaultSvc, func(vaultPath, oldRel, newRel string) {
		if renameErr := runner.RenameRunKeys(vaultPath, oldRel, newRel); renameErr != nil {
			slog.Warn("failed to remap test-runs.json after rename/move", "old", oldRel, "new", newRel, "err", renameErr)
		}
	})
	services.SetSaveFilePicker(vaultSvc, func(title, startDir, defaultName string) (string, error) {
		dlg := app.Dialog.SaveFile().
			SetMessage(title).
			SetFilename(defaultName).
			AddFilter("Markdown (*.md)", "*.md")
		if startDir != "" {
			dlg.SetDirectory(startDir)
		}
		if win != nil {
			dlg.AttachToWindow(win)
		}
		return ignoreDialogCancel(dlg.PromptForSingleSelection())
	})

	appSvc := services.NewAppServiceWithDataDir(dataDir)
	services.SetCursorRestorer(appSvc, func() bool {
		return application.InvokeSyncWithResult(platform.EnsureCursorVisible)
	})

	app = application.New(application.Options{
		Name:        "Bug Vault",
		Description: "Write, organize and share QA bugs",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(appSvc),
			application.NewService(vaultSvc),
			application.NewService(services.NewPluginService(dataDir)),
			application.NewService(services.NewRunnerService(dataDir)),
			application.NewService(services.NewQaseService(dataDir)),
			application.NewService(services.NewGitService(dataDir)),
			application.NewService(services.NewStatsService(dataDir)),
		},
		Assets: application.AssetOptions{
			Handler: services.PreviewHandler(vaultSvc, application.AssetFileServerFS(assets)),
		},
		Windows: application.WindowsOptions{
			// Bypass DirectComposition / MPO GPU swapchains, which cause the
			// cursor to freeze or turn invisible inside WebView2 on Windows
			// (especially dual-GPU Intel/AMD laptops) after minimize, focus
			// changes, or native file picker dialogs.
			AdditionalBrowserArgs: []string{
				"--disable-gpu-compositing",
			},
		},
		SingleInstance: &application.SingleInstanceOptions{
			// Required by Wails; set once and never change it.
			UniqueID: "com.bugvault.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				focusWindow(win)
			},
		},
		PanicHandler: func(p *application.PanicDetails) {
			logger.Error("panic", "error", p.Error, "stack", string(p.StackTrace))
		},
	})

	state := platform.LoadWindowState(dataDir).Fit(screenAreas(app))

	opts := application.WebviewWindowOptions{
		Title:            "Bug Vault",
		Width:            state.Width,
		Height:           state.Height,
		MinWidth:         platform.MinWidth,
		MinHeight:        platform.MinHeight,
		BackgroundColour: bgColour,
		URL:              "/",
	}
	if state.Placed {
		opts.InitialPosition = application.WindowXY
		opts.X, opts.Y = state.X, state.Y
	} else {
		opts.InitialPosition = application.WindowCentered
	}
	if state.Maximised {
		opts.StartState = application.WindowStateMaximised
	}
	win = app.Window.NewWithOptions(opts)

	// Wails v3 on Windows can ignore StartState=WindowStateMaximised when paired
	// with explicit InitialPosition/Bounds; re-apply once on first show.
	if state.Maximised {
		var once sync.Once
		win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
			once.Do(func() {
				win.Maximise()
			})
		})
	}

	trackWindowState(win, dataDir, state, logger)

	stopWatcher, err := services.AttachFileWatcher(vaultSvc, func(name string, data any) {
		app.Event.Emit(name, data)
	})
	if err != nil {
		logger.Warn("file watcher disabled", "err", err)
	} else {
		defer stopWatcher()
	}

	// Native Windows WindowFocus fallback: WebView2 does not always fire DOM
	// window.focus when returning from File Explorer, so emit a throttled tree
	// refresh whenever the window regains OS focus.
	var focusMu sync.Mutex
	var lastFocusEmit time.Time
	win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		platform.EnsureCursorVisible()
		focusMu.Lock()
		now := time.Now()
		if now.Sub(lastFocusEmit) < time.Second {
			focusMu.Unlock()
			return
		}
		lastFocusEmit = now
		focusMu.Unlock()
		app.Event.Emit("vault:tree-changed", nil)
	})

	if err := app.Run(); err != nil {
		logger.Error("app exited with error", "err", err)
		if stopWatcher != nil {
			stopWatcher()
		}
		_ = closeLog.Close()
		os.Exit(1)
	}
}

// focusWindow brings the window to the front, restoring it if minimised.
func focusWindow(w *application.WebviewWindow) {
	if w == nil {
		return
	}
	if w.IsMinimised() {
		w.UnMinimise()
	}
	w.Show()
	w.Focus()
}

// screenAreas returns the usable area of every connected screen.
func screenAreas(app *application.App) []platform.Rect {
	var out []platform.Rect
	for _, s := range app.Screen.GetAll() {
		out = append(out, platform.Rect{
			X: s.WorkArea.X, Y: s.WorkArea.Y,
			Width: s.WorkArea.Width, Height: s.WorkArea.Height,
		})
	}
	return out
}

// trackWindowState saves the window geometry (debounced) whenever it moves or
// resizes, and immediately when it closes. While maximised, the last normal
// bounds are kept so "restore" still works after relaunch.
func trackWindowState(w *application.WebviewWindow, dir string, initial platform.WindowState, logger *slog.Logger) {
	var (
		mu     sync.Mutex
		cur    = initial
		timer  *time.Timer
		closed bool
	)

	// captureSnapshot MUST only be called from UI-thread window event callbacks
	// and never while holding mu, avoiding an AB-BA deadlock with WindowClosing.
	captureSnapshot := func(prev platform.WindowState) platform.WindowState {
		if w.IsMinimised() {
			return prev
		}
		next := prev
		next.Maximised = w.IsMaximised()
		if !next.Maximised {
			b := w.Bounds()
			if b.Width >= 200 && b.Height >= 100 && b.X > -10000 && b.Y > -10000 {
				next.Rect = platform.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
				next.Placed = true
			}
		}
		return next
	}

	flush := func() {
		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		s := cur
		timer = nil
		mu.Unlock()
		if err := platform.SaveWindowState(dir, s); err != nil {
			logger.Warn("save window state failed", "err", err)
		}
	}

	schedule := func(*application.WindowEvent) {
		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		prev := cur
		mu.Unlock()

		next := captureSnapshot(prev)

		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		cur = next
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(500*time.Millisecond, flush)
		mu.Unlock()
	}

	onClosing := func(*application.WindowEvent) {
		mu.Lock()
		if closed {
			mu.Unlock()
			return
		}
		prev := cur
		mu.Unlock()

		next := captureSnapshot(prev)

		mu.Lock()
		closed = true
		cur = next
		if timer != nil {
			timer.Stop()
			timer = nil
		}
		mu.Unlock()
		if err := platform.SaveWindowState(dir, next); err != nil {
			logger.Warn("save window state failed", "err", err)
		}
	}

	w.OnWindowEvent(events.Common.WindowDidMove, schedule)
	w.OnWindowEvent(events.Common.WindowDidResize, schedule)
	w.OnWindowEvent(events.Common.WindowMaximise, schedule)
	w.OnWindowEvent(events.Common.WindowUnMaximise, schedule)
	w.OnWindowEvent(events.Common.WindowRestore, schedule)
	w.OnWindowEvent(events.Common.WindowClosing, onClosing)
}
