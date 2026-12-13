package metadata

// Policy controls which sources are queried and how their results are applied.
// The caller persists the policy; the metadata service only executes it.
type Policy struct {
	Sources []string
	Mode    string
}

const (
	// SourceStore represents the store's own official data.
	SourceStore = "store"
	// ModeMissing fills in only empty fields.
	ModeMissing = "missing"
	// ModeReplace overwrites the fields with the source's data.
	ModeReplace = "replace"
)
