package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

type sortOrder int

const (
	sortRelevance sortOrder = iota
	sortNewest
	sortLikes
	sortStocks
	sortComments
)

type activeTab int

const (
	tabSearch activeTab = iota
	tabFollows
	tabStocks
	tabSettings
)

type actionKind int

const (
	actNone actionKind = iota
	actTabSearch
	actTabFollows
	actTabStocks
	actTabSettings
	actTrend
	actQuit
	actModeKeyword
	actModeTag
	actModeUser
	actSearchBtn
	actToggleFollowCurrent
	actSortRelevance
	actSortNewest
	actSortLikes
	actSortStocks
	actSortComments
	actPrevPage
	actNextPage
	actFocusSearch
	actSelectArticle
	actToggleStockArticle
	actBackToList
	actLoadComments
	actOpenFollowPicker
	actPickerToggleAuthor
	actPickerToggleTag
	actPickerToggleAllTags
	actPickerApply
	actPickerCancel
	actFollowSearch
	actFollowRemove
	actSelectStockItem
	actRemoveStockItem
	actSaveToken
	actClearToken
	actFocusToken
	actToggleTokenLock
)

type hitBox struct {
	x1, y1, x2, y2 int // inclusive
	kind           actionKind
	index          int
	mode           SearchMode
	value          string
}

func (h hitBox) contains(x, y int) bool {
	return x >= h.x1 && x <= h.x2 && y >= h.y1 && y <= h.y2
}

type vLine struct {
	text    string
	boxes   []hitBox
	groupID int
	imgURL  string
	imgRow  int
}

type searchResultMsg struct {
	articles []Article
	page     int
	query    string
	mode     SearchMode
	err      error
}

type commentsLoadedMsg struct {
	itemID   string
	comments []Comment
	err      error
}

type scrollTickMsg struct{}

type clockTickMsg time.Time

type webSearchSyncMsg struct {
	mode     SearchMode
	query    string
	page     int
	articles []Article
	sortBy   string
	errMsg   string
	isTrend  bool
}

type webStateSyncMsg struct {
	sortBy string
}

type imageLoadedMsg struct {
	itemID string
	url    string
	img    *renderedImage
	err    error
}

// スタイル定義
var (
	colorHoverBg = lipgloss.Color("#3b4252")
	colorTitle   = lipgloss.Color("#38bdf8")
	colorStat    = lipgloss.Color("#fde047")
	colorTag     = lipgloss.Color("#86efac")
	colorMeta    = lipgloss.Color("#94a3b8")

	styleTabActive = lipgloss.NewStyle().
			Background(lipgloss.Color("#55c500")).
			Foreground(lipgloss.Color("#0f172a")).
			Bold(true).
			Padding(0, 1)

	styleTabInactive = lipgloss.NewStyle().
				Background(lipgloss.Color("#334155")).
				Foreground(lipgloss.Color("#e2e8f0")).
				Padding(0, 1)

	styleModeActive = lipgloss.NewStyle().
			Background(lipgloss.Color("#0ea5e9")).
			Foreground(lipgloss.Color("#0f172a")).
			Bold(true).
			Padding(0, 1)

	styleModeInactive = lipgloss.NewStyle().
				Background(lipgloss.Color("#1e293b")).
				Foreground(lipgloss.Color("#94a3b8")).
				Padding(0, 1)

	styleSortActive = lipgloss.NewStyle().
			Background(lipgloss.Color("#f59e0b")).
			Foreground(lipgloss.Color("#0f172a")).
			Bold(true).
			Padding(0, 1)

	styleSortInactive = lipgloss.NewStyle().
				Background(lipgloss.Color("#1e293b")).
				Foreground(lipgloss.Color("#cbd5e1")).
				Padding(0, 1)

	styleBtn = lipgloss.NewStyle().
			Background(lipgloss.Color("#475569")).
			Foreground(lipgloss.Color("#f8fafc")).
			Padding(0, 1)

	styleBtnAccent = lipgloss.NewStyle().
			Background(lipgloss.Color("#55c500")).
			Foreground(lipgloss.Color("#0f172a")).
			Bold(true).
			Padding(0, 1)

	styleBtnDanger = lipgloss.NewStyle().
			Background(lipgloss.Color("#dc2626")).
			Foreground(lipgloss.Color("#ffffff")).
			Padding(0, 1)

	styleBtnFollow = lipgloss.NewStyle().
			Background(lipgloss.Color("#8b5cf6")).
			Foreground(lipgloss.Color("#ffffff")).
			Bold(true).
			Padding(0, 1)

	styleBtnStocked = lipgloss.NewStyle().
			Background(lipgloss.Color("#eab308")).
			Foreground(lipgloss.Color("#0f172a")).
			Bold(true).
			Padding(0, 1)

	styleSearchBorder = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#64748b"))

	styleSearchBtnText = lipgloss.NewStyle().
				Background(lipgloss.Color("#55c500")).
				Foreground(lipgloss.Color("#0f172a")).
				Bold(true)

	styleTitle = lipgloss.NewStyle().
			Foreground(colorTitle).
			Bold(true)

	styleMeta = lipgloss.NewStyle().
			Foreground(colorMeta)

	styleTag = lipgloss.NewStyle().
			Foreground(colorTag)

	styleStat = lipgloss.NewStyle().
			Foreground(colorStat)

	styleHint = lipgloss.NewStyle().
			Foreground(colorMeta)

	styleError = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f87171")).
			Bold(true)

	styleSectionHeader = lipgloss.NewStyle().
				Foreground(colorTitle).
				Bold(true)

	styleScrollbarTrack = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#334155"))

	styleScrollbarThumb = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#55c500"))
)

func bgStyle(fg lipgloss.Color, bold bool, hl bool) lipgloss.Style {
	s := lipgloss.NewStyle().Foreground(fg)
	if bold {
		s = s.Bold(true)
	}
	if hl {
		s = s.Background(colorHoverBg)
	}
	return s
}

func fillPlain(text string, width int, hl bool) string {
	visW := lipgloss.Width(text)
	if visW < width {
		pad := strings.Repeat(" ", width-visW)
		if hl {
			pad = lipgloss.NewStyle().Background(colorHoverBg).Render(pad)
		}
		text += pad
	}
	return text
}

// wrapANSI はANSIエスケープシーケンスを壊さず表示幅 maxW 以内で折り返します（スクロールバー貫通防止）。
func wrapANSI(line string, maxW int) []string {
	if maxW <= 4 {
		return []string{line}
	}
	if lipgloss.Width(line) <= maxW {
		return []string{line}
	}

	var out []string
	var cur strings.Builder
	curW := 0
	activeSGR := ""
	hasANSI := false

	i := 0
	for i < len(line) {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && !((line[j] >= 'A' && line[j] <= 'Z') || (line[j] >= 'a' && line[j] <= 'z')) {
				j++
			}
			if j < len(line) {
				seq := line[i : j+1]
				cur.WriteString(seq)
				hasANSI = true
				if line[j] == 'm' {
					if seq == "\x1b[0m" || seq == "\x1b[m" {
						activeSGR = ""
					} else {
						activeSGR = seq
					}
				}
				i = j + 1
				continue
			}
		}

		r, size := utf8.DecodeRuneInString(line[i:])
		rw := runewidth.RuneWidth(r)
		if curW+rw > maxW && curW > 0 {
			if hasANSI {
				cur.WriteString("\x1b[0m")
			}
			out = append(out, cur.String())
			cur.Reset()
			if activeSGR != "" {
				cur.WriteString(activeSGR)
			}
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
		i += size
	}
	if cur.Len() > 0 || len(out) == 0 {
		out = append(out, cur.String())
	}
	return out
}

type followPicker struct {
	active       bool
	author       string
	authorPicked bool
	tags         []string
	tagPicked    []bool
	cursor       int // 0=author, 1..len(tags)=tag, len(tags)+1=すべて
}

func (p *followPicker) allTagsSelected() bool {
	if len(p.tagPicked) == 0 {
		return false
	}
	for _, b := range p.tagPicked {
		if !b {
			return false
		}
	}
	return true
}

func (p *followPicker) totalItems() int {
	// 0: 投稿者, 1..N: タグ, N+1: すべて（タグがある場合）
	if len(p.tags) > 0 {
		return 1 + len(p.tags) + 1
	}
	return 1
}

type model struct {
	cfg       *AppConfig
	client    *QiitaClient
	server    *ViewServer
	serverURL string

	width  int
	height int

	tab     activeTab
	mode    SearchMode
	sortBy  sortOrder
	page    int
	hasNext bool
	loading bool
	errMsg  string

	modeJustChanged bool

	searchInput textinput.Model
	tokenInput  textinput.Model
	lastQuery   string
	lastMode    SearchMode

	rawArticles     []Article
	displayArticles []Article
	listScrollPos   float64
	stockScrollPos  float64

	viewingDetail   bool
	detailOriginTab activeTab
	selectedArticle *Article
	renderedDetail  []string
	detailComments  []Comment
	detailCommErr   string
	loadingComments bool
	isTrend         bool
	now             time.Time
	imgProto        imgProtocol
	imageCache      map[string]*renderedImage
	imageErrors     map[string]string
	tokenLocked     bool
	lastScrollAt    time.Time
	scrollBurst     int

	picker followPicker

	selectedIndex  int
	stockSelIndex  int
	followSelIndex int
	hoverX         int
	hoverY         int
	usingKeyboard  bool

	lastClickKind  actionKind
	lastClickIndex int
	lastClickTime  time.Time

	scrollPos    float64
	targetScroll float64
	maxScroll    int
	ticking      bool

	leftPressed       bool
	pressX, pressY    int
	dragMoved         bool
	draggingScrollbar bool
	dragStartY        int
	dragStartScroll   float64

	lastView string
	hitBoxes []hitBox
}

