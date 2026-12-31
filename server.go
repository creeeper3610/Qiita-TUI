package main

import (
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// ViewServer はLAN上の他デバイスからも利用できるフル機能HTML UI兼ローカルビューアです。
type ViewServer struct {
	addr      string
	publicURL string
	cfg       *AppConfig
	client    *QiitaClient
	program   *tea.Program

	mu         sync.RWMutex
	tab        string // "search", "follows", "stocks", "settings"
	mode       SearchMode
	sortBy     string // "relevance", "newest", "likes", "stocks", "comments"
	query      string
	page       int
	hasNext    bool
	errMsg     string
	infoMsg    string
	rawResults []Article
	results    []Article

	article    *Article
	comments   []Comment
	commentErr string
}

func NewViewServer(addr, publicURL string, cfg *AppConfig, client *QiitaClient) *ViewServer {
	return &ViewServer{
		addr:      addr,
		publicURL: publicURL,
		cfg:       cfg,
		client:    client,
		tab:       "search",
		mode:      ModeKeyword,
		sortBy:    "relevance",
		page:      1,
	}
}

// SetProgram はWeb側からの操作を即座にTUIへ反映するためのプログラム参照を設定します。
func (s *ViewServer) SetProgram(p *tea.Program) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.program = p
}

func (s *ViewServer) notifyTUI(msg tea.Msg) {
	s.mu.RLock()
	p := s.program
	s.mu.RUnlock()
	if p != nil {
		go p.Send(msg)
	}
}

func (s *ViewServer) SetArticle(a *Article, comments []Comment, commentErr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a != nil {
		cp := *a
		s.article = &cp
	} else {
		s.article = nil
	}
	s.comments = append([]Comment(nil), comments...)
	s.commentErr = commentErr
}

func (s *ViewServer) SetSearchResults(articles []Article) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rawResults = append([]Article(nil), articles...)
	s.results = append([]Article(nil), articles...)
	s.hasNext = len(articles) == 100
}

func (s *ViewServer) sortResultsLocked() {
	out := make([]Article, len(s.rawResults))
	copy(out, s.rawResults)
	switch s.sortBy {
	case "newest":
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		})
	case "likes":
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].LikesCount > out[j].LikesCount
		})
	case "stocks":
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].StocksCount > out[j].StocksCount
		})
	case "comments":
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].CommentsCount > out[j].CommentsCount
		})
	default:
		q := s.query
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
	s.results = out
}

func (s *ViewServer) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/search", s.handleSearch)
	mux.HandleFunc("/trend", s.handleTrend)
	mux.HandleFunc("/sort", s.handleSort)
	mux.HandleFunc("/open", s.handleOpen)
	mux.HandleFunc("/back", s.handleBack)
	mux.HandleFunc("/comments", s.handleComments)
	mux.HandleFunc("/stock", s.handleStock)
	mux.HandleFunc("/follow", s.handleFollow)
	mux.HandleFunc("/unfollow", s.handleUnfollow)
	mux.HandleFunc("/token", s.handleToken)
	mux.HandleFunc("/tab", s.handleTab)

	srv := &http.Server{
		Addr:              s.addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.ListenAndServe()
	}()
	return nil
}

var jstZone = time.FixedZone("JST", 9*3600)

func formatTimeJST(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(jstZone).Format("2006年01月02日 15:04")
}

func (s *ViewServer) redirectHome(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *ViewServer) handleTab(w http.ResponseWriter, r *http.Request) {
	t := r.URL.Query().Get("name")
	if t == "search" || t == "follows" || t == "stocks" || t == "settings" {
		s.mu.Lock()
		s.tab = t
		s.article = nil
		s.errMsg = ""
		s.mu.Unlock()
	}
	s.redirectHome(w, r)
}

