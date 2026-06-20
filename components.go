package main

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
)

type appKeyMap struct {
	Quit           key.Binding
	Refresh        key.Binding
	NextTab        key.Binding
	PreviousTab    key.Binding
	Filter         key.Binding
	Sort           key.Binding
	ToggleHelp     key.Binding
	Up             key.Binding
	Down           key.Binding
	PageUp         key.Binding
	PageDown       key.Binding
	Home           key.Binding
	End            key.Binding
	Select         key.Binding
	ClearSelection key.Binding
	DeleteSelected key.Binding
	DeleteArchived key.Binding
	DeleteOld      key.Binding
	DeleteLarge    key.Binding
	AgeUp          key.Binding
	AgeDown        key.Binding
	SizeUp         key.Binding
	SizeDown       key.Binding
	DirectVacuum   key.Binding
	RAMDiskVacuum  key.Binding
	Confirm        key.Binding
	Cancel         key.Binding
}

type appHelp struct {
	short []key.Binding
	full  [][]key.Binding
}

func (h appHelp) ShortHelp() []key.Binding {
	return h.short
}

func (h appHelp) FullHelp() [][]key.Binding {
	return h.full
}

var keys = appKeyMap{
	Quit: key.NewBinding(
		key.WithKeys("q", "ctrl+c"),
		key.WithHelp("q", "quit"),
	),
	Refresh: key.NewBinding(
		key.WithKeys("r"),
		key.WithHelp("r", "refresh"),
	),
	NextTab: key.NewBinding(
		key.WithKeys("tab", "right", "l"),
		key.WithHelp("tab/l", "next tab"),
	),
	PreviousTab: key.NewBinding(
		key.WithKeys("shift+tab", "left", "h"),
		key.WithHelp("shift+tab/h", "prev tab"),
	),
	Filter: key.NewBinding(
		key.WithKeys("f"),
		key.WithHelp("f", "filter"),
	),
	Sort: key.NewBinding(
		key.WithKeys("s"),
		key.WithHelp("s", "sort"),
	),
	ToggleHelp: key.NewBinding(
		key.WithKeys("?"),
		key.WithHelp("?", "more"),
	),
	Up: key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "up"),
	),
	Down: key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "down"),
	),
	PageUp: key.NewBinding(
		key.WithKeys("pgup"),
		key.WithHelp("pgup", "page up"),
	),
	PageDown: key.NewBinding(
		key.WithKeys("pgdown"),
		key.WithHelp("pgdn", "page down"),
	),
	Home: key.NewBinding(
		key.WithKeys("home"),
		key.WithHelp("home", "top"),
	),
	End: key.NewBinding(
		key.WithKeys("end"),
		key.WithHelp("end", "bottom"),
	),
	Select: key.NewBinding(
		key.WithKeys(" "),
		key.WithHelp("space", "select"),
	),
	ClearSelection: key.NewBinding(
		key.WithKeys("c"),
		key.WithHelp("c", "clear"),
	),
	DeleteSelected: key.NewBinding(
		key.WithKeys("x"),
		key.WithHelp("x", "delete selected"),
	),
	DeleteArchived: key.NewBinding(
		key.WithKeys("a"),
		key.WithHelp("a", "archived"),
	),
	DeleteOld: key.NewBinding(
		key.WithKeys("o"),
		key.WithHelp("o", "old"),
	),
	DeleteLarge: key.NewBinding(
		key.WithKeys("b"),
		key.WithHelp("b", "large"),
	),
	AgeUp: key.NewBinding(
		key.WithKeys("+", "="),
		key.WithHelp("+", "older threshold"),
	),
	AgeDown: key.NewBinding(
		key.WithKeys("-", "_"),
		key.WithHelp("-", "younger threshold"),
	),
	SizeUp: key.NewBinding(
		key.WithKeys(".", ">"),
		key.WithHelp(".", "larger threshold"),
	),
	SizeDown: key.NewBinding(
		key.WithKeys(",", "<"),
		key.WithHelp(",", "smaller threshold"),
	),
	DirectVacuum: key.NewBinding(
		key.WithKeys("v"),
		key.WithHelp("v", "direct vacuum"),
	),
	RAMDiskVacuum: key.NewBinding(
		key.WithKeys("m"),
		key.WithHelp("m", "RAM disk"),
	),
	Confirm: key.NewBinding(
		key.WithKeys("y"),
		key.WithHelp("y", "confirm"),
	),
	Cancel: key.NewBinding(
		key.WithKeys("n", "esc"),
		key.WithHelp("n/esc", "cancel"),
	),
}

func newSpinner() spinner.Model {
	return spinner.New(
		spinner.WithSpinner(spinner.MiniDot),
		spinner.WithStyle(accentStyle),
	)
}

