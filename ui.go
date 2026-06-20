package main

import (
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	tabOverview = iota
	tabSessions
	tabCost
	tabTokens
	tabModels
	tabStorage
	tabTools
	tabCleanup
	tabVacuum
)

var tabs = []string{"Overview", "Sessions", "Cost", "Tokens", "Models", "Storage", "Tools", "Cleanup", "Vacuum"}

var filters = []struct {
	label string
	days  int
}{
	{label: "all", days: 0},
	{label: "7d", days: 7},
	{label: "30d", days: 30},
	{label: "90d", days: 90},
	{label: "365d", days: 365},
}

var sessionSortLabels = []string{"cost", "storage", "messages", "recent"}
var cleanupSortLabels = []string{"storage", "age", "cost", "parts"}

var (
	titleStyle        = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86"))
	mutedStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	activeStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62")).Padding(0, 1)
	inactiveStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 1)
	warnStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	errorStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	successStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	accentStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("86"))
	sectionTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("236")).Padding(0, 1)
	cardFrameStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("62")).Padding(0, 1)
	cardLabelStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	cardValueStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230"))
	cardDetailStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	sparkStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("86"))
)

type model struct {
	dbPath string
	data   Dataset

	ready   bool
	loading bool
	busy    bool
	err     error

	width  int
	height int
	tab    int

	altScreen bool

	filterIndex int

	sessionSort   int
	cleanupSort   int
	ageThreshold  int
	sizeThreshold float64
	selected      map[string]bool

	confirm *pendingAction
	status  string

	help            help.Model
	spinner         spinner.Model
	body            viewport.Model
	sessionsTable   table.Model
	cleanupTable    table.Model
	activityStarted time.Time
}

type pendingAction struct {
	kind   string
	title  string
	detail string
	ids    []string
	sizeMB float64
}

type dataLoadedMsg struct {
	data Dataset
	err  error
}

type actionDoneMsg struct {
	summary string
	err     error
	reload  bool
}

type filteredData struct {
	sessions []Session
	messages []Message
	steps    []StepFinish
	tools    []ToolUsage
}

type sessionRollup struct {
	session      Session
	messages     int64
	cost         float64
	tokens       float64
	storageBytes int64
	partCount    int64
}

type metricCard struct {
	Label  string
	Value  string
	Detail string
	Color  color.Color
}

