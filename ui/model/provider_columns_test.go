package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bjarneo/cliamp/playlist"
)

func TestProviderColumnBreakpoints(t *testing.T) {
	m := Model{provider: commandsTestProvider{name: "Plain"}, focus: focusProvider, providerColumns: true, plVisible: 10}
	m.provPane.setLists([]playlist.PlaylistInfo{
		{ID: "1", Name: "First", Section: "Alpha"},
		{ID: "2", Name: "Second", Section: "Beta"},
		{ID: "3", Name: "Third", Section: "Gamma"},
		{ID: "4", Name: "Fourth", Section: "Delta"},
	})
	m.provPane.cursor = 3
	for _, tc := range []struct{ width, columns int }{
		{78, 1}, {79, 2}, {119, 2}, {120, 3}, {150, 3}, {40, 1}, {120, 3},
	} {
		m.layout.panelWidth = tc.width
		body := stripAnsi(m.renderProviderList())
		lines := strings.Split(body, "\n")
		if len(lines) != 10 || strings.Count(lines[0], "  ── ") != tc.columns {
			t.Fatalf("width %d: want %d headings across and 10 rows:\n%s", tc.width, tc.columns, body)
		}
		for _, item := range m.provPane.lists {
			if strings.Count(body, item.Name) != 1 {
				t.Fatalf("width %d: missing or repeated %q:\n%s", tc.width, item.Name, body)
			}
		}
		want := map[int][]string{
			1: {"Alpha", "Beta", "Gamma", "Delta"},
			2: {"Alpha Gamma", "Beta Delta"},
			3: {"Alpha Gamma Delta", "Beta"},
		}
		for row, headings := range want[tc.columns] {
			got := strings.Fields(strings.ReplaceAll(lines[row*2], "─", " "))
			if strings.Join(got, " ") != headings {
				t.Fatalf("width %d: expected headings %q on row %d:\n%s", tc.width, headings, row*2, body)
			}
		}
		if !strings.Contains(body, cursorMarker+" Fourth") {
			t.Fatalf("width %d: missing cursor:\n%s", tc.width, body)
		}
	}
}

func TestProviderColumnsLongSection(t *testing.T) {
	m := Model{provider: commandsTestProvider{name: "Plain"}, focus: focusProvider, providerColumns: true, plVisible: 4}
	lists := []playlist.PlaylistInfo{{Name: "Music", Section: "Library"}}
	for i := range 200 {
		lists = append(lists, playlist.PlaylistInfo{Name: fmt.Sprintf("Item%03d %s", i, strings.Repeat("音楽", 30)), Section: "Playlists"})
	}
	lists = append(lists, playlist.PlaylistInfo{Name: "Album", Section: "Albums"})
	m.provPane.setLists(lists)
	for _, width := range []int{79, 120} {
		m.layout.panelWidth = width
		for _, item := range lists {
			body := stripAnsi(m.renderProviderList())
			if !strings.Contains(body, cursorMarker+" "+strings.Fields(item.Name)[0]) {
				t.Fatalf("width %d cursor %d missing:\n%s", width, m.provPane.cursor, body)
			}
			for _, line := range strings.Split(body, "\n") {
				if before, _, selected := strings.Cut(line, cursorMarker); selected && width == 79 {
					// Library and the entire long playlist section fill the left column.
					inRightColumn := before != ""
					if inRightColumn != (item.Section == "Albums") {
						t.Fatalf("wrong column for %q:\n%s", item.Section, body)
					}
				}
				if singleLineWidth(line) > width {
					t.Fatalf("line exceeds %d cells: %q", width, line)
				}
			}
			m.providerMoveDown()
		}
	}
}

func TestProviderColumnFallback(t *testing.T) {
	for _, tc := range []string{"plain", "single section", "picker", "filter", "one row"} {
		t.Run(tc, func(t *testing.T) {
			m := Model{provider: commandsTestProvider{name: "Plain"}, focus: focusProvider, plVisible: 6}
			m.layout.panelWidth = 150
			items := []playlist.PlaylistInfo{{Name: "First", Section: "One"}, {Name: "Second", Section: "Two"}}
			switch tc {
			case "plain":
				items[0].Section, items[1].Section = "", ""
			case "single section":
				items[1].Section = "One"
			case "picker":
				m.provPane.picking = true
			case "filter":
				m.provSearch.active = true
			case "one row":
				m.plVisible = 1
			}
			m.provPane.setLists(items)
			want := m.renderProviderList()
			m.providerColumns = true
			if got := m.renderProviderList(); got != want {
				t.Fatalf("expected original list %q, got %q", want, got)
			}
		})
	}
}

func TestProviderColumnsResize(t *testing.T) {
	m := newLayoutTestModel(150, 36)
	m.provider = commandsTestProvider{name: "Plain"}
	m.focus = focusProvider
	m.providerColumns = true
	m.provPane.setLists([]playlist.PlaylistInfo{
		{ID: "a", Name: "Music", Section: "Library"},
		{ID: "b", Name: "Wedding", Section: "Playlists"},
		{ID: "c", Name: "Jazz", Section: "Followed"},
		{ID: "d", Name: "Goddess", Section: "Albums"},
	})
	m.provPane.cursor = 3
	for _, size := range [][2]int{{150, 36}, {100, 30}, {65, 25}, {40, 10}, {36, 20}, {150, 36}} {
		m.width, m.height = size[0], size[1]
		m.recomputeLayout()
		m.clampActiveScrollState()
		out := m.View().Content
		assertViewFits(t, out, m.width, m.height)
		want := cursorMarker + " Goddess"
		if m.width < 40 {
			want = "Terminal too small"
		}
		if !strings.Contains(stripAnsi(out), want) {
			t.Fatalf("%dx%d missing %q:\n%s", m.width, m.height, want, stripAnsi(out))
		}
	}
}

// Different provider prefixes can share a visible heading.
type columnCatalog struct{ sectionedCatalogTestProvider }

func (columnCatalog) SectionTitle(prefix string) string {
	switch prefix {
	case "a", "b":
		return "Places"
	case "s":
		return "Stations"
	}
	return ""
}

func TestProviderColumnsOptIn(t *testing.T) {
	for _, enabled := range []string{"", "1"} {
		t.Setenv("CLIAMP_PROVIDER_COLUMNS", enabled)
		m := New(&playbackFakeEngine{}, playlist.New(), nil, "", nil, nil, nil, nil, nil, nil)
		m.provider = columnCatalog{sectionedCatalogTestProvider{&catalogTestProvider{}}}
		m.focus = focusProvider
		m.width, m.height = 150, 36
		m.recomputeLayout()
		m.provPane.setLists([]playlist.PlaylistInfo{
			{ID: "a:1", Name: "First"},
			{ID: "b:1", Name: "Second"},
			{ID: "s:1", Name: "Third"},
			{ID: "x:1", Name: "Untitled"},
			{ID: "a:2", Name: "Fourth"},
		})
		body := stripAnsi(m.renderProviderList())
		top, _, _ := strings.Cut(body, "\n")
		if strings.Contains(top, "Untitled") != (enabled == "1") || strings.Count(body, "Places") != 2 || !strings.Contains(body, "Untitled") {
			t.Fatalf("CLIAMP_PROVIDER_COLUMNS=%q:\n%s", enabled, body)
		}
	}
}
