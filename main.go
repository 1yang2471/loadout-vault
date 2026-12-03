package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

const appVersion = "0.1.0"

//go:generate go-winres simply --arch amd64 --icon build/windows/icon.png --manifest gui --product-name LoadoutVault --file-description "LoadoutVault settings snapshot tool" --file-version 0.1.0 --product-version 0.1.0 --copyright MIT --original-filename LoadoutVault.exe --out rsrc

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "LoadoutVault",
		Width:            1120,
		Height:           760,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 246, G: 245, B: 242, A: 1},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "loadout-vault",
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