func (s *ViewServer) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.FormValue("q"))
	modeStr := r.FormValue("mode")
	page, err := strconv.Atoi(r.FormValue("page"))
	if err != nil || page < 1 {
		page = 1
	}
	if page > 100 {
		page = 100
	}

	mode := ModeKeyword
	switch modeStr {
	case string(ModeTag):
		mode = ModeTag
	case string(ModeUser):
		mode = ModeUser
	}

	articles, err := s.client.SearchItems(mode, q, page)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.tab = "search"
	s.article = nil
	s.mode = mode
	s.query = q
	s.page = page
	if err != nil {
		s.errMsg = err.Error()
		s.infoMsg = ""
	} else {
		s.errMsg = ""
		s.infoMsg = ""
		s.rawResults = articles
		s.hasNext = len(articles) == 100
		s.sortResultsLocked()
	}
	s.notifyTUI(webSearchSyncMsg{
		mode:     mode,
		query:    q,
		page:     page,
		articles: append([]Article(nil), s.rawResults...),
		sortBy:   s.sortBy,
		errMsg:   s.errMsg,
		isTrend:  false,
	})
	s.redirectHome(w, r)
}

func (s *ViewServer) handleTrend(w http.ResponseWriter, r *http.Request) {
	page, err := strconv.Atoi(r.FormValue("page"))
	if err != nil || page < 1 {
		page = 1
	}
	articles, err := s.client.FetchTrend(page)
	s.mu.Lock()
	s.tab = "search"
	s.article = nil
	s.query = ""
	s.page = page
	s.hasNext = len(articles) == 100
	s.sortBy = "likes"
	if err != nil {
		s.errMsg = err.Error()
		s.infoMsg = ""
	} else {
		s.errMsg = ""
		s.infoMsg = "直近7日間のトレンドを表示中"
		s.rawResults = articles
		s.results = append([]Article(nil), articles...)
	}
	resCopy := append([]Article(nil), s.rawResults...)
	errStr := s.errMsg
	s.mu.Unlock()

	s.notifyTUI(webSearchSyncMsg{
		mode:     ModeKeyword,
		query:    "",
		page:     page,
		articles: resCopy,
		sortBy:   "likes",
		errMsg:   errStr,
		isTrend:  true,
	})
	s.redirectHome(w, r)
}

func (s *ViewServer) handleSort(w http.ResponseWriter, r *http.Request) {
	by := r.URL.Query().Get("by")
	s.mu.Lock()
	switch by {
	case "relevance", "newest", "likes", "stocks", "comments":
		s.sortBy = by
		s.sortResultsLocked()
	}
	sb := s.sortBy
	s.mu.Unlock()
	s.notifyTUI(webStateSyncMsg{sortBy: sb})
	s.redirectHome(w, r)
}

func (s *ViewServer) handleOpen(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	src := r.URL.Query().Get("src")

	s.mu.Lock()
	var found *Article
	if src == "stocks" {
		for _, st := range s.cfg.GetStocks() {
			if st.Article.ID == id {
				cp := st.Article
				found = &cp
				break
			}
		}
		s.tab = "stocks"
	} else {
		for _, a := range s.results {
			if a.ID == id {
				cp := a
				found = &cp
				break
			}
		}
		s.tab = "search"
	}
	if found != nil {
		s.article = found
		s.comments = nil
		s.commentErr = ""
		s.errMsg = ""
	}
	s.mu.Unlock()
	s.redirectHome(w, r)
}

func (s *ViewServer) handleBack(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.article = nil
	s.errMsg = ""
	s.mu.Unlock()
	s.redirectHome(w, r)
}

func (s *ViewServer) handleComments(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	var itemID string
	if s.article != nil {
		itemID = s.article.ID
	}
	s.mu.RUnlock()

	if itemID != "" {
		comments, err := s.client.FetchComments(itemID)
		s.mu.Lock()
		if s.article != nil && s.article.ID == itemID {
			if err != nil {
				s.commentErr = err.Error()
			} else {
				s.comments = comments
				s.commentErr = ""
			}
		}
		s.mu.Unlock()
	}
	s.redirectHome(w, r)
}

