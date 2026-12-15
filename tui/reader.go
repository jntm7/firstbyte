// Package tui implements the interactive Bubble Tea terminal reader (`firstbyte read`).
package tui

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jntm7/firstbyte/filter"
	"github.com/jntm7/firstbyte/notify"
	"github.com/jntm7/firstbyte/render"
)

type focusPane int

const (
	paneArticles focusPane = iota
	paneSources
)

// Options configures the interactive terminal reader.
type Options struct {
	Date         string
	Groups       []notify.ArticleGroup
	InitialRead  func(link string) bool       // optional predicate seeding already-read state (e.g. with --all)
	OnToggleRead func(link string, read bool) // optional callback invoked when an article is marked read or unread
	OpenURL      func(url string) error       // optional browser opener override (used by tests)
}

// Run launches the full-screen Bubble Tea article reader and blocks until the user quits.
func Run(opts Options) error {
	m := newModel(opts)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

type openResultMsg struct {
	err error
}

type sourceEntry struct {
	name  string
	total int
}

type model struct {
	date         string
	sources      []sourceEntry
	activeSource int
	sourceOffset int
	focus        focusPane
	allItems     []filter.Article
	filtered     []filter.Article
	cursor       int
	offset       int
	searching    bool
	query        string
	read         map[string]bool
	status       string
	width        int
	height       int
	onToggleRead func(string, bool)
	openURL      func(string) error
}

func newModel(opts Options) model {
	var all []filter.Article
	sources := make([]sourceEntry, 0, len(opts.Groups)+1)
	sources = append(sources, sourceEntry{name: "All"})

	read := make(map[string]bool)
	for _, g := range opts.Groups {
		sources = append(sources, sourceEntry{name: g.Source, total: len(g.Items)})
		for _, a := range g.Items {
			all = append(all, a)
			if opts.InitialRead != nil && opts.InitialRead(a.Link) {
				read[a.Link] = true
			}
		}
	}
	sources[0].total = len(all)

	opener := opts.OpenURL
	if opener == nil {
		opener = openBrowser
	}

	m := model{
		date:         opts.Date,
		sources:      sources,
		focus:        paneArticles,
		allItems:     all,
		read:         read,
		width:        110,
		height:       32,
		onToggleRead: opts.OnToggleRead,
		openURL:      opener,
	}
	m.applyFilter()
	return m
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampArticleScroll()
		m.clampSourceScroll()
		return m, nil

	case openResultMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("open failed: %v", msg.err)
		} else {
			m.status = "Opened in browser"
		}
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			return m.handleSearchKey(msg)
		}
		return m.handleNormalKey(msg)
	}
	return m, nil
}

func (m model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.searching = false
		m.query = ""
		m.applyFilter()
	case tea.KeyEnter:
		m.searching = false
	case tea.KeyBackspace:
		runes := []rune(m.query)
		if len(runes) > 0 {
			m.query = string(runes[:len(runes)-1])
			m.applyFilter()
		}
	case tea.KeyRunes, tea.KeySpace:
		m.query += msg.String()
		m.applyFilter()
	}
	return m, nil
}

func (m model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.status = ""
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		if m.showSidebar() {
			m.toggleFocus()
		} else {
			m.selectSource((m.activeSource + 1) % len(m.sources))
		}
	case "shift+tab":
		if m.showSidebar() {
			m.toggleFocus()
		} else {
			m.selectSource((m.activeSource - 1 + len(m.sources)) % len(m.sources))
		}
	case "h", "left":
		if m.showSidebar() {
			m.focus = paneSources
		} else {
			m.selectSource((m.activeSource - 1 + len(m.sources)) % len(m.sources))
		}
	case "l", "right":
		if m.showSidebar() {
			m.focus = paneArticles
		} else {
			m.selectSource((m.activeSource + 1) % len(m.sources))
		}
	case "]":
		m.selectSource((m.activeSource + 1) % len(m.sources))
	case "[":
		m.selectSource((m.activeSource - 1 + len(m.sources)) % len(m.sources))
	case "j", "down":
		m.moveDown()
	case "k", "up":
		m.moveUp()
	case "g", "home":
		m.moveTop()
	case "G", "end":
		m.moveBottom()
	case "/":
		m.searching = true
	case "esc":
		if m.query != "" {
			m.query = ""
			m.applyFilter()
		}
	case "m":
		if a, ok := m.selected(); ok {
			nowRead := !m.read[a.Link]
			m.setArticleRead(a.Link, nowRead)
			if nowRead {
				m.status = "Marked as read"
			} else {
				m.status = "Marked as unread"
			}
		}
	case "enter":
		if m.focus == paneSources && m.showSidebar() {
			m.focus = paneArticles
			return m, nil
		}
		return m.openSelected()
	case "o":
		return m.openSelected()
	}
	return m, nil
}

