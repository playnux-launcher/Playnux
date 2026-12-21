package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"

	coreapp "github.com/playnux/core/app"
	"github.com/playnux/ui/host"
	"github.com/playnux/ui/internal/release"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The frontend compiled by Vite is embedded in the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/window-icon.png
var appIcon []byte

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Playnux " + release.Version())
		return
	}
	markStartup("main entry")
	dbPath, err := coreapp.DefaultDBPath()
	if err != nil {
		log.Fatalf("resolve data directory: %v", err)
	}

	service := host.New(nil)
	externalProviders, plugins, pluginLoadFailures := loadExternalPlugins()
	markStartup("plugins loaded")
	providers := append(defaultProviders(), externalProviders...)
	core, err := coreapp.New(dbPath, service, service, providers, plugins)
	if err != nil {
		log.Fatalf("open Playnux database at %s: %v", dbPath, err)
	}
	builtinThemeAssets, err := fs.Sub(assets, "frontend/dist/theme-view/theme-playnite-dark")
	if err != nil {
		log.Fatalf("open embedded Playnux Dark package: %v", err)
	}
	core.SetBuiltinThemeAssets(builtinThemeAssets)
	for _, failure := range pluginLoadFailures {
		if failure.PluginID != "" {
			core.RecordPluginFailure(failure.PluginID, failure.Name, failure.Err.Error())
		}
	}
	markStartup("core and database")
	core.SetGameplaySink(service)
	host.SetCore(service, core)

	programName := os.Getenv("PLAYNUX_RUN_DESKTOP_ID")
	if programName == "" {
		programName = "playnux"
	}
	app := application.New(application.Options{
		Name:        "Playnux",
		Description: "Your game library on Linux",
		Icon:        appIcon,
		Linux: application.LinuxOptions{
			ProgramName: programName,
		},
		Services: []application.Service{
			application.NewService(service),
		},
		Assets: application.AssetOptions{
			Handler: core.ServeAssets(application.AssetFileServerFS(assets)),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	markStartup("application created")
	gpuAcceleration := coreapp.DefaultUISettings().GPUAcceleration
	if preferences, err := core.GetPreferences(context.Background(), ""); err != nil {
		log.Printf("read appearance preferences: %v", err)
	} else {
		gpuAcceleration = preferences.Appearance.GPUAcceleration
	}
	gpuPolicy := application.WebviewGpuPolicyAlways
	if !gpuAcceleration {
		gpuPolicy = application.WebviewGpuPolicyNever
	}

	width, height, minWidth, minHeight := host.FitWindowToScreen(app, 1280, 800, 960, 620)
	options := application.WebviewWindowOptions{
		Title:                      "Playnux",
		Width:                      width,
		Height:                     height,
		MinWidth:                   minWidth,
		MinHeight:                  minHeight,
		BackgroundColour:           application.NewRGB(11, 13, 18),
		URL:                        "/",
		DefaultContextMenuDisabled: true,
		Linux: application.LinuxWindow{
			WebviewGpuPolicy: gpuPolicy,
		},
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 42,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	}
	preparePlayback := host.PrepareTrailerPlayback(&options)
	window := app.Window.NewWithOptions(options)
	preparePlayback(window)
	markStartup("window created")
	host.Attach(service, app, window)
	host.RegisterGameMenu(app, core.Plugins())

	// The screen is only known after the GTK loop starts. Reapply the limit on
	// first load in case the window was created before that.
	window.OnWindowEvent(events.Linux.WindowLoadFinished, func(*application.WindowEvent) {
		markStartup("window load finished")
		width, height, minWidth, minHeight := host.FitWindowToScreen(app, 1280, 800, 960, 620)
		window.SetSize(width, height)
		window.SetMinSize(minWidth, minHeight)
		window.Center()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if err := host.RelaunchAfterShutdown(service); err != nil {
		log.Printf("could not restart Playnux: %v", err)
	}
}