func newModel(dbPath string) model {
	m := model{
		dbPath:          dbPath,
		loading:         true,
		altScreen:       true,
		width:           100,
		height:          30,
		ageThreshold:    90,
		sizeThreshold:   100,
		selected:        make(map[string]bool),
		status:          "Loading OpenCode data...",
		help:            newHelp(),
		spinner:         newSpinner(),
		body:            newViewport(100, 20),
		sessionsTable:   newTable(sessionTableColumns(100)),
		cleanupTable:    newTable(cleanupTableColumns(100)),
		activityStarted: time.Now(),
	}
	m.resizeComponents()
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(loadDatasetCmd(m.dbPath), m.spinner.Tick)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeComponents()
		return m, nil
	case dataLoadedMsg:
		m.loading = false
		m.activityStarted = time.Time{}
		if msg.err != nil {
			m.err = msg.err
			m.ready = false
			m.status = "Load failed. Press r to retry."
			return m, nil
		}

		m.err = nil
		m.ready = true
		m.data = msg.data
		m.status = fmt.Sprintf("Loaded %s: %s sessions, %s messages, %s step finishes.", formatDateTime(msg.data.LoadedAt), formatInt(int64(len(msg.data.Sessions))), formatInt(int64(len(msg.data.Messages))), formatInt(int64(len(msg.data.Steps))))
		m.pruneSelection()
		m.refreshTables()
		m.refreshBodyViewport()
		return m, nil
	case actionDoneMsg:
		m.busy = false
		m.activityStarted = time.Time{}
		m.confirm = nil
		if msg.err != nil {
			m.status = "Error: " + msg.err.Error()
			return m, nil
		}
		m.status = msg.summary
		if msg.reload {
			m.loading = true
			m.activityStarted = time.Now()
			return m, tea.Batch(loadDatasetCmd(m.dbPath), m.spinner.Tick)
		}
		return m, nil
	case spinner.TickMsg:
		if m.loading || m.busy {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m model) View() tea.View {
	view := tea.NewView(m.viewString())
	view.AltScreen = m.altScreen
	return view
}

func (m model) viewString() string {
	if m.loading && !m.ready {
		lines := []string{
			accentStyle.Render("◆ ") + titleStyle.Render("OpenCode Manager"),
			"",
			fmt.Sprintf("%s %s", accentStyle.Render(m.activityIndicator()), cardValueStyle.Render(m.status)),
			m.loadingRail(),
			mutedStyle.Render("DB: " + m.dbPath),
			mutedStyle.Render("Elapsed: " + m.activityElapsed()),
			mutedStyle.Render("Large OpenCode databases can take a moment."),
		}
		return strings.Join(lines, "\n") + "\n"
	}

	if m.err != nil && !m.ready {
		return titleStyle.Render("OpenCode Manager") + "\n\n" + errorStyle.Render(m.err.Error()) + "\n\nPress r to retry or q to quit.\n"
	}

	var parts []string
	parts = append(parts, m.header())
	parts = append(parts, m.viewBody())

	if m.confirm != nil {
		parts = append(parts, warnStyle.Render(m.confirm.title)+"\n"+m.confirm.detail+"\nType y to confirm, n or esc to cancel.")
	}

	parts = append(parts, m.footer())
	return strings.Join(parts, "\n\n")
}

func (m model) currentBody() string {
	switch m.tab {
	case tabOverview:
		return m.viewOverview()
	case tabSessions:
		return m.viewSessions()
	case tabCost:
		return m.viewCost()
	case tabTokens:
		return m.viewTokens()
	case tabModels:
		return m.viewModels()
	case tabStorage:
		return m.viewStorage()
	case tabTools:
		return m.viewTools()
	case tabCleanup:
		return m.viewCleanup()
	case tabVacuum:
		return m.viewVacuum()
	default:
		return ""
	}
}

func (m model) viewBody() string {
	body := m.body
	body.SetWidth(m.width)
	body.SetHeight(m.bodyHeight())
	body.SetContent(m.currentBody())
	return body.View()
}

func loadDatasetCmd(dbPath string) tea.Cmd {
	return func() tea.Msg {
		data, err := LoadDataset(dbPath)
		return dataLoadedMsg{data: data, err: err}
	}
}

func deleteSessionsCmd(dbPath string, ids []string, sizeMB float64) tea.Cmd {
	return func() tea.Msg {
		result, err := DeleteSessions(dbPath, ids)
		if err != nil {
			return actionDoneMsg{err: err}
		}
		return actionDoneMsg{
			summary: fmt.Sprintf("Deleted %s sessions (about %s). Run vacuum to reclaim disk space.", formatInt(result.Deleted), formatBytesSI(int64(sizeMB*1_000_000))),
			reload:  true,
		}
	}
}

func vacuumCmd(dbPath, method string) tea.Cmd {
	return func() tea.Msg {
		var result VacuumResult
		var err error
		if method == "ramdisk" {
			result, err = RamdiskVacuum(dbPath)
		} else {
			result, err = DirectVacuum(dbPath)
		}
		if err != nil {
			return actionDoneMsg{err: err}
		}
		return actionDoneMsg{
			summary: fmt.Sprintf("Vacuum complete (%s): %s -> %s, freed %s.", result.Method, formatBytesSI(result.OldSizeBytes), formatBytesSI(result.NewSizeBytes), formatBytesSI(result.FreedBytes)),
			reload:  true,
		}
	}
}

func (m model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.confirm != nil {
		return m.handleConfirmKey(msg)
	}

	switch {
	case key.Matches(msg, keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, keys.ToggleHelp):
		m.help.ShowAll = !m.help.ShowAll
		return m, nil
	case key.Matches(msg, keys.Refresh):
		m.loading = true
		m.status = "Refreshing data..."
		m.activityStarted = time.Now()
		return m, tea.Batch(loadDatasetCmd(m.dbPath), m.spinner.Tick)
	case key.Matches(msg, keys.NextTab):
		m.tab = (m.tab + 1) % len(tabs)
		m.resetNavigation()
		return m, nil
	case key.Matches(msg, keys.PreviousTab):
		m.tab = (m.tab - 1 + len(tabs)) % len(tabs)
		m.resetNavigation()
		return m, nil
	case key.Matches(msg, keys.Filter):
		m.filterIndex = (m.filterIndex + 1) % len(filters)
		m.resetNavigation()
		m.refreshTables()
		m.refreshBodyViewport()
		m.status = "Filter: " + m.filterLabel()
		return m, nil
	case key.Matches(msg, keys.Sort):
		if m.tab == tabCleanup {
			m.cleanupSort = (m.cleanupSort + 1) % len(cleanupSortLabels)
			m.cleanupTable.SetCursor(0)
			m.refreshCleanupTable()
			m.status = "Cleanup sort: " + cleanupSortLabels[m.cleanupSort]
		} else if m.tab == tabSessions {
			m.sessionSort = (m.sessionSort + 1) % len(sessionSortLabels)
			m.sessionsTable.SetCursor(0)
			m.refreshSessionTable()
			m.status = "Session sort: " + sessionSortLabels[m.sessionSort]
		}
		return m, nil
	}

	if m.tab == tabCleanup {
		if updated, cmd, handled := m.handleCleanupKey(msg); handled {
			return updated, cmd
		}
		var cmd tea.Cmd
		m.cleanupTable, cmd = m.cleanupTable.Update(msg)
		return m, cmd
	}

	if m.tab == tabSessions {
		var cmd tea.Cmd
		m.sessionsTable, cmd = m.sessionsTable.Update(msg)
		return m, cmd
	}

	if m.tab == tabVacuum {
		if updated, cmd, handled := m.handleVacuumKey(msg); handled {
			return updated, cmd
		}
	}

	m.refreshBodyViewport()
	var cmd tea.Cmd
	m.body, cmd = m.body.Update(msg)
	return m, cmd
}

func (m model) handleConfirmKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keys.Cancel):
		m.confirm = nil
		m.status = "Cancelled."
		return m, nil
	case key.Matches(msg, keys.Confirm):
		action := m.confirm
		m.confirm = nil
		m.busy = true
		m.activityStarted = time.Now()
		m.status = "Running " + action.kind + "..."
		var cmd tea.Cmd
		switch action.kind {
		case "delete":
			cmd = deleteSessionsCmd(m.dbPath, action.ids, action.sizeMB)
		case "vacuum-direct":
			cmd = vacuumCmd(m.dbPath, "direct")
		case "vacuum-ramdisk":
			cmd = vacuumCmd(m.dbPath, "ramdisk")
		}
		if cmd != nil {
			return m, tea.Batch(cmd, m.spinner.Tick)
		}
	}

	return m, nil
}