func (m *model) toggleFocus() {
	if m.focus == paneSources {
		m.focus = paneArticles
	} else {
		m.focus = paneSources
	}
}

func (m *model) moveDown() {
	if m.focus == paneSources && m.showSidebar() {
		if m.activeSource < len(m.sources)-1 {
			m.selectSource(m.activeSource + 1)
		}
		return
	}
	if m.cursor < len(m.filtered)-1 {
		m.cursor++
		m.clampArticleScroll()
	}
}

func (m *model) moveUp() {
	if m.focus == paneSources && m.showSidebar() {
		if m.activeSource > 0 {
			m.selectSource(m.activeSource - 1)
		}
		return
	}
	if m.cursor > 0 {
		m.cursor--
		m.clampArticleScroll()
	}
}

func (m *model) moveTop() {
	if m.focus == paneSources && m.showSidebar() {
		m.selectSource(0)
		return
	}
	m.cursor = 0
	m.offset = 0
}

func (m *model) moveBottom() {
	if m.focus == paneSources && m.showSidebar() {
		m.selectSource(len(m.sources) - 1)
		return
	}
	if len(m.filtered) > 0 {
		m.cursor = len(m.filtered) - 1
		m.clampArticleScroll()
	}
}

func (m *model) selectSource(idx int) {
	if idx < 0 || idx >= len(m.sources) {
		return
	}
	m.activeSource = idx
	m.clampSourceScroll()
	m.applyFilter()
}

func (m model) openSelected() (tea.Model, tea.Cmd) {
	a, ok := m.selected()
	if !ok {
		return m, nil
	}
	m.setArticleRead(a.Link, true)
	link := a.Link
	opener := m.openURL
	return m, func() tea.Msg {
		return openResultMsg{err: opener(link)}
	}
}

func (m *model) applyFilter() {
	src := m.sources[m.activeSource].name
	q := strings.ToLower(strings.TrimSpace(m.query))

	m.filtered = m.filtered[:0]
	for _, a := range m.allItems {
		if src != "All" && a.Source != src {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(a.Title+" "+a.Description), q) {
			continue
		}
		m.filtered = append(m.filtered, a)
	}

	m.cursor = 0
	m.offset = 0
}

func (m model) selected() (filter.Article, bool) {
	if len(m.filtered) == 0 || m.cursor < 0 || m.cursor >= len(m.filtered) {
		return filter.Article{}, false
	}
	return m.filtered[m.cursor], true
}

func (m *model) setArticleRead(link string, read bool) {
	if read {
		m.read[link] = true
	} else {
		delete(m.read, link)
	}
	if m.onToggleRead != nil {
		m.onToggleRead(link, read)
	}
}

func (m model) unreadCountFor(source string) int {
	n := 0
	for _, a := range m.allItems {
		if source != "All" && a.Source != source {
			continue
		}
		if !m.read[a.Link] {
			n++
		}
	}
	return n
}

func (m model) showSidebar() bool {
	return m.width >= 76
}

func (m model) sidebarWidth() int {
	w := m.width / 4
	if w < 24 {
		w = 24
	}
	if w > 30 {
		w = 30
	}
	return w
}

func (m model) bodyHeight() int {
	h := m.height - 4
	if h < 12 {
		return 12
	}
	return h
}

func (m model) previewHeight() int {
	h := m.bodyHeight() / 3
	if h < 6 {
		return 6
	}
	if h > 10 {
		return 10
	}
	return h
}

func (m model) articleListRows() int {
	rows := m.bodyHeight() - m.previewHeight() - 5
	if rows < 3 {
		return 3
	}
	return rows
}

func (m model) sidebarRows() int {
	rows := m.bodyHeight() - 3
	if rows < 4 {
		return 4
	}
	return rows
}

func (m *model) clampArticleScroll() {
	visible := m.articleListRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *model) clampSourceScroll() {
	visible := m.sidebarRows()
	if m.activeSource < m.sourceOffset {
		m.sourceOffset = m.activeSource
	}
	if m.activeSource >= m.sourceOffset+visible {
		m.sourceOffset = m.activeSource - visible + 1
	}
	if m.sourceOffset < 0 {
		m.sourceOffset = 0
	}
}

