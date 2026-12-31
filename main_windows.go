package main

import (
	"embed"
	"log"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/connections"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	svc := app.New(nil)
	if dir, err := storage.DefaultDir(); err == nil {
		if db, err := storage.Open(dir); err == nil {
			defer db.Close()
			svc = app.New(db)
		}
	}
	manager := connections.NewWindowsManager()
	desktop := &Desktop{svc: svc}
	// If storage fails, still start the window: Bootstrap surfaces a safe error.
	if err := wails.Run(&options.App{
		Title: "Home Bills", Width: 1120, Height: 760, MinWidth: 720, MinHeight: 540,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: options.NewRGB(244, 247, 246),
		Bind:             []interface{}{svc, desktop, manager},
		OnStartup:        desktop.startup,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: false},
		Windows:          &windows.Options{WebviewIsTransparent: false, WindowIsTranslucent: false},
	}); err != nil {
		log.Print("Home Bills: не удалось запустить окно")
	}
}