func newModel(cfg *AppConfig, client *QiitaClient, server *ViewServer, serverURL string) model {
	si := textinput.New()
	si.Placeholder = "Search..."
	si.CharLimit = 200
	si.Width = 40
	si.Focus()

	ti := textinput.New()
	ti.Placeholder = "Access Token"
	ti.CharLimit = 200
	ti.Width = 50
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '*'
	ti.SetValue(cfg.GetToken())

	m := model{
		cfg:             cfg,
		client:          client,
		server:          server,
		serverURL:       serverURL,
		width:           100,
		height:          30,
		tab:             tabSearch,
		mode:            ModeKeyword,
		sortBy:          sortRelevance,
		page:            1,
		searchInput:     si,
		tokenInput:      ti,
		selectedIndex:   -1,
		stockSelIndex:   -1,
		followSelIndex:  -1,
		hoverX:          -1,
		hoverY:          -1,
		detailOriginTab: tabSearch,
		now:             time.Now(),
		imgProto:        detectImgProtocol(),
		imageCache:      make(map[string]*renderedImage),
		imageErrors:     make(map[string]string),
		tokenLocked:     cfg.GetToken() != "",
	}
	m.refreshLayout()
	return m
}

func clockTickCmd() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return clockTickMsg(t)
	})
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, clockTickCmd())
}

func (m *model) headerHeight() int {
	return 8 // タブ(0) + 検索窓枠3行(1,2,3) + モード/ページ(4) + 並び替え(5) + 期間/情報(6) + 区切り線(7)
}

func (m *model) footerHeight() int {
	return 1 // 最下部エラー専用行
}

func (m *model) bodyHeight() int {
	h := m.height - m.headerHeight() - m.footerHeight()
	if h < 4 {
		h = 4
	}
	return h
}

func (m *model) searchBoxInnerWidth() int {
	btnW := 6 // " 検索 "
	hintW := 18
	maxByTerm := m.width - btnW - hintW - 5
	innerW := 42
	if innerW > maxByTerm {
		innerW = maxByTerm
	}
	if innerW < 18 {
		innerW = 18
	}
	return innerW
}

func (m *model) updateSearchInputWidth() {
	innerW := m.searchBoxInnerWidth()
	w := innerW - 4
	if w < 10 {
		w = 10
	}
	m.searchInput.Width = w
}

func (m *model) applySort() {
	out := make([]Article, len(m.rawArticles))
	copy(out, m.rawArticles)
	switch m.sortBy {
	case sortNewest:
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		})
	case sortLikes:
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].LikesCount > out[j].LikesCount
		})
	case sortStocks:
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].StocksCount > out[j].StocksCount
		})
	case sortComments:
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].CommentsCount > out[j].CommentsCount
		})
	default:
		// 関連度順: 本文・タイトル・タグでのキーワード合計出現回数が多い順
		q := m.lastQuery
		if q != "" {
			sort.SliceStable(out, func(i, j int) bool {
				si := relevanceScore(out[i], q)
				sj := relevanceScore(out[j], q)
				if si != sj {
					return si > sj
				}
				return out[i].CreatedAt.After(out[j].CreatedAt)
			})
		}
	}
	m.displayArticles = out
}

func (m *model) resetSearchCache() {
	m.rawArticles = nil
	m.displayArticles = nil
	m.listScrollPos = 0
	m.selectedIndex = -1
	m.scrollPos = 0
	m.targetScroll = 0
}

func (m *model) startSearch(mode SearchMode, query string, page int) tea.Cmd {
	q := strings.TrimSpace(query)
	if page < 1 {
		page = 1
	}

	m.resetSearchCache()
	m.picker.active = false
	m.isTrend = false
	m.loading = true
	m.errMsg = ""
	m.modeJustChanged = false
	m.tab = tabSearch
	m.viewingDetail = false
	m.mode = mode
	m.page = page
	m.searchInput.SetValue(query)
	m.lastQuery = q
	m.lastMode = mode

	client := m.client
	md := mode
	pg := m.page
	return func() tea.Msg {
		articles, err := client.SearchItems(md, q, pg)
		return searchResultMsg{
			articles: articles,
			page:     pg,
			query:    q,
			mode:     md,
			err:      err,
		}
	}
}

func (m *model) startTrend() tea.Cmd {
	return m.startTrendPage(1)
}

func (m *model) startTrendPage(page int) tea.Cmd {
	if page < 1 {
		page = 1
	}
	if page > 100 {
		page = 100
	}
	m.resetSearchCache()
	m.picker.active = false
	m.isTrend = true
	m.loading = true
	m.errMsg = ""
	m.modeJustChanged = false
	m.tab = tabSearch
	m.viewingDetail = false
	m.page = page
	m.sortBy = sortLikes
	m.lastQuery = ""
	m.searchInput.SetValue("")
	client := m.client
	pg := page
	return func() tea.Msg {
		articles, err := client.FetchTrend(pg)
		return searchResultMsg{
			articles: articles,
			page:     pg,
			query:    "",
			mode:     ModeKeyword,
			err:      err,
		}
	}
}

func (m *model) fetchArticleImagesCmd(a Article) tea.Cmd {
	urls := extractImageURLs(a.Body, a.RenderedBody)
	if len(urls) == 0 {
		return nil
	}
	contentW := m.width - 6
	if contentW < 20 {
		contentW = 20
	}
	if contentW > 136 {
		contentW = 136
	}
	var cmds []tea.Cmd
	itemID := a.ID
	proto := m.imgProto
	for _, u := range urls {
		if _, ok := m.imageCache[u]; ok {
			continue
		}
		if _, ok := m.imageErrors[u]; ok {
			continue
		}
		rawURL := u
		cmds = append(cmds, func() tea.Msg {
			img, err := fetchAndPrepareImage(rawURL, contentW, proto)
			return imageLoadedMsg{
				itemID: itemID,
				url:    rawURL,
				img:    img,
				err:    err,
			}
		})
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m *model) openArticle(a Article, origin activeTab) tea.Cmd {
	if origin == tabSearch {
		m.listScrollPos = m.targetScroll
	} else if origin == tabStocks {
		m.stockScrollPos = m.targetScroll
	}
	cp := a
	m.picker.active = false
	m.detailOriginTab = origin
	m.selectedArticle = &cp
	m.viewingDetail = true
	m.detailComments = nil
	m.detailCommErr = ""
	m.loadingComments = false
	m.scrollPos = 0
	m.targetScroll = 0
	m.renderArticleMarkdown()
	m.server.SetArticle(&cp, nil, "")
	return m.fetchArticleImagesCmd(cp)
}

func (m *model) openFollowPickerForArticle() {
	if m.selectedArticle == nil {
		return
	}
	var tags []string
	for _, t := range m.selectedArticle.Tags {
		tags = append(tags, t.Name)
	}
	m.picker = followPicker{
		active:       true,
		author:       m.selectedArticle.User.ID,
		authorPicked: false,
		tags:         tags,
		tagPicked:    make([]bool, len(tags)),
		cursor:       0,
	}
}

func (m *model) applyFollowPicker() {
	if !m.picker.active {
		return
	}
	if m.picker.authorPicked && m.picker.author != "" {
		if !m.cfg.IsFollowed(ModeUser, m.picker.author) {
			if _, err := m.cfg.ToggleFollow(ModeUser, m.picker.author); err != nil {
				m.errMsg = "フォロー保存エラー: " + err.Error()
			}
		}
	}
	for i, tag := range m.picker.tags {
		if m.picker.tagPicked[i] && tag != "" {
			if !m.cfg.IsFollowed(ModeTag, tag) {
				if _, err := m.cfg.ToggleFollow(ModeTag, tag); err != nil {
					m.errMsg = "フォロー保存エラー: " + err.Error()
				}
			}
		}
	}
	m.picker.active = false
}

func (m *model) fetchDetailComments() tea.Cmd {
	if m.selectedArticle == nil || m.selectedArticle.ID == "" || m.loadingComments {
		return nil
	}
	m.loadingComments = true
	m.detailCommErr = ""
	client := m.client
	itemID := m.selectedArticle.ID
	return func() tea.Msg {
		comments, err := client.FetchComments(itemID)
		return commentsLoadedMsg{
			itemID:   itemID,
			comments: comments,
			err:      err,
		}
	}
}

func (m *model) backFromDetail() {
	m.picker.active = false
	m.viewingDetail = false
	m.tab = m.detailOriginTab
	if m.tab == tabStocks {
		m.scrollPos = m.stockScrollPos
		m.targetScroll = m.stockScrollPos
	} else {
		m.scrollPos = m.listScrollPos
		m.targetScroll = m.listScrollPos
	}
}

func (m *model) orderedFollows() []FollowItem {
	all := m.cfg.GetFollows()
	var out []FollowItem
	for _, md := range []SearchMode{ModeKeyword, ModeTag, ModeUser} {
		for _, f := range all {
			if f.Mode == md {
				out = append(out, f)
			}
		}
	}
	return out
}

func (m *model) renderArticleMarkdown() {
	if m.selectedArticle == nil {
		m.renderedDetail = nil
		return
	}
	// スクロールバーに絶対当たらない幅でレンダリング
	contentW := m.width - 4
	if contentW < 20 {
		contentW = 20
	}
	wrapWidth := contentW - 4
	if wrapWidth < 20 {
		wrapWidth = 20
	}
	if wrapWidth > 106 {
		wrapWidth = 106
	}

	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(wrapWidth),
	)
	var rendered string
	if err == nil {
		rendered, err = r.Render(m.selectedArticle.Body)
	}
	if err != nil {
		rendered = m.selectedArticle.Body
	}
	rendered = strings.ReplaceAll(rendered, "\r\n", "\n")

	var wrapped []string
	for _, line := range strings.Split(rendered, "\n") {
		wrapped = append(wrapped, wrapANSI(line, contentW-1)...)
	}
	m.renderedDetail = wrapped
}

func (m *model) scheduleScrollTick() tea.Cmd {
	if m.ticking {
		return nil
	}
	m.ticking = true
	return tea.Tick(16*time.Millisecond, func(time.Time) tea.Msg {
		return scrollTickMsg{}
	})
}

func (m *model) nudgeScroll(delta float64) tea.Cmd {
	m.targetScroll += delta
	if m.targetScroll < 0 {
		m.targetScroll = 0
	}
	if m.targetScroll > float64(m.maxScroll) {
		m.targetScroll = float64(m.maxScroll)
	}
	return m.scheduleScrollTick()
}

func (m *model) jumpScrollByY(mouseY int) {
	bodyH := m.bodyHeight()
	if bodyH <= 1 || m.maxScroll <= 0 {
		m.scrollPos = 0
		m.targetScroll = 0
		return
	}
	rel := float64(mouseY-m.headerHeight()) / float64(bodyH-1)
	if rel < 0 {
		rel = 0
	}
	if rel > 1 {
		rel = 1
	}
	pos := rel * float64(m.maxScroll)
	m.scrollPos = pos
	m.targetScroll = pos
}

