package model

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/provider"
)

type homeTestProvider struct{ commandsTestProvider }

func (homeTestProvider) HomeRows(lists []playlist.PlaylistInfo) []provider.HomeRow {
	rows := []provider.HomeRow{{PlaylistInfo: lists[0]}, {
		PlaylistInfo: playlist.PlaylistInfo{ID: "recent", Name: "Recently Played", Section: "Library"},
		Tracks:       func(context.Context) ([]playlist.Track, error) { return []playlist.Track{{Title: "Song"}}, nil },
	}}
	for _, list := range lists[1:] {
		rows = append(rows, provider.HomeRow{PlaylistInfo: list})
	}
	return rows
}

func (homeTestProvider) HomeShows(context.Context) ([]provider.HomeRow, error) {
	return []provider.HomeRow{{PlaylistInfo: playlist.PlaylistInfo{ID: "show", Name: "Podcast", Section: "Podcasts"}, Media: &playlist.Track{Title: "Podcast", ProviderMeta: map[string]string{playlist.MetaKind: playlist.MetaKindPodcastShow}}}}, nil
}

func (homeTestProvider) HomeEpisodes(context.Context, []provider.HomeRow) ([]provider.HomeRow, error) {
	return []provider.HomeRow{{PlaylistInfo: playlist.PlaylistInfo{ID: "episode", Name: "Episode", Section: "Latest Episodes"}, Media: &playlist.Track{Title: "Episode", Artist: "Show Name"}, Detail: "Today"}}, nil
}

func (homeTestProvider) ShowEpisodes(context.Context, playlist.Track, int) ([]playlist.Track, int, error) {
	return []playlist.Track{{Title: "First episode"}}, 0, nil
}

func TestProviderHome(t *testing.T) {
	m := newLayoutTestModel(150, 36)
	m.provider = homeTestProvider{commandsTestProvider{name: "Music"}}
	m.focus = focusProvider
	m.recomputeLayout()
	lists := []playlist.PlaylistInfo{{ID: "library", Section: "Library"}, {ID: "album", Section: "Albums"}, {ID: "owned", Section: "Playlists"}}
	msg := playlistsLoadedMsg{playlists: lists, providerName: "Music"}
	if m.handlePlaylistsLoaded(msg) != nil || len(m.provPane.lists) != 3 {
		t.Fatal("unexpected Home without opt-in")
	}
	m.providerColumns = true
	cmd := m.handlePlaylistsLoaded(msg)
	if len(m.provPane.lists) != 4 || cmd == nil {
		t.Fatal("library must be usable before podcasts load")
	}
	m.provPane.cursor = 2
	cmd = m.handleHomeLoaded(cmd().(homeLoadedMsg))
	if cmd == nil || len(m.provPane.lists) != 5 {
		t.Fatal("missing shows")
	}
	episodes := cmd().(homeLoadedMsg)
	stale := episodes
	stale.gen++
	m.handleHomeLoaded(stale)
	if len(m.provPane.lists) != 5 {
		t.Fatal("stale episodes accepted")
	}
	m.handleHomeLoaded(episodes)
	if len(m.provPane.lists) != 6 || m.provPane.cursor != 2 || m.handlePlaylistsLoaded(msg) != nil {
		t.Fatal("lost cursor or fetched cached episodes")
	}
	if saved, ok := m.cachedProviderLists("Music"); !ok || len(saved) != 3 {
		t.Fatal("home shortcuts leaked into playlist cache")
	}
	body := stripAnsi(m.renderProviderList())
	top, _, _ := strings.Cut(body, "\n")
	_, below, _ := strings.Cut(body, "Latest Episodes")
	_, below, _ = strings.Cut(below, "\n")
	episodeRow, _, _ := strings.Cut(below, "\n")
	if !strings.Contains(top, "Podcasts") || !strings.Contains(episodeRow, "Episode") ||
		strings.Contains(body, "Show Name") || !strings.HasSuffix(episodeRow, "Today") {
		t.Fatalf("unexpected layout:\n%s", body)
	}
	esc := tea.KeyPressMsg{Code: tea.KeyEsc}
	before := m.playlist.Len()
	m.handleSearchOverlayResults(m.openProviderList(1)().(searchOverlayResultsMsg))
	if m.searchOverlay.results[0].Title != "Song" {
		t.Fatal("missing tracks")
	}
	m.handleSearchOverlayKey(esc)
	if m.searchOverlay.visible {
		t.Fatal("Back must leave the results")
	}
	m.handleSearchOverlayAlbumTracks(m.openProviderList(4)().(searchOverlayAlbumTracksMsg))
	if m.searchOverlay.results[0].Title != "First episode" {
		t.Fatal("missing episodes")
	}
	m.handleSearchOverlayKey(esc)
	if m.searchOverlay.visible || m.playlist.Len() != before {
		t.Fatal("browsing changed the queue or failed to return home")
	}
}

type homeTestArtists struct{ commandsTestProvider }

func (homeTestArtists) Artists() ([]provider.ArtistInfo, error) {
	return []provider.ArtistInfo{{ID: "artist", Name: "Artist"}}, nil
}
func (homeTestArtists) ArtistAlbums(id string) ([]provider.AlbumInfo, error) {
	return []provider.AlbumInfo{{ID: id + "-album", Name: "Album"}}, nil
}
func (homeTestArtists) AlbumTracks(id string) ([]playlist.Track, error) {
	return []playlist.Track{{Title: id + "-track"}}, nil
}

func TestHomeArtistNavigation(t *testing.T) {
	m := newLayoutTestModel(120, 30)
	m.focus = focusProvider
	m.provider = commandsTestProvider{name: "Music"}
	before := m.playlist.Len()
	row := provider.HomeRow{Artists: homeTestArtists{commandsTestProvider{name: "Music"}}}
	m.handleNavArtistsLoaded(m.openHomeRow(row)().(navArtistsLoadedMsg))
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.handleNavAlbumsLoaded(m.handleNavBrowserKey(enter)().(navAlbumsLoadedMsg))
	m.handleNavTracksLoaded(m.handleNavBrowserKey(enter)().(navTracksLoadedMsg))
	if got := m.navBrowser.tracks; len(got) != 1 || got[0].Title != "artist-album-track" {
		t.Fatalf("tracks: %v", got)
	}
	for range 3 {
		m.handleNavBrowserKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	}
	if m.navBrowser.visible || m.focus != focusProvider || m.playlist.Len() != before {
		t.Fatal("expected unchanged queue and return to home")
	}
}

func TestHomeCollectionCancel(t *testing.T) {
	m := newLayoutTestModel(80, 24)
	m.provider = homeTestProvider{commandsTestProvider{name: "Music"}}
	cmd := m.openHomeRow(provider.HomeRow{Tracks: func(ctx context.Context) ([]playlist.Track, error) {
		if ctx.Err() == nil {
			t.Error("request still live after closing Home collection")
		}
		return []playlist.Track{{Title: "stale"}}, nil
	}})
	m.handleSearchOverlayKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	m.handleSearchOverlayResults(cmd().(searchOverlayResultsMsg))
	if m.searchOverlay.visible || len(m.searchOverlay.results) != 0 {
		t.Fatal("late reply reopened Home collection")
	}
}
