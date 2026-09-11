package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	if err := wails.Run(&options.App{
		Title:              "LiveFlow Admin",
		Width:              1180,
		Height:             760,
		MinWidth:           360,
		MinHeight:          480,
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "7926cd14-ab7a-4c23-aa08-20e176f51645"},
		AssetServer:        &assetserver.Options{Assets: assets},
		BackgroundColour:   &options.RGBA{R: 24, G: 24, B: 24, A: 1},
		OnStartup:          app.startup,
		Bind:               []interface{}{app},
	}); err != nil {
		println("Error:", err.Error())
	}
}