func (m *model) ensureSelectedVisible(idx int, blockHeight int) tea.Cmd {
	if idx < 0 {
		return nil
	}
	top := float64(idx * blockHeight)
	bottom := top + float64(blockHeight)
	viewH := float64(m.bodyHeight())
	if top < m.targetScroll {
		m.targetScroll = top
		return m.scheduleScrollTick()
	}
	if bottom > m.targetScroll+viewH {
		m.targetScroll = bottom - viewH
		if m.targetScroll > float64(m.maxScroll) {
			m.targetScroll = float64(m.maxScroll)
		}
		return m.scheduleScrollTick()
	}
	return nil
}

func (m *model) switchTab(t activeTab) {
	if m.tab == tabSearch && !m.viewingDetail {
		m.listScrollPos = m.targetScroll
	} else if m.tab == tabStocks && !m.viewingDetail {
		m.stockScrollPos = m.targetScroll
	}
	m.picker.active = false
	m.tab = t
	m.viewingDetail = false
	m.modeJustChanged = false
	switch t {
	case tabSearch:
		m.tokenInput.Blur()
		m.scrollPos = m.listScrollPos
		m.targetScroll = m.listScrollPos
	case tabStocks:
		m.searchInput.Blur()
		m.tokenInput.Blur()
		m.scrollPos = m.stockScrollPos
		m.targetScroll = m.stockScrollPos
	case tabFollows:
		m.searchInput.Blur()
		m.tokenInput.Blur()
		m.scrollPos = 0
		m.targetScroll = 0
	case tabSettings:
		m.searchInput.Blur()
		m.tokenLocked = m.cfg.GetToken() != ""
		if m.tokenLocked {
			m.tokenInput.Blur()
		} else {
			m.tokenInput.Focus()
		}
		m.scrollPos = 0
		m.targetScroll = 0
	}
}

func (m *model) cycleMode() {
	switch m.mode {
	case ModeKeyword:
		m.mode = ModeTag
	case ModeTag:
		m.mode = ModeUser
	default:
		m.mode = ModeKeyword
	}
	m.modeJustChanged = true
}

func (m *model) cycleSort() {
	switch m.sortBy {
	case sortRelevance:
		m.sortBy = sortNewest
	case sortNewest:
		m.sortBy = sortLikes
	case sortLikes:
		m.sortBy = sortStocks
	case sortStocks:
		m.sortBy = sortComments
	default:
		m.sortBy = sortRelevance
	}
	m.applySort()
	m.server.SetSearchResults(m.displayArticles)
	m.scrollPos = 0
	m.targetScroll = 0
	m.listScrollPos = 0
	m.selectedIndex = -1
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < 60 {
			m.width = 60
		}
		if m.height < 16 {
			m.height = 16
		}
		m.updateSearchInputWidth()
		if m.viewingDetail && m.selectedArticle != nil {
			m.renderArticleMarkdown()
		}
		m.refreshLayout()
		return m, tea.ClearScreen

	case searchResultMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.errMsg = ""
			m.rawArticles = msg.articles
			m.hasNext = len(msg.articles) == 100
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		}

	case commentsLoadedMsg:
		m.loadingComments = false
		if m.selectedArticle != nil && m.selectedArticle.ID == msg.itemID {
			if msg.err != nil {
				m.detailCommErr = msg.err.Error()
				m.server.SetArticle(m.selectedArticle, nil, msg.err.Error())
			} else {
				m.detailComments = msg.comments
				m.detailCommErr = ""
				m.server.SetArticle(m.selectedArticle, msg.comments, "")
			}
		}

	case clockTickMsg:
		m.now = time.Time(msg)
		cmds = append(cmds, clockTickCmd())

	case webSearchSyncMsg:
		m.loading = false
		m.tab = tabSearch
		m.viewingDetail = false
		m.picker.active = false
		m.mode = msg.mode
		m.lastMode = msg.mode
		m.lastQuery = msg.query
		m.searchInput.SetValue(msg.query)
		m.page = msg.page
		m.isTrend = msg.isTrend
		switch msg.sortBy {
		case "newest":
			m.sortBy = sortNewest
		case "likes":
			m.sortBy = sortLikes
		case "stocks":
			m.sortBy = sortStocks
		case "comments":
			m.sortBy = sortComments
		default:
			m.sortBy = sortRelevance
		}
		m.errMsg = msg.errMsg
		if msg.errMsg == "" {
			m.rawArticles = msg.articles
			m.hasNext = len(msg.articles) == 100
			m.applySort()
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		}

	case webStateSyncMsg:
		if msg.sortBy != "" {
			switch msg.sortBy {
			case "newest":
				m.sortBy = sortNewest
			case "likes":
				m.sortBy = sortLikes
			case "stocks":
				m.sortBy = sortStocks
			case "comments":
				m.sortBy = sortComments
			default:
				m.sortBy = sortRelevance
			}
			m.applySort()
		}

	case imageLoadedMsg:
		if msg.err != nil {
			m.imageErrors[msg.url] = msg.err.Error()
		} else if msg.img != nil {
			m.imageCache[msg.url] = msg.img
		}

	case scrollTickMsg:
		diff := m.targetScroll - m.scrollPos
		if math.Abs(diff) < 0.25 {
			m.scrollPos = m.targetScroll
			m.ticking = false
		} else {
			m.scrollPos += diff * 0.35
			cmds = append(cmds, tea.Tick(16*time.Millisecond, func(time.Time) tea.Msg {
				return scrollTickMsg{}
			}))
		}

	case tea.MouseMsg:
		if msg.X != m.hoverX || msg.Y != m.hoverY {
			m.hoverX = msg.X
			m.hoverY = msg.Y
			if msg.Action == tea.MouseActionMotion {
				m.usingKeyboard = false
			}
		}

		switch msg.Button {
		case tea.MouseButtonWheelUp:
			cmds = append(cmds, m.nudgeScroll(-3))
		case tea.MouseButtonWheelDown:
			cmds = append(cmds, m.nudgeScroll(3))
		case tea.MouseButtonLeft:
			if msg.Action == tea.MouseActionPress {
				m.leftPressed = true
				m.pressX = msg.X
				m.pressY = msg.Y
				m.dragMoved = false
				m.dragStartY = msg.Y
				m.dragStartScroll = m.scrollPos
				if msg.Y >= m.headerHeight() && msg.Y < m.height-m.footerHeight() && msg.X >= m.width-2 {
					m.draggingScrollbar = true
					m.jumpScrollByY(msg.Y)
				}
			} else if msg.Action == tea.MouseActionMotion {
				if m.draggingScrollbar {
					m.dragMoved = true
					m.jumpScrollByY(msg.Y)
				} else if m.leftPressed {
					dy := msg.Y - m.dragStartY
					if math.Abs(float64(dy)) >= 1 {
						m.dragMoved = true
					}
					if m.dragMoved && msg.Y >= m.headerHeight() {
						pos := m.dragStartScroll - float64(dy)
						if pos < 0 {
							pos = 0
						}
						if pos > float64(m.maxScroll) {
							pos = float64(m.maxScroll)
						}
						m.scrollPos = pos
						m.targetScroll = pos
					}
				}
			} else if msg.Action == tea.MouseActionRelease {
				wasDrag := m.dragMoved || m.draggingScrollbar
				m.leftPressed = false
				m.draggingScrollbar = false
				m.dragMoved = false
				if !wasDrag {
					if cmd := m.handleLeftClick(msg.X, msg.Y); cmd != nil {
						cmds = append(cmds, cmd)
					}
				}
			}
		default:
			if msg.Action == tea.MouseActionRelease {
				m.leftPressed = false
				m.draggingScrollbar = false
				m.dragMoved = false
			} else if msg.Action == tea.MouseActionMotion && m.draggingScrollbar {
				m.jumpScrollByY(msg.Y)
			} else if msg.Action == tea.MouseActionMotion && m.leftPressed && m.pressY >= m.headerHeight() {
				dy := msg.Y - m.dragStartY
				if math.Abs(float64(dy)) >= 1 {
					m.dragMoved = true
				}
				if m.dragMoved {
					pos := m.dragStartScroll - float64(dy)
					if pos < 0 {
						pos = 0
					}
					if pos > float64(m.maxScroll) {
						pos = float64(m.maxScroll)
					}
					m.scrollPos = pos
					m.targetScroll = pos
				}
			}
		}

	case tea.KeyMsg:
		k := msg.String()

		// フォローピッカー表示中のキー操作
		if m.picker.active {
			switch k {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.picker.active = false
			case "enter":
				m.applyFollowPicker()
			case "left", "up", "k":
				if m.picker.cursor > 0 {
					m.picker.cursor--
				}
			case "right", "down", "j", "tab":
				if m.picker.cursor < m.picker.totalItems()-1 {
					m.picker.cursor++
				}
			case " ":
				c := m.picker.cursor
				if c == 0 {
					m.picker.authorPicked = !m.picker.authorPicked
				} else if c >= 1 && c <= len(m.picker.tags) {
					m.picker.tagPicked[c-1] = !m.picker.tagPicked[c-1]
				} else if c == len(m.picker.tags)+1 && len(m.picker.tags) > 0 {
					next := !m.picker.allTagsSelected()
					for i := range m.picker.tagPicked {
						m.picker.tagPicked[i] = next
					}
				}
			}
			m.refreshLayout()
			return m, nil
		}

		focused := m.searchInput.Focused() || m.tokenInput.Focused()

		switch k {
		case "ctrl+c":
			return m, tea.Quit
		case "enter":
			if m.tab == tabSettings && m.tokenInput.Focused() {
				if !m.tokenLocked {
					tok := strings.TrimSpace(m.tokenInput.Value())
					if err := m.cfg.SetToken(tok); err != nil {
						m.errMsg = "トークン保存エラー: " + err.Error()
					} else {
						m.errMsg = ""
						if tok != "" {
							m.tokenLocked = true
							m.tokenInput.Blur()
						}
					}
				}
				m.refreshLayout()
				return m, nil
			}
			if m.searchInput.Focused() || m.modeJustChanged {
				cmds = append(cmds, m.startSearch(m.mode, m.searchInput.Value(), 1))
				m.refreshLayout()
				return m, tea.Batch(cmds...)
			}
			cmds = append(cmds, m.handleOpenSelected())
			m.refreshLayout()
			return m, tea.Batch(cmds...)

		case "esc":
			wasDetail := m.viewingDetail
			if m.searchInput.Focused() {
				m.searchInput.Blur()
			} else if m.tokenInput.Focused() && !m.tokenLocked {
				m.tokenInput.Blur()
			} else if m.viewingDetail {
				m.backFromDetail()
			}
			m.refreshLayout()
			if wasDetail {
				return m, tea.ClearScreen
			}
			return m, nil
		case "up":
			if focused {
				m.searchInput.Blur()
				m.tokenInput.Blur()
			}
			m.usingKeyboard = true
			m.modeJustChanged = false
			now := time.Now()
			if now.Sub(m.lastScrollAt) < 160*time.Millisecond {
				m.scrollBurst++
			} else {
				m.scrollBurst = 0
			}
			m.lastScrollAt = now
			cmds = append(cmds, m.handleMoveUp())
			m.refreshLayout()
			if m.scrollBurst >= 2 {
				m.scrollBurst = 0
				cmds = append(cmds, tea.ClearScreen)
			}
			return m, tea.Batch(cmds...)
		case "down":
			if focused {
				m.searchInput.Blur()
				m.tokenInput.Blur()
			}
			m.usingKeyboard = true
			m.modeJustChanged = false
			now := time.Now()
			if now.Sub(m.lastScrollAt) < 160*time.Millisecond {
				m.scrollBurst++
			} else {
				m.scrollBurst = 0
			}
			m.lastScrollAt = now
			cmds = append(cmds, m.handleMoveDown())
			m.refreshLayout()
			if m.scrollBurst >= 2 {
				m.scrollBurst = 0
				cmds = append(cmds, tea.ClearScreen)
			}
			return m, tea.Batch(cmds...)
		case "pgup":
			cmds = append(cmds, m.nudgeScroll(-float64(m.bodyHeight()-2)))
			m.refreshLayout()
			cmds = append(cmds, tea.ClearScreen)
			return m, tea.Batch(cmds...)
		case "pgdown":
			cmds = append(cmds, m.nudgeScroll(float64(m.bodyHeight()-2)))
			m.refreshLayout()
			cmds = append(cmds, tea.ClearScreen)
			return m, tea.Batch(cmds...)
		}

		if !focused {
			switch k {
			case "q":
				return m, tea.Quit
			case "/":
				m.tokenInput.Blur()
				m.modeJustChanged = false
				cmds = append(cmds, m.searchInput.Focus())
			case "1":
				m.switchTab(tabSearch)
			case "2":
				m.switchTab(tabFollows)
			case "3":
				m.switchTab(tabStocks)
			case "4":
				m.switchTab(tabSettings)
			case "5":
				cmds = append(cmds, m.startTrend())
			case "m":
				m.cycleMode()
			case "r":
				m.cycleSort()
			case "l":
				if m.tab == tabSettings {
					m.tokenLocked = !m.tokenLocked
					if m.tokenLocked {
						m.tokenInput.Blur()
					} else {
						cmds = append(cmds, m.tokenInput.Focus())
					}
				}
			case "[":
				if m.page > 1 && !m.loading {
					if m.isTrend {
						cmds = append(cmds, m.startTrendPage(m.page-1))
					} else {
						cmds = append(cmds, m.startSearch(m.lastMode, m.lastQuery, m.page-1))
					}
				}
			case "]":
				if m.hasNext && m.page < 100 && !m.loading {
					if m.isTrend {
						cmds = append(cmds, m.startTrendPage(m.page+1))
					} else {
						cmds = append(cmds, m.startSearch(m.lastMode, m.lastQuery, m.page+1))
					}
				}
			case "k":
				m.usingKeyboard = true
				m.modeJustChanged = false
				cmds = append(cmds, m.handleMoveUp())
			case "j":
				m.usingKeyboard = true
				m.modeJustChanged = false
				cmds = append(cmds, m.handleMoveDown())
			case "c":
				if m.viewingDetail {
					cmds = append(cmds, m.fetchDetailComments())
				}
			case "s":
				m.handleToggleStockSelected()
			case "f":
				if m.viewingDetail && m.selectedArticle != nil {
					m.openFollowPickerForArticle()
				} else if m.tab == tabFollows {
					items := m.orderedFollows()
					if m.followSelIndex >= 0 && m.followSelIndex < len(items) {
						f := items[m.followSelIndex]
						_ = m.cfg.RemoveFollow(f.Mode, f.Value)
						if m.followSelIndex >= len(items)-1 && m.followSelIndex > 0 {
							m.followSelIndex--
						}
					}
				} else {
					val := strings.TrimSpace(m.searchInput.Value())
					if val != "" {
						if _, err := m.cfg.ToggleFollow(m.mode, val); err != nil {
							m.errMsg = "フォロー保存エラー: " + err.Error()
						} else {
							m.errMsg = ""
						}
					}
				}
			case "d":
				if m.tab == tabSettings {
					if !m.tokenLocked {
						m.tokenInput.SetValue("")
						_ = m.cfg.SetToken("")
						m.errMsg = ""
					}
				} else if m.tab == tabFollows {
					items := m.orderedFollows()
					if m.followSelIndex >= 0 && m.followSelIndex < len(items) {
						f := items[m.followSelIndex]
						_ = m.cfg.RemoveFollow(f.Mode, f.Value)
					}
				} else if m.tab == tabStocks && !m.viewingDetail {
					stocks := m.cfg.GetStocks()
					if m.stockSelIndex >= 0 && m.stockSelIndex < len(stocks) {
						_, _ = m.cfg.ToggleStock(stocks[m.stockSelIndex].Article)
					}
				}
			}
			m.refreshLayout()
			return m, tea.Batch(cmds...)
		}

		if m.searchInput.Focused() {
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			cmds = append(cmds, cmd)
		} else if m.tokenInput.Focused() {
			var cmd tea.Cmd
			m.tokenInput, cmd = m.tokenInput.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	m.refreshLayout()
	return m, tea.Batch(cmds...)
}

