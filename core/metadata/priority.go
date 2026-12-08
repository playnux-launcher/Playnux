package metadata

const (
	// SourceStore represents the store's own official data.
	SourceStore = "store"
	// ModeMissing fills in only empty fields.
	ModeMissing = "missing"
	// ModeReplace overwrites the fields with the source's data.
	ModeReplace = "replace"
)
