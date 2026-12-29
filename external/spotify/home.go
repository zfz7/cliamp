package spotify

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/provider"
)

// HomeRows projects a copy so the classic list, cache and playlist writers
// keep their original IDs, ownership sections and order.
func (p *SpotifyProvider) HomeRows(lists []playlist.PlaylistInfo) []provider.HomeRow {
	var rows, albums, playlists []provider.HomeRow
	for _, item := range lists {
		switch item.Section {
		case "Library":
			rows = append(rows, provider.HomeRow{PlaylistInfo: item})
		case savedAlbumSection:
			item.Section = "Albums"
			albums = append(albums, provider.HomeRow{PlaylistInfo: item})
		default:
			item.Section = "Playlists"
			playlists = append(playlists, provider.HomeRow{PlaylistInfo: item})
		}
	}
	for _, dest := range []struct{ id, name string }{
		{"recent", "Recently Played"}, {"tracks", "Top Tracks"}, {"top", "Top Artists"},
		{"following", "Followed Artists"}, {"episodes", "Saved Episodes"},
	} {
		row := provider.HomeRow{PlaylistInfo: playlist.PlaylistInfo{ID: "spotify:home:" + dest.id, Name: dest.name, Section: "Library"}}
		switch dest.id {
		case "top", "following":
			row.Artists = &homeArtists{SpotifyProvider: p, top: dest.id == "top", ctx: context.Background()}
		default:
			row.Tracks = func(ctx context.Context) ([]playlist.Track, error) { return p.homeTracks(ctx, dest.id) }
		}
		rows = append(rows, row)
	}
	rows = append(rows, albums...)
	return append(rows, playlists...)
}

// homePages follows offset pages without sending credentials to a URL from
// the response. The recently played view deliberately shows one recent window.
func homePages[T any](ctx context.Context, p *SpotifyProvider, path string, visit func(T)) error {
	if err := p.ensureSession(); err != nil {
		return err
	}
	query := url.Values{"limit": {"50"}}
	for offset := 0; ; {
		if offset > 0 {
			query.Set("offset", strconv.Itoa(offset))
		}
		resp, err := p.webAPI(ctx, "GET", path, query)
		if err != nil {
			return fmt.Errorf("spotify: load %s: %w", path, err)
		}
		var page struct {
			Items []T
			Next  string
		}
		if err := decodeBody(resp, &page); err != nil {
			return fmt.Errorf("spotify: parse %s: %w", path, err)
		}
		for _, item := range page.Items {
			visit(item)
		}
		if page.Next == "" || len(page.Items) == 0 || path == "/v1/me/player/recently-played" {
			return nil
		}
		offset += len(page.Items)
	}
}

func (p *SpotifyProvider) homeTracks(ctx context.Context, id string) ([]playlist.Track, error) {
	var tracks []playlist.Track
	add := func(item *spotifyItem) {
		if item == nil || item.ID == "" {
			return
		}
		if id == "episodes" {
			item.Type = "episode"
			item.URI = "spotify:episode:" + item.ID
		}
		tracks = append(tracks, trackFromItem(item))
	}
	var err error
	switch id {
	case "tracks":
		err = homePages(ctx, p, "/v1/me/top/tracks", add)
	case "recent":
		err = homePages(ctx, p, "/v1/me/player/recently-played", func(item struct{ Track *spotifyItem }) { add(item.Track) })
	case "episodes":
		err = homePages(ctx, p, "/v1/me/episodes", func(item struct{ Episode *spotifyItem }) { add(item.Episode) })
	}
	return tracks, err
}

// homeArtists scopes the two artist lists to Home and reuses the existing
// artist -> album -> track browser without changing Spotify's default menu.
type homeArtists struct {
	*SpotifyProvider
	top bool
	ctx context.Context
}

func (a homeArtists) WithContext(ctx context.Context) any {
	a.ctx = ctx
	return &a
}

func (a *homeArtists) BrowseLabels() (string, string) {
	if a.top {
		return "Top Artist", "Album"
	}
	return "Followed Artist", "Album"
}

func (a *homeArtists) AlbumTracks(id string) ([]playlist.Track, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	return a.AlbumTracksContext(ctx, id)
}