func (m *model) handleMoveUp() tea.Cmd {
	if !m.viewingDetail && m.tab == tabSearch && len(m.displayArticles) > 0 {
		if m.selectedIndex > 0 {
			m.selectedIndex--
		} else if m.selectedIndex == -1 {
			m.selectedIndex = 0
		}
		return m.ensureSelectedVisible(m.selectedIndex, 4)
	}
	if !m.viewingDetail && m.tab == tabStocks {
		stocks := m.cfg.GetStocks()
		if len(stocks) > 0 {
			if m.stockSelIndex > 0 {
				m.stockSelIndex--
			} else if m.stockSelIndex == -1 {
				m.stockSelIndex = 0
			}
			return m.ensureSelectedVisible(m.stockSelIndex, 4)
		}
	}
	if !m.viewingDetail && m.tab == tabFollows {
		items := m.orderedFollows()
		if len(items) > 0 {
			if m.followSelIndex > 0 {
				m.followSelIndex--
			} else if m.followSelIndex == -1 {
				m.followSelIndex = 0
			}
			return m.nudgeScroll(-1)
		}
	}
	return m.nudgeScroll(-2)
}

func (m *model) handleMoveDown() tea.Cmd {
	if !m.viewingDetail && m.tab == tabSearch && len(m.displayArticles) > 0 {
		if m.selectedIndex < len(m.displayArticles)-1 {
			m.selectedIndex++
		}
		return m.ensureSelectedVisible(m.selectedIndex, 4)
	}
	if !m.viewingDetail && m.tab == tabStocks {
		stocks := m.cfg.GetStocks()
		if len(stocks) > 0 {
			if m.stockSelIndex < len(stocks)-1 {
				m.stockSelIndex++
			}
			return m.ensureSelectedVisible(m.stockSelIndex, 4)
		}
	}
	if !m.viewingDetail && m.tab == tabFollows {
		items := m.orderedFollows()
		if len(items) > 0 {
			if m.followSelIndex < len(items)-1 {
				m.followSelIndex++
			}
			return m.nudgeScroll(1)
		}
	}
	return m.nudgeScroll(2)
}

func (m *model) handleOpenSelected() tea.Cmd {
	if m.viewingDetail {
		return nil
	}
	switch m.tab {
	case tabSearch:
		if m.selectedIndex >= 0 && m.selectedIndex < len(m.displayArticles) {
			return m.openArticle(m.displayArticles[m.selectedIndex], tabSearch)
		}
	case tabStocks:
		stocks := m.cfg.GetStocks()
		if m.stockSelIndex >= 0 && m.stockSelIndex < len(stocks) {
			return m.openArticle(stocks[m.stockSelIndex].Article, tabStocks)
		}
	case tabFollows:
		items := m.orderedFollows()
		if m.followSelIndex >= 0 && m.followSelIndex < len(items) {
			f := items[m.followSelIndex]
			return m.startSearch(f.Mode, f.Value, 1)
		}
	}
	return nil
}

func (m *model) handleToggleStockSelected() {
	var target *Article
	if m.viewingDetail && m.selectedArticle != nil {
		target = m.selectedArticle
	} else if m.tab == tabSearch && m.selectedIndex >= 0 && m.selectedIndex < len(m.displayArticles) {
		a := m.displayArticles[m.selectedIndex]
		target = &a
	} else if m.tab == tabStocks && !m.viewingDetail {
		stocks := m.cfg.GetStocks()
		if m.stockSelIndex >= 0 && m.stockSelIndex < len(stocks) {
			a := stocks[m.stockSelIndex].Article
			target = &a
		}
	}
	if target != nil {
		if _, err := m.cfg.ToggleStock(*target); err != nil {
			m.errMsg = "ストック保存エラー: " + err.Error()
		} else {
			m.errMsg = ""
		}
	}
}

