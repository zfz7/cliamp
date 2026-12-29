package model

import (
	"strings"

	"github.com/bjarneo/cliamp/provider"
)

const (
	providerColumnMin = 38
	providerColumnGap = "   "
)

// renderProviderColumns returns nil to keep the ordinary list when the pane
// cannot fit two useful columns. Only the model copy uses a narrower row width.
func (m Model) renderProviderColumns(sl provider.SectionedList, budget int) []string {
	width := m.layout.panelWidth
	count := min(3, (width+len(providerColumnGap))/(providerColumnMin+len(providerColumnGap)))
	if count < 2 || budget < 2 || (sl == nil && !m.provPane.listHasSections()) {
		return nil
	}

	// Keep each run together, including untitled entries and repeated headings.
	// The original list indices still drive selection and all provider actions.
	type section struct {
		title      string
		start, end int
	}
	var sections []section
	lists := m.provPane.lists
	titleAt := func(i int) string {
		if sl != nil {
			return m.providerSectionTitle(sl.IDPrefix(lists[i].ID))
		}
		return lists[i].Section
	}
	for start := 0; start < len(lists); {
		title := titleAt(start)
		end := start + 1
		for end < len(lists) && titleAt(end) == title {
			end++
		}
		sections = append(sections, section{title, start, end})
		start = end
	}
	used := min(count, len(sections))
	if used < 2 {
		return nil
	}

	// Fill down before moving right so Down follows the original list order.
	// Give any extra sections to the leftmost columns.
	last, _ := m.homeAction(lists[len(lists)-1].ID)
	var columns [3][]section
	cursorRow, height := 0, 0
	for j := range used {
		remaining := used - j
		n := (len(sections) + remaining - 1) / remaining
		// Keep the episode preview with its shows when both fit in the last column.
		if remaining == 2 && len(sections) >= 3 && last.Media != nil && !last.Media.IsPodcastShow() {
			n = len(sections) / 2
		}
		columns[j], sections = sections[:n], sections[n:]
		h := 0
		for _, group := range columns[j] {
			if group.title != "" {
				h++
			}
			if group.start <= m.provPane.cursor && m.provPane.cursor < group.end {
				cursorRow = h + m.provPane.cursor - group.start
			}
			h += group.end - group.start
		}
		height = max(height, h)
	}

	// Share one viewport across the columns and format only visible items.
	top := max(0, cursorRow-budget+1)
	rows := min(budget, height-top)
	content := width - (used-1)*len(providerColumnGap)
	lines := make([]string, rows)
	for j, col := range columns[:used] {
		w := content / used
		if j < content%used {
			w++
		}
		m.layout.panelWidth = w
		block := make([]string, rows)
		y := -top
		for _, group := range col {
			if y >= rows {
				break
			}
			if group.title != "" {
				if y >= 0 && y+1 < rows {
					block[y] = dimStyle.Render(labeledSeparator("  ", group.title, w))
				}
				y++
			}
			next := y + group.end - group.start
			for row := max(0, y); row < min(rows, next); row++ {
				i := group.start + row - y
				block[row] = m.providerRow(lists[i], i == m.provPane.cursor)
			}
			y = next
		}
		for i, line := range columnLines(strings.Join(block, "\n"), w, rows) {
			if j > 0 {
				lines[i] += providerColumnGap
			}
			lines[i] += line
		}
	}
	return lines
}
