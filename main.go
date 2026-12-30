// Command bug-vault launches the Bug Vault desktop application.
package main

import (
	"embed"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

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

	rawState := platform.LoadWindowState(dataDir)
	screens := platform.MonitorWorkAreas()
	state := rawState
	if !state.NativePlacement {
		state = rawState.Fit(screens)
	}

	minW, minH := platform.MinWidth, platform.MinHeight
	if len(screens) > 0 {
		if screens[0].Width > 0 && minW > screens[0].Width {
			minW = screens[0].Width
		}
		if screens[0].Height > 0 && minH > screens[0].Height {
			minH = screens[0].Height
		}
	}

	useNativeRestore := runtime.GOOS == "windows" && state.NativePlacement && state.Placed

	opts := application.WebviewWindowOptions{
		Title:            "Bug Vault",
		Width:            state.Width,
		Height:           state.Height,
		MinWidth:         minW,
		MinHeight:        minH,
		BackgroundColour: bgColour,
		URL:              "/",
		Hidden:           useNativeRestore,
	}
	if !useNativeRestore {
		if state.Placed && !state.Maximised {
			opts.InitialPosition = application.WindowXY
			opts.X, opts.Y = state.X, state.Y
		} else {
			opts.InitialPosition = application.WindowCentered
		}
		// Never combine StartState=WindowStateMaximised with WindowXY because
		// Wails v3.1.0 applies StartState before SetPosition, dragging the
		// maximized window off-screen.
		if state.Maximised && runtime.GOOS != "windows" {
			opts.StartState = application.WindowStateMaximised
		}
	}
	win = app.Window.NewWithOptions(opts)

	if useNativeRestore {
		var once sync.Once
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			once.Do(func() {
				// Must call win.Show() so Wails sets showRequested=true and
				// calls chromium.Show() when WebView2 navigation completes;
				// then atomically apply the saved Win32 WINDOWPLACEMENT.
				win.Show()
				application.InvokeSync(func() {
					hwnd := uintptr(unsafe.Pointer(win.NativeWindow()))
					if !platform.ApplyWindowPlacement(hwnd, state) && state.Maximised {
						win.Maximise()
					}
				})
			})
		})
	} else if state.Maximised && runtime.GOOS == "windows" {
		// First launch or migration from legacy window.json: let Wails create
		// a normal centered window, then maximize cleanly once shown.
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

// trackWindowState saves the window geometry (debounced) whenever it moves or
// resizes, and synchronously before the window closes. On Windows it uses
// Win32 GetWindowPlacement so the OS-tracked restored rectangle is always
// preserved accurately across maximize, minimize, and Aero Snap.
func trackWindowState(w *application.WebviewWindow, dir string, initial platform.WindowState, logger *slog.Logger) {
	var (
		mu     sync.Mutex
		cur    = initial
		seq    uint64
		timer  *time.Timer
		closed bool
	)

	captureSnapshot := func(prev platform.WindowState) platform.WindowState {
		if runtime.GOOS == "windows" {
			hwnd := uintptr(unsafe.Pointer(w.NativeWindow()))
			if wp, ok := platform.CaptureWindowPlacement(hwnd); ok {
				return wp
			}
		}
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
		seq++
		mySeq := seq
		prev := cur
		mu.Unlock()

		next := captureSnapshot(prev)

		mu.Lock()
		if closed || mySeq != seq {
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

	// RegisterHook runs synchronously on the closing path BEFORE Wails's
	// destroy listener marks the window destroyed, preventing races that
	// previously overwrote maximised=true with false or dropped the save.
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
		seq++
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
	w.RegisterHook(events.Common.WindowClosing, onClosing)
}