func (m *model) handleLeftClick(x, y int) tea.Cmd {
	now := time.Now()
	for i := len(m.hitBoxes) - 1; i >= 0; i-- {
		hb := m.hitBoxes[i]
		if !hb.contains(x, y) {
			continue
		}
		isDouble := hb.kind == m.lastClickKind && hb.index == m.lastClickIndex && now.Sub(m.lastClickTime) <= 500*time.Millisecond
		m.lastClickKind = hb.kind
		m.lastClickIndex = hb.index
		m.lastClickTime = now

		switch hb.kind {
		case actTrend:
			return m.startTrend()
		case actQuit:
			return tea.Quit
		case actTabSearch:
			m.switchTab(tabSearch)
		case actTabFollows:
			m.switchTab(tabFollows)
		case actTabStocks:
			m.switchTab(tabStocks)
		case actTabSettings:
			m.switchTab(tabSettings)
		case actModeKeyword:
			m.mode = ModeKeyword
			m.modeJustChanged = true
			m.searchInput.Focus()
			m.tokenInput.Blur()
		case actModeTag:
			m.mode = ModeTag
			m.modeJustChanged = true
			m.searchInput.Focus()
			m.tokenInput.Blur()
		case actModeUser:
			m.mode = ModeUser
			m.modeJustChanged = true
			m.searchInput.Focus()
			m.tokenInput.Blur()
		case actFocusSearch:
			m.tokenInput.Blur()
			m.modeJustChanged = false
			return m.searchInput.Focus()
		case actSearchBtn:
			return m.startSearch(m.mode, m.searchInput.Value(), 1)
		case actToggleFollowCurrent:
			if m.viewingDetail && m.selectedArticle != nil {
				m.openFollowPickerForArticle()
			} else {
				val := strings.TrimSpace(m.searchInput.Value())
				if val != "" {
					if _, err := m.cfg.ToggleFollow(m.mode, val); err != nil {
						m.errMsg = "フォロー保存エラー: " + err.Error()
					} else {
						m.errMsg = ""
					}
				}
			}
		case actSortRelevance:
			m.sortBy = sortRelevance
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		case actSortNewest:
			m.sortBy = sortNewest
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		case actSortLikes:
			m.sortBy = sortLikes
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		case actSortStocks:
			m.sortBy = sortStocks
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		case actSortComments:
			m.sortBy = sortComments
			m.applySort()
			m.server.SetSearchResults(m.displayArticles)
			m.scrollPos = 0
			m.targetScroll = 0
			m.listScrollPos = 0
			m.selectedIndex = -1
		case actPrevPage:
			if m.page > 1 && !m.loading {
				if m.isTrend {
					return m.startTrendPage(m.page - 1)
				}
				return m.startSearch(m.lastMode, m.lastQuery, m.page-1)
			}
		case actNextPage:
			if m.hasNext && m.page < 100 && !m.loading {
				if m.isTrend {
					return m.startTrendPage(m.page + 1)
				}
				return m.startSearch(m.lastMode, m.lastQuery, m.page+1)
			}
		case actSelectArticle:
			if hb.index >= 0 && hb.index < len(m.displayArticles) {
				m.searchInput.Blur()
				m.tokenInput.Blur()
				m.modeJustChanged = false
				m.selectedIndex = hb.index
				m.usingKeyboard = true
				if isDouble {
					m.lastClickTime = time.Time{}
					return m.openArticle(m.displayArticles[hb.index], tabSearch)
				}
			}
		case actToggleStockArticle:
			var target *Article
			if m.viewingDetail && m.selectedArticle != nil && hb.index == -1 {
				target = m.selectedArticle
			} else if hb.index >= 0 && hb.index < len(m.displayArticles) {
				a := m.displayArticles[hb.index]
				target = &a
			}
			if target != nil {
				if _, err := m.cfg.ToggleStock(*target); err != nil {
					m.errMsg = "ストック保存エラー: " + err.Error()
				} else {
					m.errMsg = ""
				}
			}
		case actBackToList:
			m.backFromDetail()
		case actLoadComments:
			return m.fetchDetailComments()
		case actOpenFollowPicker:
			m.openFollowPickerForArticle()
		case actPickerToggleAuthor:
			m.picker.cursor = 0
			m.picker.authorPicked = !m.picker.authorPicked
		case actPickerToggleTag:
			if hb.index >= 0 && hb.index < len(m.picker.tagPicked) {
				m.picker.cursor = 1 + hb.index
				m.picker.tagPicked[hb.index] = !m.picker.tagPicked[hb.index]
			}
		case actPickerToggleAllTags:
			if len(m.picker.tagPicked) > 0 {
				m.picker.cursor = len(m.picker.tags) + 1
				next := !m.picker.allTagsSelected()
				for i := range m.picker.tagPicked {
					m.picker.tagPicked[i] = next
				}
			}
		case actPickerApply:
			m.applyFollowPicker()
		case actPickerCancel:
			m.picker.active = false
		case actFollowSearch:
			return m.startSearch(hb.mode, hb.value, 1)
		case actFollowRemove:
			_ = m.cfg.RemoveFollow(hb.mode, hb.value)
		case actSelectStockItem:
			stocks := m.cfg.GetStocks()
			if hb.index >= 0 && hb.index < len(stocks) {
				m.stockSelIndex = hb.index
				m.usingKeyboard = true
				if isDouble {
					m.lastClickTime = time.Time{}
					return m.openArticle(stocks[hb.index].Article, tabStocks)
				}
			}
		case actRemoveStockItem:
			stocks := m.cfg.GetStocks()
			if hb.index >= 0 && hb.index < len(stocks) {
				_, _ = m.cfg.ToggleStock(stocks[hb.index].Article)
			}
		case actToggleTokenLock:
			m.tokenLocked = !m.tokenLocked
			if m.tokenLocked {
				m.tokenInput.Blur()
			} else {
				return m.tokenInput.Focus()
			}
		case actFocusToken:
			if !m.tokenLocked {
				m.searchInput.Blur()
				return m.tokenInput.Focus()
			}
		case actSaveToken:
			if !m.tokenLocked {
				tok := strings.TrimSpace(m.tokenInput.Value())
				if err := m.cfg.SetToken(tok); err != nil {
					m.errMsg = "トークン保存エラー: " + err.Error()
				} else {
					m.errMsg = ""
					if tok != "" {
						m.tokenLocked = true
						m.tokenInput.Blur()
					}
				}
			}
		case actClearToken:
			if !m.tokenLocked {
				m.tokenInput.SetValue("")
				_ = m.cfg.SetToken("")
				m.errMsg = ""
			}
		}
		return nil
	}
	return nil
}

func addBox(boxes *[]hitBox, x, y int, text string, kind actionKind, idx int, mode SearchMode, val string) int {
	w := lipgloss.Width(text)
	if w > 0 {
		*boxes = append(*boxes, hitBox{
			x1: x, y1: y, x2: x + w - 1, y2: y,
			kind: kind, index: idx, mode: mode, value: val,
		})
	}
	return x + w
}

func (m *model) renderUsageBadge() string {
	used, limit, resetAt := m.cfg.UsageSnapshot()
	ratio := 0.0
	if limit > 0 {
		ratio = float64(used) / float64(limit)
	}
	color := "#22c55e"
	if ratio >= 0.8 {
		color = "#ef4444"
	} else if ratio >= 0.5 {
		color = "#eab308"
	}

	barWidth := 10
	filled := int(math.Round(ratio * float64(barWidth)))
	if filled < 0 {
		filled = 0
	}
	if filled > barWidth {
		filled = barWidth
	}
	usedBar := ""
	if filled > 0 {
		usedBar = lipgloss.NewStyle().Background(lipgloss.Color(color)).Render(strings.Repeat(" ", filled))
	}
	emptyBar := ""
	if barWidth-filled > 0 {
		emptyBar = lipgloss.NewStyle().Background(lipgloss.Color("#334155")).Render(strings.Repeat(" ", barWidth-filled))
	}

	label := fmt.Sprintf("API(1h): %d/%d ", used, limit)
	resetStr := ""
	if !resetAt.IsZero() {
		resetStr = fmt.Sprintf(" %s", resetAt.In(jstZone).Format("15:04"))
	}
	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Bold(true)
	return textStyle.Render(label) + usedBar + emptyBar + textStyle.Render(resetStr)
}