func (a *homeArtists) Artists() ([]provider.ArtistInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	type artist struct{ ID, Name string }
	var artists []provider.ArtistInfo
	add := func(item artist) {
		if item.ID != "" {
			artists = append(artists, provider.ArtistInfo{ID: item.ID, Name: item.Name})
		}
	}
	if a.top {
		err := homePages(ctx, a.SpotifyProvider, "/v1/me/top/artists", add)
		return artists, err
	}
	if err := a.ensureSession(); err != nil {
		return nil, err
	}
	q := url.Values{"limit": {"50"}, "type": {"artist"}}
	for {
		resp, err := a.webAPI(ctx, "GET", "/v1/me/following", q)
		if err != nil {
			return nil, fmt.Errorf("spotify: followed artists: %w", err)
		}
		var page struct {
			Artists struct {
				Items   []artist
				Next    string
				Cursors struct{ After string }
			}
		}
		if err := decodeBody(resp, &page); err != nil {
			return nil, fmt.Errorf("spotify: parse followed artists: %w", err)
		}
		for _, item := range page.Artists.Items {
			add(item)
		}
		after := page.Artists.Cursors.After
		if page.Artists.Next == "" || after == "" || after == q.Get("after") {
			return artists, nil
		}
		q.Set("after", after)
	}
}

func (a *homeArtists) ArtistAlbums(id string) ([]provider.AlbumInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	var albums []provider.AlbumInfo
	err := homePages(ctx, a.SpotifyProvider, "/v1/artists/"+url.PathEscape(id)+"/albums", func(item spotifyAlbumItem) {
		if item.ID != "" {
			albums = append(albums, provider.AlbumInfo{
				ID: item.ID, Name: item.Name, Artist: artistNames(item.Artists),
				ArtistID: id, Year: provider.YearFromDate(item.ReleaseDate), TrackCount: item.TotalTracks,
			})
		}
	})
	return albums, err
}

func (p *SpotifyProvider) HomeShows(ctx context.Context) ([]provider.HomeRow, error) {
	var shows []provider.HomeRow
	type savedShow struct {
		Show struct{ ID, Name, Publisher string }
	}
	err := homePages(ctx, p, "/v1/me/shows", func(item savedShow) {
		s := item.Show
		if s.ID == "" {
			return
		}
		track := showRow(s.ID, s.Name, s.Publisher)
		shows = append(shows, provider.HomeRow{
			PlaylistInfo: playlist.PlaylistInfo{ID: track.Path, Name: s.Name, Section: "Podcasts"},
			Media:        &track,
		})
	})
	return shows, err
}

func (p *SpotifyProvider) HomeEpisodes(ctx context.Context, shows []provider.HomeRow) ([]provider.HomeRow, error) {
	// Query sequentially to avoid bursts. Reuse Spotify's retry and quota
	// handling and stop on failure, keeping the episodes already received.
	var episodes []provider.HomeRow
	seen := make(map[string]bool)
	var loadErr error
	for _, show := range shows {
		id, ok := strings.CutPrefix(show.ID, showPrefix)
		if !ok || id == "" {
			continue
		}
		items, _, err := p.episodeItems(ctx, id, 0, 5)
		if err != nil {
			loadErr = err
			// A removed show shouldn't hide the rest of the feed.
			if errors.Is(err, playlist.ErrNotFound) {
				continue
			}
			break
		}
		for _, item := range items {
			if item == nil || item.ID == "" || seen[item.ID] {
				continue
			}
			t := episodeTrack(item, show.Name)
			if t.Unplayable {
				continue
			}
			seen[item.ID] = true
			episodes = append(episodes, provider.HomeRow{
				PlaylistInfo: playlist.PlaylistInfo{ID: t.Path, Name: t.Title, Section: "Latest Episodes"},
				Media:        &t, Detail: item.ReleaseDate,
			})
		}
	}
	slices.SortStableFunc(episodes, func(a, b provider.HomeRow) int { return strings.Compare(b.Detail, a.Detail) })
	episodes = episodes[:min(10, len(episodes))]
	now := time.Now()
	for i := range episodes {
		switch episodes[i].Detail {
		case now.Format("2006-01-02"):
			episodes[i].Detail = "Today"
		case now.AddDate(0, 0, -1).Format("2006-01-02"):
			episodes[i].Detail = "Yesterday"
		}
	}
	return episodes, loadErr
}
