// Diskscope shows where your disk space went: scan a drive or folder, then
// click down through the biggest folders to find what's taking up room.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lpederson/disk-usage-scanner/internal/app"
)

// The frontend is built into frontend/dist and embedded, so the app is a
// single file.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Registering the event payload types gives the frontend typed events.
	application.RegisterEvent[app.ProgressEvent](app.EventProgress)
	application.RegisterEvent[app.DoneEvent](app.EventDone)
}

func main() {
	var wails *application.App

	disk := app.New(
		func(name string, data any) { wails.Event.Emit(name, data) },
		func() (string, error) {
			return wails.Dialog.OpenFile().
				SetTitle("Choose a folder to scan").
				CanChooseDirectories(true).
				CanChooseFiles(false).
				CanCreateDirectories(false).
				ShowHiddenFiles(true).
				PromptForSingleSelection()
		},
	)

	wails = application.New(application.Options{
		Name:        "Diskscope",
		Description: "See what's taking up space on your disk",
		Services:    []application.Service{application.NewService(disk)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Diskscope",
		Width:     1240,
		Height:    800,
		MinWidth:  760,
		MinHeight: 520,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 52,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(15, 17, 23),
		URL:              "/",
	})

	if err := wails.Run(); err != nil {
		log.Fatal(err)
	}
}