func (m *model) refreshLayout() {
	var boxes []hitBox
	var headerLines []string

	// ===== 0行目: タブ + q:終了 + APIカラーバー + LAN接続URL =====
	y := 0
	x := 0
	tabBtn := func(label string, active bool, kind actionKind) string {
		var s string
		if active {
			s = styleTabActive.Render(label)
		} else {
			s = styleTabInactive.Render(label)
		}
		x = addBox(&boxes, x, y, s, kind, 0, "", "")
		x++
		return s + " "
	}

	line0 := ""
	line0 += tabBtn("1:検索結果", m.tab == tabSearch && !m.isTrend, actTabSearch)
	line0 += tabBtn("2:フォロー", m.tab == tabFollows, actTabFollows)
	line0 += tabBtn("3:ストック", m.tab == tabStocks, actTabStocks)
	line0 += tabBtn("4:設定", m.tab == tabSettings, actTabSettings)
	line0 += tabBtn("5:トレンド", m.tab == tabSearch && m.isTrend, actTrend)
	line0 += tabBtn("q:終了", false, actQuit)

	// 右上に必ずLAN IP:ポートのURLを表示する（幅が足りない場合はAPIバーを省略）
	urlHint := styleTitle.Render(m.serverURL)
	usageBadge := m.renderUsageBadge()
	rightSide := usageBadge + "  " + urlHint
	pad0 := m.width - lipgloss.Width(line0) - lipgloss.Width(rightSide) - 1
	if pad0 < 1 {
		rightSide = urlHint
		pad0 = m.width - lipgloss.Width(line0) - lipgloss.Width(rightSide) - 1
	}
	if pad0 < 0 {
		pad0 = 0
	}
	fullLine0 := line0 + strings.Repeat(" ", pad0) + rightSide
	if m.width > 2 && lipgloss.Width(fullLine0) > m.width-1 {
		if ps := wrapANSI(fullLine0, m.width-1); len(ps) > 0 {
			fullLine0 = ps[0]
		}
	}
	if w := lipgloss.Width(fullLine0); m.width > 2 && w < m.width-1 {
		fullLine0 += strings.Repeat(" ", m.width-1-w)
	}
	headerLines = append(headerLines, fullLine0+"\x1b[0m\x1b[K")

	// ===== 1〜3行目: コンパクトな罫線検索窓 + 検索ボタン + /:検索窓を選択 =====
	m.updateSearchInputWidth()
	btnW := 6
	innerW := m.searchBoxInnerWidth()

	topLine := styleSearchBorder.Render("┌" + strings.Repeat("─", innerW) + "┬" + strings.Repeat("─", btnW) + "┐")
	botLine := styleSearchBorder.Render("└" + strings.Repeat("─", innerW) + "┴" + strings.Repeat("─", btnW) + "┘")

	inpView := m.searchInput.View()
	inpPad := innerW - 1 - lipgloss.Width(inpView)
	if inpPad < 0 {
		inpPad = 0
	}
	leftBorder := styleSearchBorder.Render("│")
	midBorder := styleSearchBorder.Render("│")
	rightBorder := styleSearchBorder.Render("│")
	btnCell := styleSearchBtnText.Render(" 検索 ")
	_, _, resetAt := m.cfg.UsageSnapshot()
	clockText := "  " + m.now.In(jstZone).Format("15:04:05")
	if !resetAt.IsZero() && resetAt.After(m.now) {
		rem := resetAt.Sub(m.now).Round(time.Second)
		mins := int(rem.Minutes())
		secs := int(rem.Seconds()) % 60
		clockText += fmt.Sprintf(" (API更新 %s / 残り %02d:%02d)", resetAt.In(jstZone).Format("15:04"), mins, secs)
	}
	searchHint := "  " + styleHint.Render("/:検索窓を選択") + styleMeta.Render(clockText)
	midLine := leftBorder + " " + inpView + strings.Repeat(" ", inpPad) + midBorder + btnCell + rightBorder + searchHint

	boxes = append(boxes, hitBox{
		x1: 1, y1: 2, x2: innerW, y2: 2,
		kind: actFocusSearch,
	})
	boxes = append(boxes, hitBox{
		x1: innerW + 2, y1: 1, x2: innerW + 1 + btnW, y2: 3,
		kind: actSearchBtn,
	})
	clampHdr := func(s string) string {
		maxW := m.width - 1
		if maxW < 10 {
			maxW = 10
		}
		if lipgloss.Width(s) > maxW {
			if ps := wrapANSI(s, maxW); len(ps) > 0 {
				s = ps[0]
			}
		}
		if w := lipgloss.Width(s); w < maxW {
			s += strings.Repeat(" ", maxW-w)
		}
		return s + "\x1b[0m\x1b[K"
	}
	headerLines = append(headerLines, clampHdr(topLine), clampHdr(midLine), clampHdr(botLine))

	// ===== 4行目: モード(m) + フォロー(f) + ページ移動([ / ]) =====
	y = 4
	x = 0
	modePrefix := styleMeta.Render("モード(m): ")
	x += lipgloss.Width(modePrefix)
	modeBtn := func(label string, md SearchMode, kind actionKind) string {
		var s string
		if m.mode == md {
			s = styleModeActive.Render(label)
		} else {
			s = styleModeInactive.Render(label)
		}
		x = addBox(&boxes, x, y, s, kind, 0, md, "")
		x++
		return s + " "
	}

	line4 := modePrefix
	line4 += modeBtn("キーワード", ModeKeyword, actModeKeyword)
	line4 += modeBtn("タグ", ModeTag, actModeTag)
	line4 += modeBtn("ユーザー", ModeUser, actModeUser)

	curVal := strings.TrimSpace(m.searchInput.Value())
	followLabel := "+ フォロー (f)"
	followStyle := styleBtn
	if !m.viewingDetail && curVal != "" && m.cfg.IsFollowed(m.mode, curVal) {
		followLabel = "フォロー済 (f)"
		followStyle = styleBtnFollow
	}
	followBtn := followStyle.Render(followLabel)
	x = addBox(&boxes, x, y, followBtn, actToggleFollowCurrent, 0, "", "")
	x += 2
	line4 += followBtn + "  "

	prevBtn := styleBtn.Render("◀ 前へ([)")
	x = addBox(&boxes, x, y, prevBtn, actPrevPage, 0, "", "")
	x++
	line4 += prevBtn + " "

	pageStr := styleMeta.Render(fmt.Sprintf("P.%d", m.page))
	x += lipgloss.Width(pageStr) + 1
	line4 += pageStr + " "

	nextBtn := styleBtn.Render("次へ(]) ▶")
	x = addBox(&boxes, x, y, nextBtn, actNextPage, 0, "", "")
	line4 += nextBtn
	headerLines = append(headerLines, clampHdr(line4))

	// ===== 5行目: 並び替え(r) =====
	y = 5
	x = 0
	sortBtn := func(label string, so sortOrder, kind actionKind) string {
		var s string
		if m.sortBy == so {
			s = styleSortActive.Render(label)
		} else {
			s = styleSortInactive.Render(label)
		}
		x = addBox(&boxes, x, y, s, kind, 0, "", "")
		x++
		return s + " "
	}

	line5 := styleMeta.Render("並び替え(r): ")
	x += lipgloss.Width(line5)
	line5 += sortBtn("関連度順", sortRelevance, actSortRelevance)
	line5 += sortBtn("新着順", sortNewest, actSortNewest)
	line5 += sortBtn("いいね順", sortLikes, actSortLikes)
	line5 += sortBtn("ストック順", sortStocks, actSortStocks)
	line5 += sortBtn("コメント順", sortComments, actSortComments)
	headerLines = append(headerLines, clampHdr(line5))

	// ===== 6行目: 日付専用行（常にクリアして描画崩れを防止） =====
	line6 := ""
	if m.loading {
		line6 = styleStat.Render("取得中...")
	} else if m.viewingDetail && m.selectedArticle != nil && !m.selectedArticle.CreatedAt.IsZero() {
		line6 = styleMeta.Render(m.selectedArticle.CreatedAt.In(jstZone).Format("2006年01月02日"))
	} else if m.tab == tabSearch && len(m.displayArticles) > 0 {
		dr := FormatDateRange(m.displayArticles)
		if dr != "" {
			line6 = styleMeta.Render(dr)
		}
	}
	headerLines = append(headerLines, clampHdr(line6))

	// ===== 7行目: 区切り線 =====
	divW := m.width - 1
	if divW < 10 {
		divW = 10
	}
	headerLines = append(headerLines, clampHdr(styleMeta.Render(strings.Repeat("─", divW))))

	contentW := m.width - 4
	if contentW < 20 {
		contentW = 20
	}

	hdrLen := len(headerLines)
	bodyH := m.bodyHeight()

	var vlines []vLine

	makeArticleBlock := func(idx int, a Article, selKind, btnKind actionKind, btnLabel string, btnStyle lipgloss.Style, hl bool) []vLine {
		var bl []vLine
		btn := btnStyle.Render(btnLabel)
		btnW := lipgloss.Width(btn)

		maxTitleW := contentW - btnW - 6
		if maxTitleW < 8 {
			maxTitleW = 8
		}
		titleTxt := runewidth.Truncate(a.Title, maxTitleW, "…")
		for lipgloss.Width(titleTxt) > maxTitleW && len([]rune(titleTxt)) > 1 {
			rs := []rune(titleTxt)
			titleTxt = string(rs[:len(rs)-1])
		}
		lead := bgStyle(colorTitle, false, hl).Render("  ")
		titleStyled := bgStyle(colorTitle, true, hl).Render(titleTxt)
		gapW := contentW - 2 - lipgloss.Width(titleStyled) - btnW
		if gapW < 1 {
			gapW = 1
		}
		gap := bgStyle(colorMeta, false, hl).Render(strings.Repeat(" ", gapW))

		var lbTitle []hitBox
		addBox(&lbTitle, 0, 0, strings.Repeat(" ", contentW-btnW), selKind, idx, "", a.ID)
		addBox(&lbTitle, contentW-btnW, 0, btn, btnKind, idx, "", a.ID)
		bl = append(bl, vLine{
			text:    lead + titleStyled + gap + btn,
			boxes:   lbTitle,
			groupID: idx,
		})

		// ストックアイコンは豆腐回避の ⇓ を使用
		metaRaw := fmt.Sprintf("    @%s  %s  ♡ %d ⇓%d ↳%d",
			a.User.ID,
			a.CreatedAt.In(jstZone).Format("2006年01月02日"),
			a.LikesCount, a.StocksCount, a.CommentsCount)
		metaTrunc := runewidth.Truncate(metaRaw, contentW, "…")
		metaStyled := fillPlain(bgStyle(colorStat, false, hl).Render(metaTrunc), contentW, hl)
		var lbMeta []hitBox
		addBox(&lbMeta, 0, 0, strings.Repeat(" ", contentW), selKind, idx, "", a.ID)
		bl = append(bl, vLine{
			text:    metaStyled,
			boxes:   lbMeta,
			groupID: idx,
		})

		tagRaw := "    "
		if len(a.Tags) > 0 {
			var tnames []string
			for _, t := range a.Tags {
				tnames = append(tnames, "#"+t.Name)
			}
			tagRaw += strings.Join(tnames, " ")
		}
		tagTrunc := runewidth.Truncate(tagRaw, contentW, "…")
		tagStyled := fillPlain(bgStyle(colorTag, false, hl).Render(tagTrunc), contentW, hl)
		var lbTag []hitBox
		addBox(&lbTag, 0, 0, strings.Repeat(" ", contentW), selKind, idx, "", a.ID)
		bl = append(bl, vLine{
			text:    tagStyled,
			boxes:   lbTag,
			groupID: idx,
		})

		dotW := contentW - 4
		if dotW < 4 {
			dotW = 4
		}
		bl = append(bl, vLine{
			text:    styleMeta.Render("  " + strings.Repeat("·", dotW)),
			groupID: -1,
		})
		return bl
	}

	offsetHint := int(math.Round(m.scrollPos))
	if offsetHint < 0 {
		offsetHint = 0
	}
	hoverGroupID := -1
	if !m.usingKeyboard && !m.viewingDetail && (m.tab == tabSearch || m.tab == tabStocks) {
		if m.hoverY >= hdrLen && m.hoverY < hdrLen+bodyH && m.hoverX >= 0 && m.hoverX < contentW {
			relRow := offsetHint + (m.hoverY - hdrLen)
			if relRow >= 0 && relRow%4 != 3 {
				hoverGroupID = relRow / 4
			}
		}
	}

	switch m.tab {
	case tabFollows:
		follows := m.cfg.GetFollows()
		if len(follows) == 0 {
			vlines = append(vlines, vLine{text: styleMeta.Render("  フォロー中のキーワード・タグ・ユーザーはありません。"), groupID: -1})
			vlines = append(vlines, vLine{text: styleMeta.Render("  検索窓や記事詳細で「+ フォロー (f)」から追加できます。"), groupID: -1})
		} else {
			groups := []struct {
				mode  SearchMode
				title string
			}{
				{ModeKeyword, "キーワード"},
				{ModeTag, "タグ"},
				{ModeUser, "ユーザー"},
			}
			flatIdx := 0
			for _, g := range groups {
				var items []FollowItem
				for _, f := range follows {
					if f.Mode == g.mode {
						items = append(items, f)
					}
				}
				vlines = append(vlines, vLine{
					text:    styleSectionHeader.Render(fmt.Sprintf("  ── %s (%d件) ──", g.title, len(items))),
					groupID: -1,
				})
				if len(items) == 0 {
					vlines = append(vlines, vLine{
						text:    styleMeta.Render("    （なし）"),
						groupID: -1,
					})
				} else {
					for _, f := range items {
						hl := flatIdx == m.followSelIndex
						var lb []hitBox
						lx := 4
						openBtn := styleBtnAccent.Render(f.Value)
						lx = addBox(&lb, lx, 0, openBtn, actFollowSearch, flatIdx, f.Mode, f.Value)
						lx += 2
						delBtn := styleBtnDanger.Render("解除 (d)")
						addBox(&lb, lx, 0, delBtn, actFollowRemove, flatIdx, f.Mode, f.Value)
						lead := bgStyle(colorMeta, false, hl).Render("    ")
						mid := bgStyle(colorMeta, false, hl).Render("  ")
						rowText := fillPlain(lead+openBtn+mid+delBtn, contentW, hl)
						vlines = append(vlines, vLine{
							text:    rowText,
							boxes:   lb,
							groupID: flatIdx,
						})
						flatIdx++
					}
				}
				vlines = append(vlines, vLine{text: "", groupID: -1})
			}
		}

	case tabStocks:
		if m.viewingDetail && m.selectedArticle != nil {
			vlines = m.buildDetailLines(contentW)
		} else {
			stocks := m.cfg.GetStocks()
			if len(stocks) == 0 {
				vlines = append(vlines, vLine{text: styleMeta.Render("  ストックした記事はありません。"), groupID: -1})
				vlines = append(vlines, vLine{text: styleMeta.Render("  記事を選択して「☆ ストック (s)」で保存できます。"), groupID: -1})
			} else {
				for i, s := range stocks {
					hl := false
					if m.usingKeyboard {
						hl = (i == m.stockSelIndex)
					} else {
						hl = (i == hoverGroupID)
					}
					vlines = append(vlines, makeArticleBlock(i, s.Article, actSelectStockItem, actRemoveStockItem, "解除 (d)", styleBtnDanger, hl)...)
				}
			}
		}

	case tabSettings:
		vlines = append(vlines, vLine{text: styleTitle.Render("  Qiita アクセストークン設定"), groupID: -1})
		vlines = append(vlines, vLine{text: styleMeta.Render("  保存先: " + m.cfg.ConfigPath()), groupID: -1})
		if m.tokenLocked {
			vlines = append(vlines, vLine{text: styleStat.Render("  状態: ロック中（誤入力を防ぐため編集・削除を無効化しています）"), groupID: -1})
		} else {
			vlines = append(vlines, vLine{text: styleTag.Render("  状態: ロック解除中（入力して Enter または「保存」を押すと再ロックされます）"), groupID: -1})
		}
		vlines = append(vlines, vLine{text: "", groupID: -1})

		var lbInp []hitBox
		if m.tokenLocked {
			masked := "  " + styleMeta.Render("[ロック中] ********************************")
			vlines = append(vlines, vLine{text: masked, groupID: -1})
		} else {
			inp := m.tokenInput.View()
			addBox(&lbInp, 2, 0, inp, actFocusToken, 0, "", "")
			vlines = append(vlines, vLine{text: "  " + inp, boxes: lbInp, groupID: -1})
		}
		vlines = append(vlines, vLine{text: "", groupID: -1})

		var lbBtn []hitBox
		bx := 2
		lockLabel := "ロック解除 (l)"
		lockStyle := styleSortActive
		if !m.tokenLocked {
			lockLabel = "ロックする (l)"
			lockStyle = styleBtn
		}
		lockBtn := lockStyle.Render(lockLabel)
		bx = addBox(&lbBtn, bx, 0, lockBtn, actToggleTokenLock, 0, "", "")
		bx += 2
		lineBtns := "  " + lockBtn
		if !m.tokenLocked {
			saveBtn := styleBtnAccent.Render("トークンを保存 (Enter)")
			bx = addBox(&lbBtn, bx, 0, saveBtn, actSaveToken, 0, "", "")
			bx += 2
			clrBtn := styleBtnDanger.Render("トークンを削除 (d)")
			addBox(&lbBtn, bx, 0, clrBtn, actClearToken, 0, "", "")
			lineBtns += "  " + saveBtn + "  " + clrBtn
		}
		vlines = append(vlines, vLine{text: lineBtns, boxes: lbBtn, groupID: -1})
		vlines = append(vlines, vLine{text: "", groupID: -1})
		vlines = append(vlines, vLine{text: styleMeta.Render("  ※ トークンがあるとAPI上限が 60回/時 → 1000回/時 になります。"), groupID: -1})
		vlines = append(vlines, vLine{text: styleMeta.Render("  ※ 1時間あたりの使用回数・フォロー・ストックも上記ファイルに自動保存されます。"), groupID: -1})
		vlines = append(vlines, vLine{text: "", groupID: -1})
		vlines = append(vlines, vLine{text: styleMeta.Render("  画像描画プロトコル: " + m.imgProto.String()), groupID: -1})
		vlines = append(vlines, vLine{text: styleMeta.Render("  ※ 環境変数 QIITA_TUI_IMG_PROTO=kitty|iterm2|halfblock で切替可能"), groupID: -1})

	default: // tabSearch
		if m.viewingDetail && m.selectedArticle != nil {
			vlines = m.buildDetailLines(contentW)
		} else {
			if len(m.displayArticles) == 0 && !m.loading {
				vlines = append(vlines, vLine{text: "", groupID: -1})
				vlines = append(vlines, vLine{text: styleMeta.Render("  検索窓にキーワード・タグ・ユーザー名を入力し、Enter または「検索」で実行してください。"), groupID: -1})
				vlines = append(vlines, vLine{text: styleMeta.Render("  1回クリック / ↑↓ で選択（sでストック）、ダブルクリック / Enter で記事を開きます。"), groupID: -1})
			}
			for i, a := range m.displayArticles {
				stLabel := "☆ ストック (s)"
				stStyle := styleBtn
				if m.cfg.IsStocked(a.ID) {
					stLabel = "★ ストック済 (s)"
					stStyle = styleBtnStocked
				}
				hl := false
				if m.usingKeyboard {
					hl = (i == m.selectedIndex)
				} else {
					hl = (i == hoverGroupID)
				}
				vlines = append(vlines, makeArticleBlock(i, a, actSelectArticle, actToggleStockArticle, stLabel, stStyle, hl)...)
			}
		}
	}

	totalLines := len(vlines)
	m.maxScroll = totalLines - bodyH
	if m.maxScroll < 0 {
		m.maxScroll = 0
	}
	if m.targetScroll > float64(m.maxScroll) {
		m.targetScroll = float64(m.maxScroll)
	}
	if m.scrollPos > float64(m.maxScroll) {
		m.scrollPos = float64(m.maxScroll)
	}
	offset := int(math.Round(m.scrollPos))
	if offset < 0 {
		offset = 0
	}
	if offset > m.maxScroll {
		offset = m.maxScroll
	}

	thumbSize := bodyH
	thumbStart := 0
	if totalLines > bodyH && totalLines > 0 {
		thumbSize = int(math.Round(float64(bodyH*bodyH) / float64(totalLines)))
		if thumbSize < 1 {
			thumbSize = 1
		}
		if thumbSize > bodyH {
			thumbSize = bodyH
		}
		if m.maxScroll > 0 {
			thumbStart = int(math.Round(float64(offset) / float64(m.maxScroll) * float64(bodyH-thumbSize)))
		}
	}

	var bodyLines []string
	imgStartRow := make(map[string]int)
	imgVisible := make(map[string]bool)
	for row := 0; row < bodyH; row++ {
		idx := offset + row
		var lineText string
		if idx >= 0 && idx < len(vlines) {
			vl := vlines[idx]
			lineText = vl.text
			screenY := hdrLen + row
			for _, hb := range vl.boxes {
				hb.y1 = screenY
				hb.y2 = screenY
				boxes = append(boxes, hb)
			}
			if vl.imgURL != "" && vl.imgRow == 0 {
				imgStartRow[vl.imgURL] = screenY + 1 // 1-indexed terminal row
				imgVisible[vl.imgURL] = true
			}
		}
		// スクロールバーより右へ文字が出ないよう強制チェック
		if lipgloss.Width(lineText) > contentW {
			parts := wrapANSI(lineText, contentW)
			if len(parts) > 0 {
				lineText = parts[0]
			}
		}
		visW := lipgloss.Width(lineText)
		if visW < contentW {
			lineText += strings.Repeat(" ", contentW-visW)
		}
		barChar := styleScrollbarTrack.Render("│")
		if row >= thumbStart && row < thumbStart+thumbSize {
			barChar = styleScrollbarThumb.Render("█")
		}
		bodyLines = append(bodyLines, lineText+" "+barChar+"\x1b[0m\x1b[K")
	}

	// ===== 最下部: エラー専用行（通常時は何も表示しない） =====
	footer := clampHdr("")
	if m.errMsg != "" {
		footer = clampHdr(styleError.Render(runewidth.Truncate("エラー: "+m.errMsg, m.width-2, "…")))
	}

	// プロトコル画像（Kitty / iTerm2）の描画シーケンスを末尾に合成
	var protoSeq strings.Builder
	if m.imgProto == protoKitty {
		// 前フレームの表示中プレースメントのみ削除（転送済み画像データは保持して軽量化）
		protoSeq.WriteString("\x1b_Ga=d,d=a,q=2\x1b\\")
	}
	if m.viewingDetail && (m.imgProto == protoKitty || m.imgProto == protoITerm2) {
		for u, startRow := range imgStartRow {
			if !imgVisible[u] {
				continue
			}
			ri, ok := m.imageCache[u]
			if !ok || ri == nil {
				continue
			}
			// ヘッダー/フッターへのはみ出しを防止
			if startRow < hdrLen+1 || startRow+ri.rows-1 > hdrLen+bodyH {
				continue
			}
			if m.imgProto == protoKitty {
				if !ri.transmitted {
					protoSeq.WriteString(ri.buildKittyTransmitCmd())
					ri.transmitted = true
				}
				protoSeq.WriteString(ri.buildKittyPlaceCmd(startRow, 3))
			} else if m.imgProto == protoITerm2 {
				protoSeq.WriteString(ri.buildITerm2PlaceCmd(startRow, 3))
			}
		}
	}

	all := append(headerLines, bodyLines...)
	all = append(all, footer)
	m.hitBoxes = boxes
	m.lastView = strings.Join(all, "\n") + protoSeq.String()
}

