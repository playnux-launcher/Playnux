package game

// GameQuery selects a view of the library. Every field is optional: a zero
// query returns the whole visible library, ordered by the library default.
type GameQuery struct {
	Search  string       `json:"search,omitempty"`
	Fields  []string     `json:"fields,omitempty"`
	Filters *GameFilters `json:"filters,omitempty"`
	Sort    *GameSort    `json:"sort,omitempty"`
	Limit   int          `json:"limit,omitempty"`
	Offset  int          `json:"offset,omitempty"`
}

// GameFilters combines its groups with AND. Values inside Source are combined
// with OR. Hidden games are excluded unless Hidden is true. All, Any and Not
// nest filters: All requires every child, Any requires at least one, and Not
// negates its child.
type GameFilters struct {
	Installed *bool         `json:"installed,omitempty"`
	Favorite  *bool         `json:"favorite,omitempty"`
	Recent    *bool         `json:"recent,omitempty"`
	Hidden    *bool         `json:"hidden,omitempty"`
	Source    []string      `json:"source,omitempty"`
	All       []GameFilters `json:"all,omitempty"`
	Any       []GameFilters `json:"any,omitempty"`
	Not       *GameFilters  `json:"not,omitempty"`
}

// GameSort names a supported sort field and an optional order ("asc" default,
// or "desc"). Supported fields: name, playtime, last_activity, added,
// release_date, critic_score, community_score.
type GameSort struct {
	Field string `json:"field"`
	Order string `json:"order,omitempty"`
}

// GameCounts reports the visible library totals for the sidebar. Counts ignore
// search, filters and pagination so they stay stable while the user browses.
type GameCounts struct {
	All       int `json:"all"`
	Installed int `json:"installed"`
	Favorites int `json:"favorites"`
	Recent    int `json:"recent"`
}

// GamePage is the result of GetGames. Each item is a projected game object
// using the same JSON field names as Game. Sources lists the source IDs present
// in the visible library.
type GamePage struct {
	Items   []map[string]any `json:"items"`
	Total   int              `json:"total"`
	Limit   int              `json:"limit"`
	Offset  int              `json:"offset"`
	Counts  GameCounts       `json:"counts"`
	Sources []string         `json:"sources"`
}

// GameViewSpec is the database-level query plan for GetGames. The library
// fills the view rules (view filters, unification and priority) and the
// database performs filtering, grouping, ordering and pagination in SQL.
type GameViewSpec struct {
	Hidden            bool         `json:"hidden,omitempty"`
	Search            string       `json:"search,omitempty"`
	Filters           *GameFilters `json:"filters,omitempty"`
	Sort              *GameSort    `json:"sort,omitempty"`
	Limit             int          `json:"limit,omitempty"`
	Offset            int          `json:"offset,omitempty"`
	ExcludeIDs        []string     `json:"exclude_ids,omitempty"`
	UnresolvedPlugins []string     `json:"unresolved_plugins,omitempty"`
	SyncedPlugins     []string     `json:"synced_plugins,omitempty"`
	Unify             bool         `json:"unify,omitempty"`
	UnifiablePlugins  []string     `json:"unifiable_plugins,omitempty"`
	Priority          []string     `json:"priority,omitempty"`
}
