// Package pluginpage serves plugin-owned HTML, CSS, and JavaScript assets from
// installed plugin packages to the system's isolated page frame. It is a
// transport service: it never builds plugin UI and exposes no plugin data.
package pluginpage

const (
	// PageBridgeChannel is the postMessage channel used between the system host
	// and a plugin page running in a sandboxed iframe.
	PageBridgeChannel = "playnux-plugin-page-v1"
	// PagePrefix is the URL prefix for plugin page assets:
	// /plugin-page/<pluginID>/<relative path>
	PagePrefix = "/plugin-page/"
	// RuntimePrefix is the URL prefix for the shared page runtime injected into
	// every served HTML page.
	RuntimePrefix = "/plugin-runtime/v1/"
)