func (m model) handleCleanupKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	switch {
	case key.Matches(msg, keys.Select):
		rows := m.cleanupRows()
		cursor := m.cleanupTable.Cursor()
		if cursor >= 0 && cursor < len(rows) {
			id := rows[cursor].session.ID
			if m.selected[id] {
				delete(m.selected, id)
			} else {
				m.selected[id] = true
			}
			m.refreshCleanupTable()
		}
		return m, nil, true
	case key.Matches(msg, keys.ClearSelection):
		m.selected = make(map[string]bool)
		m.refreshCleanupTable()
		m.status = "Selection cleared."
		return m, nil, true
	case key.Matches(msg, keys.DeleteArchived):
		m.confirmDelete("archived sessions", m.archivedCandidates())
		return m, nil, true
	case key.Matches(msg, keys.DeleteOld):
		m.confirmDelete(fmt.Sprintf("sessions older than %d days", m.ageThreshold), m.oldCandidates())
		return m, nil, true
	case key.Matches(msg, keys.DeleteLarge):
		m.confirmDelete(fmt.Sprintf("sessions larger than %.0f MB", m.sizeThreshold), m.largeCandidates())
		return m, nil, true
	case key.Matches(msg, keys.DeleteSelected):
		m.confirmDelete("selected sessions", m.selectedCandidates())
		return m, nil, true
	case key.Matches(msg, keys.AgeUp):
		m.ageThreshold += 7
		m.status = fmt.Sprintf("Age threshold: %d days", m.ageThreshold)
		return m, nil, true
	case key.Matches(msg, keys.AgeDown):
		if m.ageThreshold > 7 {
			m.ageThreshold -= 7
		}
		m.status = fmt.Sprintf("Age threshold: %d days", m.ageThreshold)
		return m, nil, true
	case key.Matches(msg, keys.SizeUp):
		m.sizeThreshold += 25
		m.status = fmt.Sprintf("Size threshold: %.0f MB", m.sizeThreshold)
		return m, nil, true
	case key.Matches(msg, keys.SizeDown):
		if m.sizeThreshold > 25 {
			m.sizeThreshold -= 25
		}
		m.status = fmt.Sprintf("Size threshold: %.0f MB", m.sizeThreshold)
		return m, nil, true
	}

	return m, nil, false
}

func (m model) handleVacuumKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	switch {
	case key.Matches(msg, keys.DirectVacuum):
		m.confirm = &pendingAction{
			kind:   "vacuum-direct",
			title:  "Confirm direct vacuum",
			detail: fmt.Sprintf("This writes a compacted database next to the original, swaps it in, and removes the backup. Estimated live data: %s. Free disk: %s.", formatBytesSI(m.data.Vacuum.LiveBytes), formatBytesSI(m.data.Vacuum.FreeDiskBytes)),
		}
		return m, nil, true
	case key.Matches(msg, keys.RAMDiskVacuum):
		m.confirm = &pendingAction{
			kind:   "vacuum-ramdisk",
			title:  "Confirm RAM disk vacuum",
			detail: fmt.Sprintf("This creates a temporary macOS RAM disk, vacuums into memory, then swaps the compacted DB into place. Estimated live data: %s.", formatBytesSI(m.data.Vacuum.LiveBytes)),
		}
		return m, nil, true
	}

	return m, nil, false
}

func (m *model) confirmDelete(label string, candidates []sessionRollup) {
	if len(candidates) == 0 {
		m.status = "No " + label + " to delete."
		return
	}

	ids := make([]string, 0, len(candidates))
	var bytes int64
	for _, candidate := range candidates {
		ids = append(ids, candidate.session.ID)
		bytes += candidate.storageBytes
	}

	m.confirm = &pendingAction{
		kind:   "delete",
		title:  "Confirm delete " + label,
		detail: fmt.Sprintf("This will permanently delete %s sessions and cascade to their messages and parts. Approximate part data: %s.", formatInt(int64(len(ids))), formatBytesSI(bytes)),
		ids:    ids,
		sizeMB: float64(bytes) / 1_000_000,
	}
}

func (m model) header() string {
	var tabViews []string
	for index, tab := range tabs {
		if index == m.tab {
			tabViews = append(tabViews, activeStyle.Render(tab))
		} else {
			tabViews = append(tabViews, inactiveStyle.Render(tab))
		}
	}

	lines := []string{
		accentStyle.Render("◆ ") + titleStyle.Render("OpenCode Manager") + mutedStyle.Render("  Bubble Tea TUI"),
		fmt.Sprintf("DB: %s | size: %s | filter: %s", m.dbPath, formatBytesSI(m.data.DBSizeBytes), m.filterLabel()),
		strings.Join(tabViews, " "),
	}
	status := m.status
	if m.loading || m.busy {
		status = fmt.Sprintf("%s %s (%s)", m.activityIndicator(), m.status, m.activityElapsed())
	}
	if m.busy || m.loading {
		lines = append(lines, warnStyle.Render(status))
	} else if strings.HasPrefix(m.status, "Error:") {
		lines = append(lines, errorStyle.Render(status))
	} else {
		lines = append(lines, mutedStyle.Render(status))
	}

	return strings.Join(lines, "\n")
}

func (m model) activityIndicator() string {
	return m.spinner.View()
}