func newHelp() help.Model {
	h := help.New()
	h.Styles = help.DefaultDarkStyles()
	h.ShortSeparator = mutedStyle.Render(" • ")
	h.Styles.ShortKey = accentStyle.Bold(true)
	h.Styles.ShortDesc = mutedStyle
	h.Styles.FullKey = accentStyle.Bold(true)
	h.Styles.FullDesc = mutedStyle
	return h
}

func newViewport(width, height int) viewport.Model {
	v := viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
	v.KeyMap = viewportKeyMap()
	v.SoftWrap = true
	return v
}

func viewportKeyMap() viewport.KeyMap {
	return viewport.KeyMap{
		PageDown: key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("pgdn", "page down")),
		PageUp:   key.NewBinding(key.WithKeys("pgup"), key.WithHelp("pgup", "page up")),
		Down:     keys.Down,
		Up:       keys.Up,
		Left:     key.NewBinding(key.WithDisabled()),
		Right:    key.NewBinding(key.WithDisabled()),
	}
}

func newTable(columns []table.Column) table.Model {
	return table.New(
		table.WithColumns(columns),
		table.WithRows(nil),
		table.WithFocused(true),
		table.WithKeyMap(tableKeyMap()),
		table.WithStyles(tableStyles()),
	)
}

func tableKeyMap() table.KeyMap {
	return table.KeyMap{
		LineUp:       keys.Up,
		LineDown:     keys.Down,
		PageUp:       keys.PageUp,
		PageDown:     keys.PageDown,
		HalfPageUp:   key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("ctrl+u", "½ page up")),
		HalfPageDown: key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d", "½ page down")),
		GotoTop:      keys.Home,
		GotoBottom:   keys.End,
	}
}

func tableStyles() table.Styles {
	styles := table.DefaultStyles()
	styles.Header = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("236")).Padding(0, 1)
	styles.Cell = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Padding(0, 1)
	styles.Selected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	return styles
}

func sessionTableColumns(width int) []table.Column {
	titleWidth := maxInt(22, minInt(42, width-68))
	projectWidth := maxInt(14, minInt(24, width-titleWidth-62))
	return []table.Column{
		{Title: "Title", Width: titleWidth},
		{Title: "Project", Width: projectWidth},
		{Title: "Msgs", Width: 7},
		{Title: "Cost", Width: 10},
		{Title: "Tokens", Width: 9},
		{Title: "Storage", Width: 10},
		{Title: "Created", Width: 10},
	}
}

func cleanupTableColumns(width int) []table.Column {
	titleWidth := maxInt(20, minInt(40, width-75))
	projectWidth := maxInt(12, minInt(22, width-titleWidth-69))
	return []table.Column{
		{Title: "Sel", Width: 3},
		{Title: "Title", Width: titleWidth},
		{Title: "Project", Width: projectWidth},
		{Title: "Storage", Width: 10},
		{Title: "Parts", Width: 7},
		{Title: "Cost", Width: 10},
		{Title: "Age", Width: 6},
		{Title: "Created", Width: 10},
	}
}

func (m model) currentHelp() appHelp {
	helpToggle := keys.ToggleHelp
	if m.help.ShowAll {
		helpToggle.SetHelp("?", "less")
	}

	if m.confirm != nil {
		return appHelp{
			short: []key.Binding{keys.Confirm, keys.Cancel, keys.Quit},
			full:  [][]key.Binding{{keys.Confirm, keys.Cancel, keys.Quit}},
		}
	}

	short := []key.Binding{keys.NextTab, keys.Filter, keys.Refresh, helpToggle, keys.Quit}
	full := [][]key.Binding{
		{keys.NextTab, keys.PreviousTab, keys.Filter, keys.Refresh, helpToggle, keys.Quit},
	}

	switch m.tab {
	case tabSessions:
		short = append([]key.Binding{keys.Sort, keys.Up, keys.Down}, short...)
		full = append(full, []key.Binding{keys.Sort, keys.Up, keys.Down, keys.PageUp, keys.PageDown, keys.Home, keys.End})
	case tabCleanup:
		short = append([]key.Binding{keys.Select, keys.DeleteSelected, keys.Sort}, short...)
		full = append(full,
			[]key.Binding{keys.Sort, keys.Up, keys.Down, keys.PageUp, keys.PageDown, keys.Home, keys.End},
			[]key.Binding{keys.Select, keys.ClearSelection, keys.DeleteSelected, keys.DeleteArchived, keys.DeleteOld, keys.DeleteLarge},
			[]key.Binding{keys.AgeUp, keys.AgeDown, keys.SizeUp, keys.SizeDown},
		)
	case tabVacuum:
		short = append([]key.Binding{keys.DirectVacuum, keys.RAMDiskVacuum}, short...)
		full = append(full, []key.Binding{keys.DirectVacuum, keys.RAMDiskVacuum})
	default:
		short = append([]key.Binding{keys.Up, keys.Down, keys.PageUp, keys.PageDown}, short...)
		full = append(full, []key.Binding{keys.Up, keys.Down, keys.PageUp, keys.PageDown})
	}

	return appHelp{short: short, full: full}
}