func (s *ViewServer) handleStock(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("id")
	s.mu.RLock()
	var target *Article
	if s.article != nil && s.article.ID == id {
		cp := *s.article
		target = &cp
	} else {
		for _, a := range s.results {
			if a.ID == id {
				cp := a
				target = &cp
				break
			}
		}
		if target == nil {
			for _, st := range s.cfg.GetStocks() {
				if st.Article.ID == id {
					cp := st.Article
					target = &cp
					break
				}
			}
		}
	}
	s.mu.RUnlock()

	if target != nil {
		if _, err := s.cfg.ToggleStock(*target); err != nil {
			s.mu.Lock()
			s.errMsg = "ストック保存エラー: " + err.Error()
			s.mu.Unlock()
		}
		s.notifyTUI(webStateSyncMsg{})
	}
	s.redirectHome(w, r)
}

func (s *ViewServer) handleFollow(w http.ResponseWriter, r *http.Request) {
	mode := SearchMode(r.FormValue("mode"))
	val := strings.TrimSpace(r.FormValue("value"))
	if mode != ModeTag && mode != ModeUser {
		mode = ModeKeyword
	}
	if val != "" {
		if _, err := s.cfg.ToggleFollow(mode, val); err != nil {
			s.mu.Lock()
			s.errMsg = "フォロー保存エラー: " + err.Error()
			s.mu.Unlock()
		}
		s.notifyTUI(webStateSyncMsg{})
	}
	s.redirectHome(w, r)
}

func (s *ViewServer) handleUnfollow(w http.ResponseWriter, r *http.Request) {
	mode := SearchMode(r.FormValue("mode"))
	val := strings.TrimSpace(r.FormValue("value"))
	if mode != ModeTag && mode != ModeUser {
		mode = ModeKeyword
	}
	_ = s.cfg.RemoveFollow(mode, val)
	s.notifyTUI(webStateSyncMsg{})
	s.redirectHome(w, r)
}

func (s *ViewServer) handleToken(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	if action == "clear" {
		_ = s.cfg.SetToken("")
		s.mu.Lock()
		s.infoMsg = "トークンを削除しました。"
		s.errMsg = ""
		s.mu.Unlock()
	} else {
		tok := strings.TrimSpace(r.FormValue("token"))
		if err := s.cfg.SetToken(tok); err != nil {
			s.mu.Lock()
			s.errMsg = "トークン保存エラー: " + err.Error()
			s.mu.Unlock()
		} else {
			s.mu.Lock()
			s.infoMsg = "トークンを保存しました。"
			s.errMsg = ""
			s.mu.Unlock()
		}
	}
	s.notifyTUI(webStateSyncMsg{})
	s.redirectHome(w, r)
}