func (m model) activityElapsed() string {
	if m.activityStarted.IsZero() {
		return "0s"
	}
	return time.Since(m.activityStarted).Round(time.Second).String()
}

func (m model) footer() string {
	helpView := m.help
	helpView.SetWidth(m.width)
	return helpView.View(m.currentHelp())
}

func renderMetricCards(cards []metricCard, width int) string {
	if len(cards) == 0 {
		return ""
	}

	cardWidth := 22
	if width >= 120 {
		cardWidth = 26
	} else if width < 80 {
		cardWidth = 20
	}
	perRow := maxInt(1, minInt(4, width/(cardWidth+2)))
	if perRow > len(cards) {
		perRow = len(cards)
	}

	rows := make([]string, 0, (len(cards)+perRow-1)/perRow)
	for start := 0; start < len(cards); start += perRow {
		end := minInt(start+perRow, len(cards))
		row := make([]string, 0, end-start)
		for _, card := range cards[start:end] {
			style := cardFrameStyle.Width(cardWidth)
			if card.Color != nil {
				style = style.BorderForeground(card.Color)
			}
			body := strings.Join([]string{
				cardLabelStyle.Render(strings.ToUpper(card.Label)),
				cardValueStyle.Render(truncate(card.Value, cardWidth-2)),
				cardDetailStyle.Render(truncate(card.Detail, cardWidth-2)),
			}, "\n")
			row = append(row, style.Render(body))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, row...))
	}

	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func renderSection(title, body string) string {
	if strings.TrimSpace(body) == "" {
		body = mutedStyle.Render("no data")
	}
	return sectionTitleStyle.Render(title) + "\n" + body
}

func renderSparkRow(label string, rows []barRow, width int) string {
	sparkWidth := minInt(42, maxInt(8, width-len([]rune(label))-18))
	suffix := ""
	if len(rows) > 0 {
		suffix = rows[len(rows)-1].Suffix
	}
	return fmt.Sprintf("  %s  %s  %s", padRight(label, 14), sparkStyle.Render(renderSparkline(rows, sparkWidth)), mutedStyle.Render(suffix))
}

func latestSuffix(rows []barRow) string {
	if len(rows) == 0 {
		return "0"
	}
	return rows[len(rows)-1].Suffix
}

func (m model) loadingRail() string {
	phases := []string{"sessions", "messages", "parts", "tools", "vacuum"}
	active := 0
	if !m.activityStarted.IsZero() {
		active = int(time.Since(m.activityStarted)/(240*time.Millisecond)) % len(phases)
	}
	segments := make([]string, 0, len(phases))
	for index, phase := range phases {
		marker := "○"
		style := mutedStyle
		if index == active {
			marker = "●"
			style = accentStyle.Bold(true)
		}
		segments = append(segments, style.Render(marker+" "+phase))
	}
	return strings.Join(segments, mutedStyle.Render(" ─ "))
}

func (m model) viewOverview() string {
	filtered := m.filtered()
	totalCost, totalTokens := totals(filtered.steps)

	storageBytes := int64(0)
	for _, session := range filtered.sessions {
		storageBytes += m.data.Storage[session.ID].DataBytes
	}
	sessionBars := dailySessionBars(filtered.sessions, 14)
	costBars := dailyCostBars(filtered.steps, 14)

	lines := []string{
		renderSection("Overview", renderMetricCards([]metricCard{
			{Label: "sessions", Value: formatInt(int64(len(filtered.sessions))), Detail: "active range", Color: lipgloss.Color("86")},
			{Label: "messages", Value: formatInt(int64(len(filtered.messages))), Detail: "conversation rows", Color: lipgloss.Color("75")},
			{Label: "cost", Value: formatMoney(totalCost), Detail: "step finishes", Color: lipgloss.Color("214")},
			{Label: "tokens", Value: formatTokens(totalTokens), Detail: "total volume", Color: lipgloss.Color("141")},
			{Label: "tool calls", Value: formatInt(int64(len(filtered.tools))), Detail: "tool parts", Color: lipgloss.Color("111")},
			{Label: "part data", Value: formatBytesSI(storageBytes), Detail: "filtered sessions", Color: lipgloss.Color("120")},
			{Label: "reclaimable", Value: formatBytesSI(m.data.Vacuum.DeadBytes), Detail: "freelist pages", Color: lipgloss.Color("203")},
		}, m.width)),
		renderSection("Activity Pulse", strings.Join([]string{
			renderSparkRow("sessions/day", sessionBars, m.width),
			renderSparkRow("cost/day", costBars, m.width),
		}, "\n")),
		renderSection("Sessions By Day", renderBars(sessionBars, m.width)),
		renderSection("Daily Cost", renderBars(costBars, m.width)),
	}

	return strings.Join(lines, "\n\n")
}

func (m model) viewSessions() string {
	filtered := m.filtered()
	rows := m.sessionRows(filtered.sessions, filtered.messages, filtered.steps)

	return strings.Join([]string{
		renderSection("Sessions", fmt.Sprintf("sort: %s  rows: %s", sessionSortLabels[m.sessionSort], formatInt(int64(len(rows))))),
		m.sessionsTable.View(),
	}, "\n\n")
}