func (m *model) buildFollowPickerLines(contentW int) []vLine {
	var out []vLine
	mk := func(text string, boxes []hitBox) vLine {
		return vLine{text: text, boxes: boxes, groupID: -1}
	}

	out = append(out, mk("  "+styleTitle.Render("どれをフォローしますか？（左クリック / ↑↓←→+Space で選択、Enter で保存）"), nil))
	out = append(out, mk("  "+styleMeta.Render("投稿者"), nil))

	check := func(b bool) string {
		if b {
			return "[x]"
		}
		return "[ ]"
	}

	var lbAuth []hitBox
	authLabel := fmt.Sprintf("%s @%s", check(m.picker.authorPicked), m.picker.author)
	authStyle := styleBtn
	if m.picker.authorPicked {
		authStyle = styleBtnFollow
	} else if m.picker.cursor == 0 {
		authStyle = styleSortActive
	}
	authBtn := authStyle.Render(authLabel)
	addBox(&lbAuth, 4, 0, authBtn, actPickerToggleAuthor, 0, ModeUser, m.picker.author)
	out = append(out, mk("    "+authBtn, lbAuth))

	if len(m.picker.tags) > 0 {
		out = append(out, mk("  "+styleMeta.Render("タグ"), nil))
		var lbTags []hitBox
		tx := 4
		tagRow := "    "
		for i, tag := range m.picker.tags {
			lbl := fmt.Sprintf("%s #%s", check(m.picker.tagPicked[i]), tag)
			st := styleBtn
			if m.picker.tagPicked[i] {
				st = styleBtnFollow
			} else if m.picker.cursor == 1+i {
				st = styleSortActive
			}
			b := st.Render(lbl)
			bw := lipgloss.Width(b)
			if tx+bw > contentW-2 && tx > 4 {
				out = append(out, mk(tagRow, lbTags))
				lbTags = nil
				tx = 4
				tagRow = "    "
			}
			tx = addBox(&lbTags, tx, 0, b, actPickerToggleTag, i, ModeTag, tag)
			tagRow += b + " "
			tx++
		}

		allPicked := m.picker.allTagsSelected()
		allLbl := fmt.Sprintf("%s すべて", check(allPicked))
		allSt := styleBtn
		if allPicked {
			allSt = styleBtnAccent
		} else if m.picker.cursor == len(m.picker.tags)+1 {
			allSt = styleSortActive
		}
		allBtn := allSt.Render(allLbl)
		if tx+lipgloss.Width(allBtn) > contentW-2 && tx > 4 {
			out = append(out, mk(tagRow, lbTags))
			lbTags = nil
			tx = 4
			tagRow = "    "
		}
		addBox(&lbTags, tx, 0, allBtn, actPickerToggleAllTags, 0, "", "")
		tagRow += allBtn
		out = append(out, mk(tagRow, lbTags))
	}

	var lbAct []hitBox
	ax := 4
	okBtn := styleBtnAccent.Render("選択したものをフォロー (Enter)")
	ax = addBox(&lbAct, ax, 0, okBtn, actPickerApply, 0, "", "")
	ax += 2
	cancelBtn := styleBtn.Render("キャンセル (Esc)")
	addBox(&lbAct, ax, 0, cancelBtn, actPickerCancel, 0, "", "")
	out = append(out, mk("", nil))
	out = append(out, mk("    "+okBtn+"  "+cancelBtn, lbAct))
	out = append(out, mk("  "+styleMeta.Render(strings.Repeat("─", contentW-4)), nil))
	return out
}

