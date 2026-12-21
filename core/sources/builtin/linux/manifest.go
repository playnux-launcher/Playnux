package linux

import "github.com/playnux/core/plugins/api"

func (p *Provider) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion:      pluginapi.SupportedAPIVersion,
		APIMinorVersion: pluginapi.SupportedAPIMinorVersion,
		ID:              "linux",
		Name:            "Local games",
		Version:         "1.0.1",
		Description:     "System .desktop shortcuts and Flatpak games.",
		Kind:            pluginapi.KindStore,
		Capabilities: []pluginapi.Capability{
			pluginapi.CapabilityLocalLibrary,
			pluginapi.CapabilityLibrary,
			pluginapi.CapabilityLaunch,
		},
		Actions: []pluginapi.UIAction{
			{ID: "linux.list-candidates", Type: "plugin"},
			{ID: "linux.add-games", Type: "plugin"},
		},
		Screens: []pluginapi.PluginScreen{
			{ID: "local", Title: "Local games", Description: "Choose system shortcuts and Flatpak apps to add to your library.", Page: "pages/local.html"},
		},
		MenuActions: []pluginapi.MenuAction{
			{ID: "open-local", Label: "Add local games", Location: "app", ScreenID: "local"},
		},
		Translations: map[string]map[string]string{
			"pt-BR": {
				"Local games": "Jogos locais",
				"Choose system shortcuts and Flatpak apps to add to your library.": "Escolha atalhos do sistema e aplicativos Flatpak para adicionar à biblioteca.",
				"Add local games":                "Adicionar jogos locais",
				"Search apps…":                   "Buscar aplicativos…",
				"Refresh":                        "Atualizar",
				"Add selected":                   "Adicionar selecionados",
				"Finding apps…":                  "Procurando aplicativos…",
				"No game apps found.":            "Nenhum aplicativo de jogo encontrado.",
				"{0} · Already in the library":   "{0} · Já está na biblioteca",
				"Select at least one app.":       "Selecione pelo menos um aplicativo.",
				"{0} apps added to the library.": "{0} aplicativos adicionados à biblioteca.",
				"All discovered apps are already in the library.": "Todos os aplicativos encontrados já estão na biblioteca.",
			},
		},
	}
}