func (m model) viewCost() string {
	filtered := m.filtered()
	totalCost, _ := totals(filtered.steps)
	rows := m.sessionRows(filtered.sessions, filtered.messages, filtered.steps)
	sort.Slice(rows, func(i, j int) bool { return rows[i].cost > rows[j].cost })
	avgStepCost := 0.0
	if len(filtered.steps) > 0 {
		avgStepCost = totalCost / float64(len(filtered.steps))
	}

	limit := minInt(15, len(rows))
	barRows := make([]barRow, 0, limit)
	for _, row := range rows[:limit] {
		barRows = append(barRows, barRow{Label: row.session.Title, Value: row.cost, Suffix: formatMoney(row.cost)})
	}
	daily := dailyCostBars(filtered.steps, 20)

	return strings.Join([]string{
		renderSection("Cost Analysis", renderMetricCards([]metricCard{
			{Label: "total", Value: formatMoney(totalCost), Detail: "range spend", Color: lipgloss.Color("214")},
			{Label: "step finishes", Value: formatInt(int64(len(filtered.steps))), Detail: "completed steps", Color: lipgloss.Color("86")},
			{Label: "avg step", Value: formatMoney(avgStepCost), Detail: "cost per step", Color: lipgloss.Color("141")},
			{Label: "sessions", Value: formatInt(int64(len(rows))), Detail: "with rollups", Color: lipgloss.Color("75")},
		}, m.width)),
		renderSection("Cost Trend", renderSparkRow("daily spend", daily, m.width)),
		renderSection("Daily Cost", renderBars(daily, m.width)),
		renderSection("Top Sessions By Cost", renderBars(barRows, m.width)),
	}, "\n\n")
}

func (m model) viewTokens() string {
	filtered := m.filtered()
	var input, output, reasoning, total, cacheRead, cacheWrite float64
	for _, step := range filtered.steps {
		input += step.TokensIn
		output += step.TokensOut
		reasoning += step.TokensReasoning
		total += step.TokensTotal
		cacheRead += step.CacheRead
		cacheWrite += step.CacheWrite
	}

	hitRate := 0.0
	if input+cacheRead > 0 {
		hitRate = cacheRead / (input + cacheRead) * 100
	}

	return strings.Join([]string{
		renderSection("Token Usage", renderMetricCards([]metricCard{
			{Label: "total", Value: formatTokens(total), Detail: "all tokens", Color: lipgloss.Color("141")},
			{Label: "input", Value: formatTokens(input), Detail: "prompt tokens", Color: lipgloss.Color("75")},
			{Label: "output", Value: formatTokens(output), Detail: "completion", Color: lipgloss.Color("86")},
			{Label: "reasoning", Value: formatTokens(reasoning), Detail: "reasoning", Color: lipgloss.Color("214")},
			{Label: "cache read", Value: formatTokens(cacheRead), Detail: "reused input", Color: lipgloss.Color("120")},
			{Label: "cache write", Value: formatTokens(cacheWrite), Detail: "stored input", Color: lipgloss.Color("111")},
		}, m.width)),
		renderSection("Token Mix", strings.Join([]string{
			renderGauge("input", input, total, m.width),
			renderGauge("output", output, total, m.width),
			renderGauge("reasoning", reasoning, total, m.width),
			renderGauge("cache hit", hitRate, 100, m.width),
		}, "\n")),
		renderSection("Daily Token Volume", renderBars(dailyTokenBars(filtered.steps, 20), m.width)),
	}, "\n\n")
}

func (m model) viewModels() string {
	filtered := m.filtered()
	providers := make(map[string]int)
	models := make(map[string]int)
	agents := make(map[string]int)
	for _, message := range filtered.messages {
		if message.Model == "" {
			continue
		}
		providers[message.Provider]++
		models[message.Model]++
		agents[message.Agent]++
	}

	return strings.Join([]string{
		renderSection("Models And Providers", renderMetricCards([]metricCard{
			{Label: "providers", Value: formatInt(int64(len(providers))), Detail: "active sources", Color: lipgloss.Color("86")},
			{Label: "models", Value: formatInt(int64(len(models))), Detail: "model IDs", Color: lipgloss.Color("141")},
			{Label: "agents", Value: formatInt(int64(len(agents))), Detail: "agent labels", Color: lipgloss.Color("75")},
			{Label: "messages", Value: formatInt(int64(len(filtered.messages))), Detail: "with metadata", Color: lipgloss.Color("214")},
		}, m.width)),
		renderSection("Providers", renderCountBars(topCounts(providers, 10), m.width)),
		renderSection("Models", renderCountBars(topCounts(models, 15), m.width)),
		renderSection("Agents", renderCountBars(topCounts(agents, 10), m.width)),
	}, "\n\n")
}