func (m *model) buildDetailLines(contentW int) []vLine {
	var out []vLine
	mk := func(text string, boxes []hitBox) vLine {
		return vLine{text: text, boxes: boxes, groupID: -1}
	}
	a := *m.selectedArticle
	var lbTop []hitBox
	tx := 2
	backBtn := styleBtn.Render("◀ 一覧に戻る (Esc)")
	tx = addBox(&lbTop, tx, 0, backBtn, actBackToList, 0, "", "")
	tx += 2
	stLabel := "☆ ストック (s)"
	stStyle := styleBtn
	if m.cfg.IsStocked(a.ID) {
		stLabel = "★ ストック済 (s)"
		stStyle = styleBtnStocked
	}
	stBtn := stStyle.Render(stLabel)
	tx = addBox(&lbTop, tx, 0, stBtn, actToggleStockArticle, -1, "", a.ID)
	tx += 2

	followBtn := styleBtn.Render("+ フォロー (f)")
	tx = addBox(&lbTop, tx, 0, followBtn, actOpenFollowPicker, 0, "", "")
	tx += 2

	topLine := "  " + backBtn + "  " + stBtn + "  " + followBtn
	if a.CommentsCount > 0 && len(m.detailComments) == 0 {
		cLabel := fmt.Sprintf("コメント読込 (c) [%d件]", a.CommentsCount)
		if m.loadingComments {
			cLabel = "コメント読込中..."
		}
		cBtn := styleBtn.Render(cLabel)
		addBox(&lbTop, tx, 0, cBtn, actLoadComments, 0, "", a.ID)
		topLine += "  " + cBtn
	}
	out = append(out, mk(topLine, lbTop))
	out = append(out, mk("", nil))

	if m.picker.active {
		out = append(out, m.buildFollowPickerLines(contentW)...)
	}

	out = append(out, mk("  "+styleTitle.Render(runewidth.Truncate(a.Title, contentW-4, "…")), nil))
	meta := fmt.Sprintf("  @%s  作成:%s  ♡ %d ⇓%d ↳%d",
		a.User.ID, a.CreatedAt.In(jstZone).Format("2006年01月02日 15:04"),
		a.LikesCount, a.StocksCount, a.CommentsCount)
	out = append(out, mk(styleStat.Render(runewidth.Truncate(meta, contentW, "…")), nil))
	if len(a.Tags) > 0 {
		var tnames []string
		for _, t := range a.Tags {
			tnames = append(tnames, "#"+t.Name)
		}
		out = append(out, mk("  "+styleTag.Render(runewidth.Truncate(strings.Join(tnames, " "), contentW-4, "…")), nil))
	}
	out = append(out, mk(styleMeta.Render("  "+strings.Repeat("─", contentW-4)), nil))

	imgURLs := extractImageURLs(a.Body, a.RenderedBody)
	shownURLs := make(map[string]bool)

	for _, dl := range m.renderedDetail {
		out = append(out, mk(dl, nil))
		// glamour が描画した画像リンク行の直後にカラー画像をインライン展開
		for _, u := range imgURLs {
			if shownURLs[u] {
				continue
			}
			// 折り返しされても一致するよう先頭部分でも判定
			key := u
			if len(key) > 36 {
				key = key[:36]
			}
			if strings.Contains(dl, key) {
				shownURLs[u] = true
				if ri, ok := m.imageCache[u]; ok && ri != nil {
					if ri.proto == protoKitty || ri.proto == protoITerm2 {
						for r := 0; r < ri.rows; r++ {
							out = append(out, vLine{text: "", groupID: -1, imgURL: u, imgRow: r})
						}
					} else {
						for _, il := range ri.halfBlocks {
							out = append(out, mk("  "+il, nil))
						}
					}
					out = append(out, mk("", nil))
				} else if errStr, ok := m.imageErrors[u]; ok {
					out = append(out, mk(styleError.Render("    [画像エラー: "+runewidth.Truncate(errStr, contentW-16, "…")+"]"), nil))
				} else {
					out = append(out, mk(styleMeta.Render("    [画像読込中...]"), nil))
				}
			}
		}
	}

	// 本文中でマッチしなかった残り画像（HTML imgなど）も末尾に必ず描画
	remaining := 0
	for _, u := range imgURLs {
		if !shownURLs[u] {
			remaining++
		}
	}
	if remaining > 0 {
		out = append(out, mk("", nil))
		out = append(out, mk(styleTitle.Render(fmt.Sprintf("  記事内画像 (%d件)", remaining)), nil))
		for _, u := range imgURLs {
			if shownURLs[u] {
				continue
			}
			if ri, ok := m.imageCache[u]; ok && ri != nil {
				if ri.proto == protoKitty || ri.proto == protoITerm2 {
					for r := 0; r < ri.rows; r++ {
						out = append(out, vLine{text: "", groupID: -1, imgURL: u, imgRow: r})
					}
				} else {
					for _, il := range ri.halfBlocks {
						out = append(out, mk("  "+il, nil))
					}
				}
				out = append(out, mk("", nil))
			} else if errStr, ok := m.imageErrors[u]; ok {
				out = append(out, mk(styleError.Render("    画像エラー: "+runewidth.Truncate(errStr, contentW-16, "…")), nil))
			} else {
				out = append(out, mk(styleMeta.Render("    画像読込中..."), nil))
			}
		}
	}

	if len(m.detailComments) > 0 {
		out = append(out, mk("", nil))
		out = append(out, mk(styleTitle.Render(fmt.Sprintf("  コメント (%d件)", len(m.detailComments))), nil))
		for _, c := range m.detailComments {
			out = append(out, mk(styleMeta.Render(fmt.Sprintf("  @%s ・ %s", c.User.ID, c.CreatedAt.In(jstZone).Format("2006/01/02 15:04"))), nil))
			for _, cl := range strings.Split(strings.ReplaceAll(c.Body, "\r\n", "\n"), "\n") {
				for _, wl := range wrapANSI("    "+cl, contentW-2) {
					out = append(out, mk(wl, nil))
				}
			}
			out = append(out, mk("", nil))
		}
	} else if m.detailCommErr != "" {
		out = append(out, mk("  "+styleError.Render("コメント取得エラー: "+m.detailCommErr), nil))
	}
	return out
}

func (m model) View() string {
	return m.lastView
}
