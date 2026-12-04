package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

const appVersion = "0.2.2"

//go:generate go-winres make --in build/windows/winres.json --arch amd64 --out rsrc

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "LoadoutVault",
		Width:            1120,
		Height:           760,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 8, G: 13, B: 20, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnBeforeClose: func(context.Context) bool {
			return app.writing.Load() > 0
		},
		Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "loadout-vault",
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