func (m model) viewStorage() string {
	rows := m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps)
	sort.Slice(rows, func(i, j int) bool { return rows[i].storageBytes > rows[j].storageBytes })

	var total int64
	projectStorage := make(map[string]int64)
	for _, row := range rows {
		total += row.storageBytes
		projectStorage[row.session.ProjectLabel] += row.storageBytes
	}

	limit := minInt(15, len(rows))
	topStorage := make([]barRow, 0, limit)
	for _, row := range rows[:limit] {
		topStorage = append(topStorage, barRow{Label: row.session.Title, Value: float64(row.storageBytes), Suffix: formatBytesSI(row.storageBytes)})
	}

	projectRows := make([]barRow, 0, len(projectStorage))
	for project, bytes := range projectStorage {
		projectRows = append(projectRows, barRow{Label: project, Value: float64(bytes), Suffix: formatBytesSI(bytes)})
	}
	sort.Slice(projectRows, func(i, j int) bool { return projectRows[i].Value > projectRows[j].Value })
	if len(projectRows) > 15 {
		projectRows = projectRows[:15]
	}

	avg := int64(0)
	if len(rows) > 0 {
		avg = total / int64(len(rows))
	}

	return strings.Join([]string{
		renderSection("Storage Analysis", renderMetricCards([]metricCard{
			{Label: "part data", Value: formatBytesSI(total), Detail: "summed parts", Color: lipgloss.Color("120")},
			{Label: "avg session", Value: formatBytesSI(avg), Detail: "part data", Color: lipgloss.Color("86")},
			{Label: "DB file", Value: formatBytesSI(m.data.DBSizeBytes), Detail: "sqlite size", Color: lipgloss.Color("214")},
			{Label: "projects", Value: formatInt(int64(len(projectStorage))), Detail: "with storage", Color: lipgloss.Color("75")},
		}, m.width)),
		renderSection("Database Fill", strings.Join([]string{
			renderGauge("part data", float64(total), float64(m.data.DBSizeBytes), m.width),
			renderGauge("dead space", float64(m.data.Vacuum.DeadBytes), float64(m.data.DBSizeBytes), m.width),
		}, "\n")),
		renderSection("Top Sessions By Storage", renderBars(topStorage, m.width)),
		renderSection("Storage By Project", renderBars(projectRows, m.width)),
	}, "\n\n")
}

func (m model) viewTools() string {
	filtered := m.filtered()
	counts := make(map[string]int)
	for _, tool := range filtered.tools {
		counts[tool.ToolName]++
	}
	daily := dailyToolBars(filtered.tools, 20)

	return strings.Join([]string{
		renderSection("Tool Usage", renderMetricCards([]metricCard{
			{Label: "tool calls", Value: formatInt(int64(len(filtered.tools))), Detail: "range total", Color: lipgloss.Color("111")},
			{Label: "unique tools", Value: formatInt(int64(len(counts))), Detail: "tool names", Color: lipgloss.Color("86")},
			{Label: "latest day", Value: latestSuffix(daily), Detail: "calls", Color: lipgloss.Color("214")},
		}, m.width)),
		renderSection("Tool Call Pulse", renderSparkRow("calls/day", daily, m.width)),
		renderSection("Most Used Tools", renderCountBars(topCounts(counts, 20), m.width)),
		renderSection("Tool Calls By Day", renderBars(daily, m.width)),
	}, "\n\n")
}

func (m model) viewCleanup() string {
	archived := m.archivedCandidates()
	old := m.oldCandidates()
	large := m.largeCandidates()
	selected := m.selectedCandidates()

	return strings.Join([]string{
		renderSection("Storage Cleanup", strings.Join([]string{
			renderMetricCards([]metricCard{
				{Label: "archived", Value: formatInt(int64(len(archived))), Detail: formatBytesSI(totalStorage(archived)), Color: lipgloss.Color("214")},
				{Label: "old", Value: formatInt(int64(len(old))), Detail: fmt.Sprintf(">%dd  %s", m.ageThreshold, formatBytesSI(totalStorage(old))), Color: lipgloss.Color("203")},
				{Label: "large", Value: formatInt(int64(len(large))), Detail: fmt.Sprintf(">%.0f MB  %s", m.sizeThreshold, formatBytesSI(totalStorage(large))), Color: lipgloss.Color("141")},
				{Label: "selected", Value: formatInt(int64(len(selected))), Detail: formatBytesSI(totalStorage(selected)), Color: lipgloss.Color("86")},
			}, m.width),
			mutedStyle.Render("Deletes cascade to messages/parts. Vacuum is required to shrink the DB file."),
			mutedStyle.Render("Sort: " + cleanupSortLabels[m.cleanupSort]),
		}, "\n")),
		m.cleanupTable.View(),
	}, "\n\n")
}

func (m model) viewVacuum() string {
	stats := m.data.Vacuum
	deadPercent := 0.0
	if stats.DBSizeBytes > 0 {
		deadPercent = float64(stats.DeadBytes) / float64(stats.DBSizeBytes) * 100
	}

	directStatus := successStyle.Render("direct vacuum has enough free disk")
	if !stats.CanDirect {
		directStatus = warnStyle.Render("direct vacuum does not have enough free disk; use RAM disk on macOS")
	}

	return strings.Join([]string{
		renderSection("Vacuum", strings.Join([]string{
			renderMetricCards([]metricCard{
				{Label: "DB file", Value: formatBytesSI(stats.DBSizeBytes), Detail: "sqlite size", Color: lipgloss.Color("214")},
				{Label: "live data", Value: formatBytesSI(stats.LiveBytes), Detail: "kept pages", Color: lipgloss.Color("86")},
				{Label: "dead space", Value: formatBytesSI(stats.DeadBytes), Detail: fmt.Sprintf("%.1f%%", deadPercent), Color: lipgloss.Color("203")},
				{Label: "free disk", Value: formatBytesSI(stats.FreeDiskBytes), Detail: "available", Color: lipgloss.Color("75")},
			}, m.width),
			"After deletes, SQLite keeps freed pages on the freelist. Vacuum rewrites live pages into a compact database.",
		}, "\n")),
		renderSection("File Composition", strings.Join([]string{
			renderGauge("live", float64(stats.LiveBytes), float64(stats.DBSizeBytes), m.width),
			renderGauge("dead", float64(stats.DeadBytes), float64(stats.DBSizeBytes), m.width),
		}, "\n")),
		renderSection("SQLite Pages", fmt.Sprintf("  page size: %s   pages: %s   freelist pages: %s   auto vacuum: %s", formatBytesSI(stats.PageSize), formatInt(stats.PageCount), formatInt(stats.FreelistCount), formatInt(stats.AutoVacuum))),
		renderSection("Actions", strings.Join([]string{
			directStatus,
			"  v  Direct vacuum: write compacted DB next to the original, swap it in, remove backup.",
			"  m  RAM disk vacuum: macOS-only, write compacted DB to memory, then swap it in.",
			mutedStyle.Render("Safety: swaps use an on-disk .bak file and restore if copying the compacted database fails."),
		}, "\n")),
	}, "\n\n")
}

