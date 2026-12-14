package main

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"misegui/internal/app"
)

//go:embed resources/icon.png
var appIcon []byte

var (
	sharedState *app.State
	mainWin     *mygo.Window
)

func ensureMainWindow() *mygo.Window {
	if mainWin != nil && !mainWin.IsDestroyed() {
		if mainWin.IsMinimized() {
			mainWin.Restore()
		}
		mainWin.Show()
		mainWin.Focus()
		mygo.App.Focus()
		return mainWin
	}

	// Create State at most once so no two windows ever compete over persisted state.
	if sharedState == nil {
		sharedState = app.NewState()
	}

	ps := app.LoadPersistedState()
	w, h := ps.WindowWidth, ps.WindowHeight
	if w < 860 {
		w = 1120
	}
	if h < 560 {
		h = 740
	}

	opts := mygo.WindowOptions{
		Title:     "mise GUI",
		Width:     w,
		Height:    h,
		MinWidth:  860,
		MinHeight: 560,
		Content:   ui.View(app.View(sharedState)),
	}
	if ps.HasWindowPos {
		opts.X = ps.WindowX
		opts.Y = ps.WindowY
	}

	win := mygo.NewWindow(opts)
	_ = win.SetIcon(appIcon)
	sharedState.AttachWindow(win)
	mainWin = win
	mygo.App.Focus()
	return mainWin
}

func main() {
	// Set a stable app name before requesting the single-instance lock so unbundled
	// `go run` launches and packaged `.app` launches use consistent lock identity.
	mygo.App.SetName("mise GUI")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		ensureMainWindow()
	})

	mygo.App.OnNotificationClick(func(id string) {
		win := ensureMainWindow()
		if sharedState != nil && win != nil {
			win.Update(func() {
				sharedState.HandleNotificationClick(id)
			})
		}
	})

	mygo.App.OnActivate(func(_ bool) {
		ensureMainWindow()
	})

	mygo.App.WhenReady(func() {
		_ = mygo.App.Dock.SetIcon(appIcon)
		ensureMainWindow()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