func (m model) View() string {
	var out strings.Builder

	out.WriteString(m.renderHeader())
	out.WriteString("\n")

	if m.showSidebar() {
		sideW := m.sidebarWidth()
		rightW := m.width - sideW - 1
		if rightW < 40 {
			rightW = 40
		}
		sidebar := m.renderSidebar(sideW, m.bodyHeight())
		rightCol := lipgloss.JoinVertical(
			lipgloss.Left,
			m.renderArticlesPane(rightW),
			m.renderPreviewPane(rightW),
		)
		out.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, sidebar, " ", rightCol))
	} else {
		out.WriteString(m.renderCompactSourceBar())
		out.WriteString("\n")
		out.WriteString(m.renderArticlesPane(m.width))
		out.WriteString("\n")
		out.WriteString(m.renderPreviewPane(m.width))
	}

	out.WriteString("\n")
	out.WriteString(m.renderFooter())
	return out.String()
}

func (m model) renderHeader() string {
	unread := m.unreadCountFor("All")
	parts := []string{
		styleAppBadge.Render("FirstByte"),
		styleDate.Render(m.date),
		styleMuted.Render(fmt.Sprintf("%d unread • %d total", unread, len(m.allItems))),
	}
	if m.searching {
		parts = append(parts, styleSearchBadge.Render(fmt.Sprintf("/ %s_", m.query)))
	} else if m.query != "" {
		parts = append(parts, styleSearchBadge.Render(fmt.Sprintf("filter: %s (esc)", m.query)))
	}
	return strings.Join(parts, "  ")
}

func (m model) renderSidebar(width, height int) string {
	innerW := width - 4
	if innerW < 12 {
		innerW = 12
	}

	titleStyle := stylePaneTitleBlurred
	paneStyle := stylePaneBlurred
	if m.focus == paneSources {
		titleStyle = stylePaneTitleFocused
		paneStyle = stylePaneFocused
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", titleStyle.Render("Sources"), styleMuted.Render(fmt.Sprintf("(%d)", len(m.sources)-1)))

	visible := m.sidebarRows()
	end := m.sourceOffset + visible
	if end > len(m.sources) {
		end = len(m.sources)
	}

	for i := m.sourceOffset; i < end; i++ {
		s := m.sources[i]
		unread := m.unreadCountFor(s.name)
		countStr := fmt.Sprintf("%d", unread)

		nameBudget := innerW - len(countStr) - 5
		if nameBudget < 6 {
			nameBudget = 6
		}
		label := trimRunes(s.name, nameBudget)
		pad := innerW - lipgloss.Width(label) - len(countStr) - 4
		if pad < 1 {
			pad = 1
		}

		dot := renderSourceDot(s.name)
		countRendered := styleMuted.Render(countStr)
		if i == m.activeSource {
			bar := styleCursorBar.Render("▎")
			row := fmt.Sprintf("%s %s %s%s%s", bar, dot, label, strings.Repeat(" ", pad), countRendered)
			b.WriteString(styleRowSelected.Width(innerW).Render(row) + "\n")
		} else {
			nameRendered := label
			if unread == 0 {
				nameRendered = styleReadTitle.Render(label)
			}
			fmt.Fprintf(&b, "  %s %s%s%s\n", dot, nameRendered, strings.Repeat(" ", pad), countRendered)
		}
	}

	if end < len(m.sources) {
		b.WriteString(styleMuted.Render(fmt.Sprintf("  ↓ %d more", len(m.sources)-end)))
	}

	return paneStyle.Width(width - 2).Height(height - 2).Render(strings.TrimRight(b.String(), "\n"))
}

func (m model) renderCompactSourceBar() string {
	s := m.sources[m.activeSource]
	return fmt.Sprintf(
		"%s %s %s",
		renderSourceDot(s.name),
		renderSourcePill(s.name),
		styleMuted.Render(fmt.Sprintf("(%d/%d • tab to switch)", m.activeSource+1, len(m.sources))),
	)
}

func (m model) renderArticlesPane(width int) string {
	innerW := width - 4
	if innerW < 24 {
		innerW = 24
	}

	titleStyle := stylePaneTitleBlurred
	paneStyle := stylePaneBlurred
	if m.focus == paneArticles || !m.showSidebar() {
		titleStyle = stylePaneTitleFocused
		paneStyle = stylePaneFocused
	}

	activeName := m.sources[m.activeSource].name
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"%s %s %s\n",
		renderSourceDot(activeName),
		titleStyle.Render(activeName),
		styleMuted.Render(fmt.Sprintf("(%d articles)", len(m.filtered))),
	)

	if len(m.filtered) == 0 {
		b.WriteString(styleMuted.Render("  No matching articles."))
		return paneStyle.Width(width - 2).Height(m.articleListRows() + 1).Render(b.String())
	}

	now := time.Now()
	visible := m.articleListRows()
	end := m.offset + visible
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	showSourceTag := activeName == "All"
	for i := m.offset; i < end; i++ {
		a := m.filtered[i]
		age := render.RelativeTime(a.Published, now)

		metaPlain := age
		metaStyled := styleMuted.Render(age)
		if showSourceTag {
			metaPlain = a.Source + " • " + age
			metaStyled = renderSourcePill(a.Source) + styleMuted.Render(" • "+age)
		}

		titleBudget := innerW - lipgloss.Width(metaPlain) - 6
		if titleBudget < 14 {
			titleBudget = 14
		}
		title := trimRunes(a.Title, titleBudget)
		pad := innerW - lipgloss.Width(title) - lipgloss.Width(metaPlain) - 5
		if pad < 1 {
			pad = 1
		}

		mark := styleUnreadDot.Render("•")
		if m.read[a.Link] {
			mark = styleReadMark.Render("✓")
		}

		if i == m.cursor {
			bar := styleCursorBar.Render("▎")
			row := fmt.Sprintf("%s %s %s%s%s", bar, mark, title, strings.Repeat(" ", pad), metaStyled)
			b.WriteString(styleRowSelected.Width(innerW).Render(row) + "\n")
		} else {
			titleRendered := title
			if m.read[a.Link] {
				titleRendered = styleReadTitle.Render(title)
			}
			fmt.Fprintf(&b, "  %s %s%s%s\n", mark, titleRendered, strings.Repeat(" ", pad), metaStyled)
		}
	}

	return paneStyle.Width(width - 2).Height(visible + 1).Render(strings.TrimRight(b.String(), "\n"))
}

