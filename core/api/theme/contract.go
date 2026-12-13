// Package theme owns theme package delivery and the versioned iframe bridge
// contract shared with the frontend runtime.
package theme

const (
	ThemeBridgeChannel  = "playnux:theme"
	ThemeBridgeVersion  = 2
	ThemeFramePrefix    = "/theme-view/"
	ThemeRuntimePrefix  = "/theme-runtime/v2/"
)

type MessageType string

const (
	MessageReady          MessageType = "ready"
	MessageState          MessageType = "state"
	MessageAction         MessageType = "action"
	MessageActionResult   MessageType = "actionResult"
	MessagePreferences    MessageType = "preferences"
	MessageRequest        MessageType = "request"
	MessageGameDataResult MessageType = "gameDataResult"
	MessageTrailerSources MessageType = "trailerSources"
)

type Request string

const (
	RequestGameData      Request = "gameData"
	RequestTrailerSource Request = "trailerSources"
)