func (s *ViewServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	tab := s.tab
	mode := s.mode
	sortBy := s.sortBy
	query := s.query
	page := s.page
	hasNext := s.hasNext
	errMsg := s.errMsg
	infoMsg := s.infoMsg
	article := s.article
	comments := append([]Comment(nil), s.comments...)
	commentErr := s.commentErr
	results := append([]Article(nil), s.results...)
	publicURL := s.publicURL
	s.mu.RUnlock()

	used, limit, resetAt := s.cfg.UsageSnapshot()
	ratio := 0.0
	if limit > 0 {
		ratio = float64(used) / float64(limit)
	}
	pct := int(math.Round(ratio * 100))
	if pct > 100 {
		pct = 100
	}
	rateColor := "#22c55e"
	if ratio >= 0.8 {
		rateColor = "#ef4444"
	} else if ratio >= 0.5 {
		rateColor = "#eab308"
	}
	resetStr := ""
	if !resetAt.IsZero() {
		resetStr = resetAt.In(jstZone).Format("15:04")
	}

	follows := s.cfg.GetFollows()
	var kwFollows, tagFollows, userFollows []FollowItem
	for _, f := range follows {
		switch f.Mode {
		case ModeTag:
			tagFollows = append(tagFollows, f)
		case ModeUser:
			userFollows = append(userFollows, f)
		default:
			kwFollows = append(kwFollows, f)
		}
	}
	stocks := s.cfg.GetStocks()
	stockedMap := make(map[string]bool, len(stocks))
	for _, st := range stocks {
		stockedMap[st.Article.ID] = true
	}

	data := struct {
		PublicURL    string
		Tab          string
		Mode         string
		SortBy       string
		Query        string
		Page         int
		PrevPage     int
		NextPage     int
		HasNext      bool
		DateRange    string
		ResultsCount int
		Results      []Article
		StockedMap   map[string]bool
		FollowCount  int
		StockCount   int
		KwFollows    []FollowItem
		TagFollows   []FollowItem
		UserFollows  []FollowItem
		Stocks       []StockItem
		IsFollowed   bool
		HasArticle   bool
		Article      *Article
		BodyHTML     template.HTML
		CreatedAt    string
		UpdatedAt    string
		Comments     []struct {
			UserID    string
			CreatedAt string
			BodyHTML  template.HTML
		}
		CommentErr string
		Used       int
		Limit      int
		Pct        int
		RateColor  string
		ResetStr   string
		ErrMsg     string
		InfoMsg    string
		HasToken   bool
		ConfigPath string
	}{
		PublicURL:    publicURL,
		Tab:          tab,
		Mode:         string(mode),
		SortBy:       sortBy,
		Query:        query,
		Page:         page,
		PrevPage:     page - 1,
		NextPage:     page + 1,
		HasNext:      hasNext,
		DateRange:    FormatDateRange(results),
		ResultsCount: len(results),
		Results:      results,
		StockedMap:   stockedMap,
		FollowCount:  len(follows),
		StockCount:   len(stocks),
		KwFollows:    kwFollows,
		TagFollows:   tagFollows,
		UserFollows:  userFollows,
		Stocks:       stocks,
		IsFollowed:   query != "" && s.cfg.IsFollowed(mode, query),
		HasArticle:   article != nil,
		Article:      article,
		CommentErr:   commentErr,
		Used:         used,
		Limit:        limit,
		Pct:          pct,
		RateColor:    rateColor,
		ResetStr:     resetStr,
		ErrMsg:       errMsg,
		InfoMsg:      infoMsg,
		HasToken:     s.cfg.GetToken() != "",
		ConfigPath:   s.cfg.ConfigPath(),
	}

	if article != nil {
		data.BodyHTML = template.HTML(article.RenderedBody)
		data.CreatedAt = formatTimeJST(article.CreatedAt)
		data.UpdatedAt = formatTimeJST(article.UpdatedAt)
		for _, c := range comments {
			data.Comments = append(data.Comments, struct {
				UserID    string
				CreatedAt string
				BodyHTML  template.HTML
			}{
				UserID:    c.User.ID,
				CreatedAt: formatTimeJST(c.CreatedAt),
				BodyHTML:  template.HTML(c.RenderedBody),
			})
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTmpl.Execute(w, data); err != nil {
		http.Error(w, fmt.Sprintf("render error: %v", err), http.StatusInternalServerError)
	}
}

var indexTmpl = template.Must(template.New("index").Funcs(template.FuncMap{
	"fmtDate": func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.In(jstZone).Format("2006年01月02日")
	},
	"urlq": func(s string) string {
		return url.QueryEscape(s)
	},
}).Parse(`<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{if .HasArticle}}{{.Article.Title}} - Qiita TUI{{else}}Qiita TUI Web{{end}}</title>
<style>
  :root {
    --bg: #0f172a;
    --panel: #1e293b;
    --card: #111827;
    --border: #334155;
    --text: #f1f5f9;
    --muted: #94a3b8;
    --blue: #38bdf8;
    --green: #55c500;
    --yellow: #fde047;
    --tag: #86efac;
    --purple: #8b5cf6;
    --amber: #f59e0b;
    --red: #ef4444;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "Hiragino Kaku Gothic ProN", "Yu Gothic UI", sans-serif;
    background: var(--bg);
    color: var(--text);
    line-height: 1.6;
  }
  a { color: var(--blue); text-decoration: none; }
  a:hover { text-decoration: underline; }
  .topbar {
    background: var(--panel);
    border-bottom: 1px solid var(--border);
    padding: 10px 14px;
    position: sticky;
    top: 0;
    z-index: 20;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-bottom: 8px;
  }
  .row:last-child { margin-bottom: 0; }
  .tabs { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; flex: 1; }
  .btn, button.btn {
    display: inline-block;
    border: none;
    background: #334155;
    color: #e2e8f0;
    padding: 5px 10px;
    border-radius: 4px;
    font-size: 13px;
    cursor: pointer;
    text-decoration: none;
    font-family: inherit;
  }
  .btn:hover { background: #475569; text-decoration: none; }
  .btn-tab-active { background: var(--green); color: #0f172a; font-weight: 700; }
  .btn-mode-active { background: #0ea5e9; color: #0f172a; font-weight: 700; }
  .btn-sort-active { background: var(--amber); color: #0f172a; font-weight: 700; }
  .btn-green { background: var(--green); color: #0f172a; font-weight: 700; }
  .btn-purple { background: var(--purple); color: #fff; font-weight: 700; }
  .btn-yellow { background: #eab308; color: #0f172a; font-weight: 700; }
  .btn-red { background: #dc2626; color: #fff; }
  .rate-box {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    font-weight: 700;
  }
  .rate-bar {
    width: 90px;
    height: 12px;
    background: #334155;
    border-radius: 2px;
    overflow: hidden;
  }
  .rate-fill { height: 100%; }
  .search-form {
    display: flex;
    max-width: 560px;
    width: 100%;
    border: 1px solid #64748b;
    border-radius: 4px;
    overflow: hidden;
    background: #0b1220;
  }
  .search-form input[type="text"] {
    flex: 1;
    border: none;
    outline: none;
    background: transparent;
    color: var(--text);
    padding: 8px 10px;
    font-size: 14px;
  }
  .search-form button {
    border: none;
    background: var(--green);
    color: #0f172a;
    font-weight: 700;
    padding: 0 18px;
    cursor: pointer;
    font-size: 14px;
  }
  .container {
    max-width: 1080px;
    margin: 0 auto;
    padding: 16px 14px 48px;
  }
  .daterange { font-size: 13px; color: var(--muted); }
  .article-row {
    border-bottom: 1px dashed #334155;
    padding: 10px 10px;
    border-radius: 4px;
  }
  .article-row:hover { background: #3b4252; }
  .article-top {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 10px;
  }
  .article-title { font-size: 16px; font-weight: 700; color: var(--blue); }
  .article-stat { font-size: 13px; color: var(--yellow); margin-top: 3px; }
  .article-tags { font-size: 12px; color: var(--tag); margin-top: 2px; }
  .card {
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 20px;
    margin-bottom: 16px;
  }
  .article-body {
    border-top: 1px solid var(--border);
    padding-top: 16px;
    margin-top: 14px;
    overflow-wrap: anywhere;
  }
  .article-body pre {
    background: #0b1220;
    padding: 12px;
    border-radius: 6px;
    overflow-x: auto;
  }
  .article-body code {
    background: #1e293b;
    padding: 2px 5px;
    border-radius: 4px;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  }
  .article-body pre code { background: transparent; padding: 0; }
  .article-body img { max-width: 100%; height: auto; }
  .comment {
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 12px;
    margin-bottom: 10px;
    background: #0b1220;
  }
  .section-head {
    color: var(--blue);
    font-weight: 700;
    margin: 14px 0 8px;
  }
  .error-bar {
    position: fixed;
    bottom: 0; left: 0; right: 0;
    background: #450a0a;
    color: #fca5a5;
    padding: 6px 14px;
    font-size: 13px;
    font-weight: 700;
  }
  .inline-form { display: inline; margin: 0; }
  select {
    background: #0b1220;
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 6px 8px;
  }
  input.token-inp {
    width: 100%;
    max-width: 480px;
    background: #0b1220;
    color: var(--text);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 8px 10px;
  }
</style>
</head>
<body>
  <div class="topbar">
    <div class="row">
      <div class="tabs">
        <a class="btn {{if eq .Tab "search"}}btn-tab-active{{end}}" href="/tab?name=search">検索結果</a>
        <a class="btn {{if eq .Tab "follows"}}btn-tab-active{{end}}" href="/tab?name=follows">フォロー</a>
        <a class="btn {{if eq .Tab "stocks"}}btn-tab-active{{end}}" href="/tab?name=stocks">ストック</a>
        <a class="btn {{if eq .Tab "settings"}}btn-tab-active{{end}}" href="/tab?name=settings">設定</a>
        <a class="btn btn-yellow" href="/trend">トレンド</a>
      </div>
      <div class="rate-box" style="color: {{.RateColor}};">
        <span>API(1h): {{.Used}}/{{.Limit}}</span>
        <div class="rate-bar"><div class="rate-fill" style="width: {{.Pct}}%; background: {{.RateColor}};"></div></div>
        {{if .ResetStr}}<span>{{.ResetStr}}</span>{{end}}
      </div>
      <span style="font-size:12px;color:var(--muted);">{{.PublicURL}}</span>
    </div>

    <div class="row">
      <form class="search-form" method="get" action="/search">
        <input type="hidden" name="mode" value="{{.Mode}}">
        <input type="hidden" name="page" value="1">
        <input type="text" name="q" value="{{.Query}}" placeholder="Search...">
        <button type="submit">検索</button>
      </form>
      <form class="inline-form" method="post" action="/follow">
        <input type="hidden" name="mode" value="{{.Mode}}">
        <input type="hidden" name="value" value="{{.Query}}">
        <button class="btn {{if .IsFollowed}}btn-purple{{end}}" type="submit">{{if .IsFollowed}}フォロー済{{else}}+ フォロー{{end}}</button>
      </form>
    </div>

    <div class="row">
      <span style="font-size:12px;color:var(--muted);">モード:</span>
      <a class="btn {{if eq .Mode "keyword"}}btn-mode-active{{end}}" href="/search?mode=keyword&q={{urlq .Query}}&page=1">キーワード</a>
      <a class="btn {{if eq .Mode "tag"}}btn-mode-active{{end}}" href="/search?mode=tag&q={{urlq .Query}}&page=1">タグ</a>
      <a class="btn {{if eq .Mode "user"}}btn-mode-active{{end}}" href="/search?mode=user&q={{urlq .Query}}&page=1">ユーザー</a>
      <span style="margin-left:8px;"></span>
      {{if gt .Page 1}}
        <a class="btn" href="/search?mode={{.Mode}}&q={{urlq .Query}}&page={{.PrevPage}}">◀ 前へ</a>
      {{else}}
        <span class="btn" style="opacity:0.4;">◀ 前へ</span>
      {{end}}
      <span style="font-size:13px;color:var(--muted);">P.{{.Page}}</span>
      {{if .HasNext}}
        <a class="btn" href="/search?mode={{.Mode}}&q={{urlq .Query}}&page={{.NextPage}}">次へ ▶</a>
      {{else}}
        <span class="btn" style="opacity:0.4;">次へ ▶</span>
      {{end}}
    </div>

    <div class="row">
      <span style="font-size:12px;color:var(--muted);">並び替え:</span>
      <a class="btn {{if eq .SortBy "relevance"}}btn-sort-active{{end}}" href="/sort?by=relevance">関連度順</a>
      <a class="btn {{if eq .SortBy "newest"}}btn-sort-active{{end}}" href="/sort?by=newest">新着順</a>
      <a class="btn {{if eq .SortBy "likes"}}btn-sort-active{{end}}" href="/sort?by=likes">いいね順</a>
      <a class="btn {{if eq .SortBy "stocks"}}btn-sort-active{{end}}" href="/sort?by=stocks">ストック順</a>
      <a class="btn {{if eq .SortBy "comments"}}btn-sort-active{{end}}" href="/sort?by=comments">コメント順</a>
    </div>

    {{if and (eq .Tab "search") .DateRange}}
      <div class="row daterange">表示中の{{.ResultsCount}}件: {{.DateRange}}</div>
    {{end}}
  </div>

  <div class="container">
    {{if .HasArticle}}
      <div class="card">
        <div class="row" style="margin-bottom:12px;">
          <a class="btn" href="/back">◀ 一覧に戻る</a>
          <form class="inline-form" method="post" action="/stock">
            <input type="hidden" name="id" value="{{.Article.ID}}">
            <button class="btn {{if index .StockedMap .Article.ID}}btn-yellow{{end}}" type="submit">{{if index .StockedMap .Article.ID}}★ ストック済{{else}}☆ ストック{{end}}</button>
          </form>
          {{if gt .Article.CommentsCount 0}}
            <a class="btn" href="/comments">コメント読込 ({{.Article.CommentsCount}}件)</a>
          {{end}}
          <a class="btn" href="{{.Article.URL}}" target="_blank" rel="noopener noreferrer">Qiitaで開く</a>
        </div>
        <h1 style="margin:0 0 8px;color:var(--blue);font-size:24px;">{{.Article.Title}}</h1>
        <div class="article-stat">@{{.Article.User.ID}} ・ 作成 {{.CreatedAt}} ・ 更新 {{.UpdatedAt}} ・ ♡ {{.Article.LikesCount}} ⇓{{.Article.StocksCount}} ↳{{.Article.CommentsCount}}</div>
        <div class="article-tags">{{range .Article.Tags}}#{{.Name}} {{end}}</div>
        <div class="row" style="margin-top:10px;">
          <form class="inline-form" method="post" action="/follow">
            <input type="hidden" name="mode" value="user">
            <input type="hidden" name="value" value="{{.Article.User.ID}}">
            <button class="btn" type="submit">+ @{{.Article.User.ID}} をフォロー</button>
          </form>
          {{range .Article.Tags}}
            <form class="inline-form" method="post" action="/follow">
              <input type="hidden" name="mode" value="tag">
              <input type="hidden" name="value" value="{{.Name}}">
              <button class="btn" type="submit">+ #{{.Name}}</button>
            </form>
          {{end}}
        </div>
        <div class="article-body">{{.BodyHTML}}</div>
      </div>

      {{if or .Comments .CommentErr}}
        <div class="card">
          <h2 style="margin:0 0 12px;font-size:18px;color:var(--blue);">コメント ({{.Article.CommentsCount}}件)</h2>
          {{if .CommentErr}}
            <div style="color:#fca5a5;">コメント取得エラー: {{.CommentErr}}</div>
          {{else}}
            {{range .Comments}}
              <div class="comment">
                <div style="font-size:12px;color:var(--muted);margin-bottom:6px;">@{{.UserID}} ・ {{.CreatedAt}}</div>
                <div>{{.BodyHTML}}</div>
              </div>
            {{end}}
          {{end}}
        </div>
      {{end}}

    {{else if eq .Tab "follows"}}
      <div class="section-head">── キーワード ({{len .KwFollows}}件) ──</div>
      {{if not .KwFollows}}<div style="color:var(--muted);font-size:13px;">（なし）</div>{{end}}
      {{range .KwFollows}}
        <div class="row">
          <a class="btn btn-green" href="/search?mode=keyword&q={{urlq .Value}}&page=1">{{.Value}}</a>
          <form class="inline-form" method="post" action="/unfollow">
            <input type="hidden" name="mode" value="keyword">
            <input type="hidden" name="value" value="{{.Value}}">
            <button class="btn btn-red" type="submit">解除</button>
          </form>
        </div>
      {{end}}

      <div class="section-head">── タグ ({{len .TagFollows}}件) ──</div>
      {{if not .TagFollows}}<div style="color:var(--muted);font-size:13px;">（なし）</div>{{end}}
      {{range .TagFollows}}
        <div class="row">
          <a class="btn btn-green" href="/search?mode=tag&q={{urlq .Value}}&page=1">{{.Value}}</a>
          <form class="inline-form" method="post" action="/unfollow">
            <input type="hidden" name="mode" value="tag">
            <input type="hidden" name="value" value="{{.Value}}">
            <button class="btn btn-red" type="submit">解除</button>
          </form>
        </div>
      {{end}}

      <div class="section-head">── ユーザー ({{len .UserFollows}}件) ──</div>
      {{if not .UserFollows}}<div style="color:var(--muted);font-size:13px;">（なし）</div>{{end}}
      {{range .UserFollows}}
        <div class="row">
          <a class="btn btn-green" href="/search?mode=user&q={{urlq .Value}}&page=1">{{.Value}}</a>
          <form class="inline-form" method="post" action="/unfollow">
            <input type="hidden" name="mode" value="user">
            <input type="hidden" name="value" value="{{.Value}}">
            <button class="btn btn-red" type="submit">解除</button>
          </form>
        </div>
      {{end}}

    {{else if eq .Tab "stocks"}}
      {{if not .Stocks}}
        <div style="color:var(--muted);">ストックした記事はありません。</div>
      {{else}}
        {{range .Stocks}}
          <div class="article-row">
            <div class="article-top">
              <a class="article-title" href="/open?id={{.Article.ID}}&src=stocks">{{.Article.Title}}</a>
              <form class="inline-form" method="post" action="/stock">
                <input type="hidden" name="id" value="{{.Article.ID}}">
                <button class="btn btn-red" type="submit">解除</button>
              </form>
            </div>
            <div class="article-stat">@{{.Article.User.ID}}  {{fmtDate .Article.CreatedAt}}  ♡ {{.Article.LikesCount}} ⇓{{.Article.StocksCount}} ↳{{.Article.CommentsCount}}</div>
            <div class="article-tags">{{range .Article.Tags}}#{{.Name}} {{end}}</div>
          </div>
        {{end}}
      {{end}}

    {{else if eq .Tab "settings"}}
      <div class="card">
        <h2 style="margin:0 0 8px;color:var(--blue);font-size:18px;">Qiita アクセストークン設定</h2>
        <div style="font-size:12px;color:var(--muted);margin-bottom:12px;">保存先: {{.ConfigPath}} （現在: {{if .HasToken}}設定済み{{else}}未設定{{end}}）</div>
        <form method="post" action="/token">
          <input class="token-inp" type="password" name="token" placeholder="Access Token">
          <div class="row" style="margin-top:10px;">
            <button class="btn btn-green" type="submit" name="action" value="save">トークンを保存</button>
            <button class="btn btn-red" type="submit" name="action" value="clear">トークンを削除</button>
          </div>
        </form>
        {{if .InfoMsg}}<div style="color:var(--tag);margin-top:8px;">{{.InfoMsg}}</div>{{end}}
      </div>

    {{else}}
      {{if not .Results}}
        <div style="color:var(--muted);padding:20px 0;">上の検索窓からキーワード・タグ・ユーザーで検索できます。TUIで検索・選択した記事もここに反映されます。</div>
      {{else}}
        {{range .Results}}
          <div class="article-row">
            <div class="article-top">
              <a class="article-title" href="/open?id={{.ID}}&src=search">{{.Title}}</a>
              <form class="inline-form" method="post" action="/stock">
                <input type="hidden" name="id" value="{{.ID}}">
                <button class="btn {{if index $.StockedMap .ID}}btn-yellow{{end}}" type="submit">{{if index $.StockedMap .ID}}★ ストック済{{else}}☆ ストック{{end}}</button>
              </form>
            </div>
            <div class="article-stat">@{{.User.ID}}  {{fmtDate .CreatedAt}}  ♡ {{.LikesCount}} ⇓{{.StocksCount}} ↳{{.CommentsCount}}</div>
            <div class="article-tags">{{range .Tags}}#{{.Name}} {{end}}</div>
          </div>
        {{end}}
      {{end}}
    {{end}}
  </div>

  {{if .ErrMsg}}
    <div class="error-bar">エラー: {{.ErrMsg}}</div>
  {{end}}
</body>
</html>
`))
