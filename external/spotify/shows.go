package spotify

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/bjarneo/cliamp/playlist"
)

const showPrefix = "spotify:show:"

func showRow(id, name, publisher string) playlist.Track {
	return playlist.Track{
		Path:         showPrefix + id,
		Title:        name,
		Artist:       publisher,
		Album:        name,
		ProviderMeta: map[string]string{playlist.MetaKind: playlist.MetaKindPodcastShow},
	}
}

// ShowEpisodes returns a page of episodes in Spotify's order.
func (p *SpotifyProvider) ShowEpisodes(ctx context.Context, show playlist.Track, offset int) ([]playlist.Track, int, error) {
	id, ok := strings.CutPrefix(show.Path, showPrefix)
	if !ok || id == "" || offset < 0 {
		return nil, 0, fmt.Errorf("spotify: invalid show page")
	}
	if err := p.ensureSession(); err != nil {
		return nil, 0, err
	}
	// A page of unavailable episodes can still have a successor.
	for {
		rows, next, err := p.showEpisodesPage(ctx, id, show.Title, offset)
		if err != nil || len(rows) > 0 || next <= offset {
			return rows, next, err
		}
		offset = next
	}
}

func (p *SpotifyProvider) showEpisodesPage(ctx context.Context, id, name string, offset int) ([]playlist.Track, int, error) {
	items, next, err := p.episodeItems(ctx, id, offset, spotifyTrackPageSize)
	if err != nil {
		return nil, 0, err
	}
	var rows []playlist.Track
	for _, item := range items {
		if item != nil && item.ID != "" {
			rows = append(rows, episodeTrack(item, name))
		}
	}
	return rows, next, nil
}

func episodeTrack(item *spotifyItem, name string) playlist.Track {
	item.Type = "episode"
	item.Show.Name = name
	if item.URI == "" {
		item.URI = "spotify:episode:" + item.ID
	}
	return trackFromItem(item)
}

func (p *SpotifyProvider) episodeItems(ctx context.Context, id string, offset, limit int) ([]*spotifyItem, int, error) {
	q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	resp, err := p.webAPI(ctx, "GET", "/v1/shows/"+url.PathEscape(id)+"/episodes", q)
	if err != nil {
		return nil, 0, fmt.Errorf("spotify: load episodes: %w", err)
	}
	var page struct {
		Items []*spotifyItem `json:"items"`
		Next  string         `json:"next"`
	}
	if err := decodeBody(resp, &page); err != nil {
		return nil, 0, fmt.Errorf("spotify: parse episodes: %w", err)
	}
	if page.Next != "" && len(page.Items) > 0 {
		return page.Items, offset + len(page.Items), nil
	}
	return page.Items, 0, nil
}
