package spotify

import (
	"net/http"
	"testing"

	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/provider"
)

func TestHomeCollections(t *testing.T) {
	p := stubSpotifyAPI("client", map[string]func(*http.Request) *http.Response{
		"/v1/me/player/recently-played": apiResponse(200, `{"items":[{"track":{"id":"r","name":"Recent"}}],"next":"cursor"}`),
		"/v1/me/top/tracks":             apiResponse(200, `{"items":[null,{"id":"t","name":"Popular"}]}`),
		"/v1/me/episodes": func(r *http.Request) *http.Response {
			if r.URL.Query().Get("offset") == "1" {
				return apiResponse(200, `{"items":[{"episode":{"id":"e","name":"Saved","show":{"name":"Show"}}}]}`)(r)
			}
			return apiResponse(200, `{"items":[{"episode":null}],"next":"more"}`)(r)
		},
		"/v1/me/top/artists": apiResponse(200, `{"items":[{"id":"top","name":"Artist"}]}`),
		"/v1/me/following": func(r *http.Request) *http.Response {
			if r.URL.Query().Get("type") != "artist" {
				t.Error("missing artist type")
			}
			if r.URL.Query().Get("after") == "a" {
				return apiResponse(200, `{"artists":{"items":[{"id":"b","name":"B"}]}}`)(r)
			}
			return apiResponse(200, `{"artists":{"items":[{"id":"a","name":"A"}],"next":"more","cursors":{"after":"a"}}}`)(r)
		},
		"/v1/artists/top/albums": apiResponse(200, `{"items":[{"id":"album","name":"Name","release_date":"2020","total_tracks":4}]}`),
	})
	lists := []playlist.PlaylistInfo{{ID: savedTracksPlaylistID, Section: "Library"}, {ID: "o", Section: "Your playlists"}, {ID: "f", Section: "Followed playlists"}, {ID: "a", Section: savedAlbumSection}}
	rows := p.HomeRows(lists)
	if len(rows) != 9 || rows[6].Section != "Albums" || rows[7].ID != "o" || rows[8].ID != "f" || rows[8].Section != "Playlists" || lists[2].Section != "Followed playlists" {
		t.Fatalf("home order or source mutation: %+v", rows)
	}
	for _, tc := range []struct {
		idx  int
		path string
	}{{1, "spotify:track:r"}, {2, "spotify:track:t"}, {5, "spotify:episode:e"}} {
		got, err := rows[tc.idx].Tracks(t.Context())
		if err != nil || len(got) != 1 || got[0].Path != tc.path {
			t.Fatalf("%s: %v, %v", rows[tc.idx].Name, got, err)
		}
	}
	for _, tc := range []struct {
		idx, count int
		first      string
	}{{3, 1, "top"}, {4, 2, "a"}} {
		b := rows[tc.idx].Artists.(provider.ArtistBrowser)
		artists, err := b.Artists()
		if err != nil || len(artists) != tc.count || artists[0].ID != tc.first {
			t.Fatalf("%s: %v, %v", rows[tc.idx].Name, artists, err)
		}
	}
	albums, err := rows[3].Artists.(provider.ArtistBrowser).ArtistAlbums("top")
	if err != nil || len(albums) != 1 || albums[0].Year != 2020 || albums[0].TrackCount != 4 {
		t.Fatalf("albums: %v, %v", albums, err)
	}
}

func TestHomePodcasts(t *testing.T) {
	p := stubSpotifyAPI("client", map[string]func(*http.Request) *http.Response{
		"/v1/me/shows": apiResponse(200, `{"items":[{"show":{"id":"a","name":"Alpha"}},null,{"show":{"id":"b","name":"Beta"}}]}`),
		"/v1/shows/a/episodes": func(r *http.Request) *http.Response {
			if r.URL.Query().Get("limit") != "5" {
				t.Error("wrong preview size")
			}
			return apiResponse(200, `{"items":[{"id":"1","release_date":"2020-01-01"},{"id":"2","is_playable":false}]}`)(r)
		},
		"/v1/shows/b/episodes": apiResponse(200, `{"items":[{"id":"3","name":"New","release_date":"2022-02-02"},{"id":"1"}]}`),
		"/v1/shows/c/episodes": apiResponse(403, `{}`),
	})
	shows, err := p.HomeShows(t.Context())
	if err != nil || len(shows) != 2 || !shows[0].Media.IsPodcastShow() {
		t.Fatalf("shows: %v, %v", shows, err)
	}
	for _, partial := range []bool{false, true} {
		if partial {
			shows = append(shows, provider.HomeRow{PlaylistInfo: playlist.PlaylistInfo{ID: showPrefix + "c"}})
		}
		rows, err := p.HomeEpisodes(t.Context(), shows)
		if (err != nil) != partial || len(rows) != 2 || rows[0].ID != "spotify:episode:3" || rows[0].Media.Artist != "Beta" || rows[0].Detail != "2022-02-02" {
			t.Fatalf("preview: %v, %v", rows, err)
		}
	}
}