func (m model) renderPreviewPane(width int) string {
	innerW := width - 4
	if innerW < 24 {
		innerW = 24
	}

	a, ok := m.selected()
	if !ok {
		return stylePaneBlurred.Width(width - 2).Height(m.previewHeight() - 2).Render(styleMuted.Render("Select an article to preview."))
	}

	var p strings.Builder
	fmt.Fprintf(&p, "%s\n", styleDate.Render(trimRunes(a.Title, innerW)))
	fmt.Fprintf(
		&p,
		"%s %s %s\n",
		renderSourceDot(a.Source),
		renderSourcePill(a.Source),
		styleMuted.Render("• "+render.RelativeTime(a.Published, time.Now())),
	)
	fmt.Fprintf(&p, "%s", styleLink.Render(trimRunes(a.Link, innerW)))
	if a.Description != "" {
		descLines := m.previewHeight() - 6
		if descLines < 1 {
			descLines = 1
		}
		fmt.Fprintf(&p, "\n\n%s", trimRunes(a.Description, descLines*innerW))
	}

	return stylePaneBlurred.Width(width - 2).Height(m.previewHeight() - 2).Render(p.String())
}

func (m model) renderFooter() string {
	var help string
	switch {
	case m.searching:
		help = "type to filter • enter: keep filter • esc: clear"
	case m.focus == paneSources && m.showSidebar():
		help = "j/k: pick source • enter/l/tab: articles • /: search • q: quit"
	default:
		help = "j/k: move • h/tab: sources • [/]: prev/next source • /: search • o/enter: open • m: read • q: quit"
	}
	if m.status != "" {
		return fmt.Sprintf("%s  %s", styleMuted.Render(help), styleStatus.Render(m.status))
	}
	return styleMuted.Render(help)
}

func trimRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	if limit <= 1 {
		return "…"
	}
	return string(r[:limit-1]) + "…"
}

func openBrowser(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("refusing to open unsupported URL %q", rawURL)
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", parsed.String())
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", parsed.String())
	default:
		cmd = exec.Command("xdg-open", parsed.String())
	}
	return cmd.Run()
}
