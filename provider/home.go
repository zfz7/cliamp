package provider

import (
	"context"

	"github.com/bjarneo/cliamp/playlist"
)

// HomeProvider adds a presentation of the existing lists to the provider pane.
// HomeRows runs on the UI thread. The two optional collections load in order
// off that thread, so the library remains available while episodes arrive.
type HomeProvider interface {
	HomeRows(lists []playlist.PlaylistInfo) []HomeRow
	HomeShows(context.Context) ([]HomeRow, error)
	HomeEpisodes(context.Context, []HomeRow) ([]HomeRow, error)
}

// HomeRow keeps navigation destinations out of Playlists and save pickers.
// An ordinary playlist has no action and retains its original ID.
type HomeRow struct {
	playlist.PlaylistInfo
	Tracks  func(context.Context) ([]playlist.Track, error)
	Artists playlist.Provider
	Media   *playlist.Track // show to browse or episode to play
	Detail  string
}