func (m model) filtered() filteredData {
	start, end := m.currentRange()
	data := filteredData{}
	for _, session := range m.data.Sessions {
		if inRange(session.Created, start, end) {
			data.sessions = append(data.sessions, session)
		}
	}
	for _, message := range m.data.Messages {
		if inRange(message.Created, start, end) {
			data.messages = append(data.messages, message)
		}
	}
	for _, step := range m.data.Steps {
		if inRange(step.Created, start, end) {
			data.steps = append(data.steps, step)
		}
	}
	for _, tool := range m.data.Tools {
		if inRange(tool.Created, start, end) {
			data.tools = append(data.tools, tool)
		}
	}
	return data
}

func (m model) currentRange() (time.Time, time.Time) {
	if !m.ready {
		now := time.Now()
		return dayStart(now), dayEnd(now)
	}

	end := dayEnd(m.data.MaxDate)
	filter := filters[m.filterIndex]
	if filter.days == 0 {
		return dayStart(m.data.MinDate), end
	}

	return dayStart(end.AddDate(0, 0, -filter.days+1)), end
}

func (m model) filterLabel() string {
	start, end := m.currentRange()
	return fmt.Sprintf("%s (%s to %s)", filters[m.filterIndex].label, formatDate(start), formatDate(end))
}

func inRange(value, start, end time.Time) bool {
	return !value.Before(start) && !value.After(end)
}

func (m model) sessionRows(sessions []Session, messages []Message, steps []StepFinish) []sessionRollup {
	rowsByID := make(map[string]*sessionRollup, len(sessions))
	rows := make([]sessionRollup, 0, len(sessions))
	for _, session := range sessions {
		storage := m.data.Storage[session.ID]
		rows = append(rows, sessionRollup{session: session, storageBytes: storage.DataBytes, partCount: storage.PartCount})
		rowsByID[session.ID] = &rows[len(rows)-1]
	}

	for _, message := range messages {
		if row := rowsByID[message.SessionID]; row != nil {
			row.messages++
		}
	}
	for _, step := range steps {
		if row := rowsByID[step.SessionID]; row != nil {
			row.cost += step.Cost
			row.tokens += step.TokensTotal
		}
	}

	m.sortSessionRows(rows)
	return rows
}

func (m model) sortSessionRows(rows []sessionRollup) {
	sort.Slice(rows, func(i, j int) bool {
		switch m.sessionSort {
		case 0:
			if rows[i].cost == rows[j].cost {
				return rows[i].session.Created.After(rows[j].session.Created)
			}
			return rows[i].cost > rows[j].cost
		case 1:
			if rows[i].storageBytes == rows[j].storageBytes {
				return rows[i].session.Created.After(rows[j].session.Created)
			}
			return rows[i].storageBytes > rows[j].storageBytes
		case 2:
			if rows[i].messages == rows[j].messages {
				return rows[i].session.Created.After(rows[j].session.Created)
			}
			return rows[i].messages > rows[j].messages
		default:
			return rows[i].session.Created.After(rows[j].session.Created)
		}
	})
}

func (m model) cleanupRows() []sessionRollup {
	rows := m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps)
	sort.Slice(rows, func(i, j int) bool {
		switch m.cleanupSort {
		case 0:
			return rows[i].storageBytes > rows[j].storageBytes
		case 1:
			return rows[i].session.Created.Before(rows[j].session.Created)
		case 2:
			return rows[i].cost > rows[j].cost
		default:
			return rows[i].partCount > rows[j].partCount
		}
	})

	if len(rows) > 100 {
		rows = rows[:100]
	}
	return rows
}

func (m *model) resizeComponents() {
	if m.width <= 0 {
		m.width = 100
	}
	if m.height <= 0 {
		m.height = 30
	}

	m.help.SetWidth(m.width)
	m.body.SetWidth(m.width)
	m.body.SetHeight(m.bodyHeight())
	m.sessionsTable.SetColumns(sessionTableColumns(m.width))
	m.sessionsTable.SetWidth(m.width)
	m.sessionsTable.SetHeight(m.tableHeight())
	m.cleanupTable.SetColumns(cleanupTableColumns(m.width))
	m.cleanupTable.SetWidth(m.width)
	m.cleanupTable.SetHeight(m.tableHeight())
}

func (m model) bodyHeight() int {
	return maxInt(6, m.height-8)
}

func (m model) tableHeight() int {
	return maxInt(6, m.bodyHeight()-5)
}

func (m *model) resetNavigation() {
	m.body.GotoTop()
	m.sessionsTable.SetCursor(0)
	m.cleanupTable.SetCursor(0)
}

