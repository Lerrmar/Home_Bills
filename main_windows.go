package main

import (
	"embed"
	"golang.org/x/sys/windows"
	"log"
	"unsafe"

	"github.com/Lerrmar/Home_Bills/internal/app"
	"github.com/Lerrmar/Home_Bills/internal/storage"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	woptions "github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Avoid opening/migrating the same profile from two application instances.
	name, _ := windows.UTF16PtrFromString("Local\\HomeBills.Database.8")
	mutex, e := windows.CreateMutex(nil, false, name)
	if mutex == 0 || e == windows.ERROR_ALREADY_EXISTS {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide("Home Bills уже запущен. Откройте окно через значок в трее."))), uintptr(unsafe.Pointer(wide("Home Bills"))), 0x40)
		return
	}
	defer windows.CloseHandle(mutex)
	svc := app.New(nil)
	if dir, err := storage.DefaultDir(); err == nil {
		if db, err := storage.Open(dir); err == nil {
			defer db.Close()
			svc = app.New(db)
		}
	}
	desktop := &Desktop{svc: svc}
	// If storage fails, still start the window: Bootstrap surfaces a safe error.
	if err := wails.Run(&options.App{
		Title: "Home Bills", Width: 1120, Height: 760, MinWidth: 720, MinHeight: 540,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: options.NewRGB(244, 247, 246),
		Bind:             []interface{}{svc, desktop},
		OnStartup:        desktop.startup,
		OnDomReady:       desktop.restoreWindow,
		OnBeforeClose:    desktop.beforeClose,
		OnShutdown:       desktop.shutdown,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: false},
		Windows:          &woptions.Options{WebviewIsTransparent: false, WindowIsTranslucent: false},
	}); err != nil {
		log.Print("Home Bills: не удалось запустить окно")
	}
}
