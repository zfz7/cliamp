package model

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/bjarneo/cliamp/playlist"
	"github.com/bjarneo/cliamp/provider"
)

// Only the pane sees Home destinations. Cache and save the original playlists.
type providerHome struct {
	base            []playlist.PlaylistInfo
	actions         map[string]provider.HomeRow
	shows, episodes []provider.HomeRow
	loaded          time.Time
}

type homeLoadedMsg struct {
	gen      uint64
	name     string
	rows     []provider.HomeRow
	episodes bool
	err      error
}

func (m Model) homeSource() (provider.HomeProvider, bool) {
	if !m.providerColumns || m.headless {
		return nil, false
	}
	return provider.As[provider.HomeProvider](m.provider)
}

func (m *Model) homeLists(source provider.HomeProvider, lists []playlist.PlaylistInfo) []playlist.PlaylistInfo {
	h := &m.ensureRuntime().home
	h.base = lists
	h.actions = make(map[string]provider.HomeRow)
	rows := source.HomeRows(lists)
	rows = append(rows, h.shows...)
	rows = append(rows, h.episodes...)
	out := make([]playlist.PlaylistInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.PlaylistInfo)
		if row.Media != nil || row.Artists != nil || row.Tracks != nil {
			h.actions[row.ID] = row
		}
	}
	return out
}

func (m *Model) fetchHome(source provider.HomeProvider, episodes bool) tea.Cmd {
	h := &m.ensureRuntime().home
	if !episodes && time.Since(h.loaded) < 5*time.Minute {
		return nil
	}
	ctx := m.listsContext()
	shows := h.shows
	gen, name := m.requests.provider, m.provider.Name()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		msg := homeLoadedMsg{gen: gen, name: name, episodes: episodes}
		if episodes {
			msg.rows, msg.err = source.HomeEpisodes(ctx, shows)
		} else {
			msg.rows, msg.err = source.HomeShows(ctx)
		}
		return msg
	}
}

func (m *Model) handleHomeLoaded(msg homeLoadedMsg) tea.Cmd {
	source, ok := m.homeSource()
	if !ok || msg.gen != m.requests.provider || !m.isActiveProvider(msg.name) {
		return nil
	}
	h := &m.ensureRuntime().home
	if msg.err != nil {
		m.status.Warningf(statusTTLLong, "%s: %s", msg.name, msg.err)
		if len(msg.rows) == 0 {
			return nil
		}
	}
	if msg.episodes {
		h.episodes = msg.rows
	} else {
		h.shows = msg.rows
		if len(msg.rows) == 0 {
			h.episodes = nil
		}
	}
	m.replaceProviderLists(h.base)
	if msg.err != nil {
		return nil
	}
	if !msg.episodes && len(h.shows) > 0 {
		return m.fetchHome(source, true)
	}
	h.loaded = time.Now()
	return nil
}

func (m *Model) homeAction(id string) (provider.HomeRow, bool) {
	if m.rt == nil {
		return provider.HomeRow{}, false
	}
	row, ok := m.rt.home.actions[id]
	return row, ok
}

func (m *Model) openHomeRow(row provider.HomeRow) tea.Cmd {
	m.leaveOpeningList()
	if row.Artists != nil {
		cmd := m.openNavBrowserAt(row.Artists, provider.BrowseArtistAlbums)
		m.navBrowser.fromProvList = true
		return cmd
	}
	if row.Media != nil && !row.Media.IsPodcastShow() {
		return m.playTrackImmediate(*row.Media)
	}
	m.closeSearchOverlay()
	m.searchOverlay = searchOverlayState{
		visible: true, fromHome: true, prov: m.provider,
		screen: searchOverlayResults, request: row.Name,
	}
	if row.Media != nil {
		m.searchOverlay.results = []playlist.Track{*row.Media}
		return m.browseShow()
	}
	m.searchOverlay.loading = true
	ctx := m.newSearchOverlayRequestContext(time.Minute)
	gen, name := nextRequest(&m.requests.searchOverlay), m.provider.Name()
	return func() tea.Msg {
		tracks, err := row.Tracks(ctx)
		return searchOverlayResultsMsg{tracks: tracks, err: err, providerName: name, query: row.Name, gen: gen}
	}
}