func (m *model) refreshBodyViewport() {
	if !m.ready {
		return
	}
	m.body.SetWidth(m.width)
	m.body.SetHeight(m.bodyHeight())
	m.body.SetContent(m.currentBody())
}

func (m *model) refreshTables() {
	if !m.ready {
		return
	}
	m.refreshSessionTable()
	m.refreshCleanupTable()
}

func (m *model) refreshSessionTable() {
	filtered := m.filtered()
	rows := m.sessionRows(filtered.sessions, filtered.messages, filtered.steps)
	tableRows := make([]table.Row, 0, len(rows))
	for _, row := range rows {
		tableRows = append(tableRows, table.Row{
			row.session.Title,
			row.session.ProjectLabel,
			formatInt(row.messages),
			formatMoney(row.cost),
			formatTokens(row.tokens),
			formatBytesSI(row.storageBytes),
			formatDate(row.session.Created),
		})
	}
	m.sessionsTable.SetRows(tableRows)
}

func (m *model) refreshCleanupTable() {
	rows := m.cleanupRows()
	tableRows := make([]table.Row, 0, len(rows))
	for _, row := range rows {
		selected := ""
		if m.selected[row.session.ID] {
			selected = "✓"
		}
		tableRows = append(tableRows, table.Row{
			selected,
			row.session.Title,
			row.session.ProjectLabel,
			formatBytesSI(row.storageBytes),
			formatInt(row.partCount),
			formatMoney(row.cost),
			formatInt(int64(ageDays(row.session.Created, m.data.LoadedAt))),
			formatDate(row.session.Created),
		})
	}
	m.cleanupTable.SetRows(tableRows)
}

func (m *model) pruneSelection() {
	live := make(map[string]bool, len(m.data.Sessions))
	for _, session := range m.data.Sessions {
		live[session.ID] = true
	}
	for id := range m.selected {
		if !live[id] {
			delete(m.selected, id)
		}
	}
}

func (m model) archivedCandidates() []sessionRollup {
	return filterRollups(m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps), func(row sessionRollup) bool {
		return row.session.Archived
	})
}

func (m model) oldCandidates() []sessionRollup {
	return filterRollups(m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps), func(row sessionRollup) bool {
		return ageDays(row.session.Created, m.data.LoadedAt) > m.ageThreshold
	})
}

func (m model) largeCandidates() []sessionRollup {
	thresholdBytes := int64(m.sizeThreshold * 1_000_000)
	return filterRollups(m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps), func(row sessionRollup) bool {
		return row.storageBytes > thresholdBytes
	})
}

func (m model) selectedCandidates() []sessionRollup {
	return filterRollups(m.sessionRows(m.data.Sessions, m.data.Messages, m.data.Steps), func(row sessionRollup) bool {
		return m.selected[row.session.ID]
	})
}

func filterRollups(rows []sessionRollup, keep func(sessionRollup) bool) []sessionRollup {
	filtered := make([]sessionRollup, 0)
	for _, row := range rows {
		if keep(row) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

func totals(steps []StepFinish) (float64, float64) {
	var cost, tokens float64
	for _, step := range steps {
		cost += step.Cost
		tokens += step.TokensTotal
	}
	return cost, tokens
}

func dailySessionBars(sessions []Session, limit int) []barRow {
	counts := make(map[string]int)
	for _, session := range sessions {
		counts[formatDate(session.Created)]++
	}
	return dailyCountBars(counts, limit)
}

func dailyCostBars(steps []StepFinish, limit int) []barRow {
	counts := make(map[string]float64)
	for _, step := range steps {
		counts[formatDate(step.Created)] += step.Cost
	}
	return dailyFloatBars(counts, limit, formatMoney)
}

func dailyTokenBars(steps []StepFinish, limit int) []barRow {
	counts := make(map[string]float64)
	for _, step := range steps {
		counts[formatDate(step.Created)] += step.TokensTotal
	}
	return dailyFloatBars(counts, limit, formatTokens)
}

func dailyToolBars(tools []ToolUsage, limit int) []barRow {
	counts := make(map[string]int)
	for _, tool := range tools {
		counts[formatDate(tool.Created)]++
	}
	return dailyCountBars(counts, limit)
}

func dailyCountBars(counts map[string]int, limit int) []barRow {
	values := make(map[string]float64, len(counts))
	for date, count := range counts {
		values[date] = float64(count)
	}
	return dailyFloatBars(values, limit, func(value float64) string { return formatInt(int64(value)) })
}

func dailyFloatBars(values map[string]float64, limit int, suffix func(float64) string) []barRow {
	dates := make([]string, 0, len(values))
	for date := range values {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	if len(dates) > limit {
		dates = dates[len(dates)-limit:]
	}

	rows := make([]barRow, 0, len(dates))
	for _, date := range dates {
		rows = append(rows, barRow{Label: date, Value: values[date], Suffix: suffix(values[date])})
	}
	return rows
}

func renderCountBars(rows []countRow, width int) string {
	barRows := make([]barRow, 0, len(rows))
	for _, row := range rows {
		barRows = append(barRows, barRow{Label: row.Label, Value: float64(row.Count), Suffix: formatInt(int64(row.Count))})
	}
	return renderBars(barRows, width)
}

func totalStorage(rows []sessionRollup) int64 {
	var total int64
	for _, row := range rows {
		total += row.storageBytes
	}
	return total
}

func ageDays(created, now time.Time) int {
	if now.Before(created) {
		return 0
	}
	return int(now.Sub(created).Hours() / 24)
}
