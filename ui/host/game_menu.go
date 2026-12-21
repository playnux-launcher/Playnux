package host

import (
	"strings"

	"github.com/playnux/core/plugins/api"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// RegisterGameMenu attaches GTK's context menu to game rows and covers.
func RegisterGameMenu(app *application.App, manifests []pluginapi.Manifest) {
	registerGameMenu(app, "en", manifests)
}

func (h *Host) SetInterfaceLanguage(language string) {
	h.mu.RLock()
	app := h.app
	h.mu.RUnlock()
	if app != nil {
		infos, err := h.core.GetPlugins(h.appContext(), "")
		if err != nil {
			return
		}
		manifests := make([]pluginapi.Manifest, 0, len(infos))
		for _, info := range infos {
			if info.Kind == pluginapi.KindTheme {
				continue
			}
			manifests = append(manifests, info.Manifest)
		}
		application.InvokeSync(func() { registerGameMenu(app, language, manifests) })
	}
}

func registerGameMenu(app *application.App, language string, manifests []pluginapi.Manifest) {
	menu := app.ContextMenu.New()
	add := func(english, portuguese, action string) {
		label := english
		if language == "pt-BR" {
			label = portuguese
		}
		menu.Add(label).OnClick(func(ctx *application.Context) {
			id := strings.TrimSpace(ctx.ContextMenuData())
			if id != "" {
				app.Event.Emit("library:game-menu", map[string]string{"id": id, "action": action})
			}
		})
	}
	add("Play", "Jogar", "play")
	add("View details", "Ver detalhes", "details")
	add("Hide from library", "Ocultar da biblioteca", "hide")
	menu.AddSeparator()
	add("Download metadata…", "Baixar metadados…", "metadata")
	add("Edit cover…", "Editar capa…", "cover")
	add("Edit icon…", "Editar ícone…", "icon")
	for _, manifest := range manifests {
		for _, item := range manifest.MenuActions {
			if item.Location != "game" {
				continue
			}
			label := item.Label
			if translated := manifest.Translations[language][item.Label]; translated != "" {
				label = translated
			}
			label = manifest.Name + " · " + label
			menu.Add(label).OnClick(func(ctx *application.Context) {
				id := strings.TrimSpace(ctx.ContextMenuData())
				if id == "" {
					return
				}
				data := map[string]string{"id": id, "plugin_id": manifest.ID}
				if item.ScreenID != "" {
					data["screen_id"] = item.ScreenID
				} else {
					data["action_id"] = item.ActionID
				}
				app.Event.Emit("library:plugin-menu", data)
			})
		}
	}
	menu.AddSeparator()
	add("Launch options…", "Propriedades de inicialização…", "launch")
	app.ContextMenu.Add("playnux-game", menu)
}
