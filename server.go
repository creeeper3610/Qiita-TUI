package main

import (
	"fmt"
	"html/template"
	"net/http"
	"sync"
	"time"
)

// ViewServer は選択された記事を http://127.0.0.1:8080/ で閲覧できるローカルサーバーです。
type ViewServer struct {
	addr       string
	mu         sync.RWMutex
	article    *Article
	comments   []Comment
	commentErr string
	articles   []Article
}

func NewViewServer(addr string) *ViewServer {
	return &ViewServer{addr: addr}
}

// SetArticle はローカルサーバーで表示する現在選択中の記事を更新します。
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

// SetSearchResults は検索結果リストを更新します（サーバー上で一覧も見えるように）。
func (s *ViewServer) SetSearchResults(articles []Article) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.articles = append([]Article(nil), articles...)
}

// Start はバックグラウンドでHTTPサーバーを起動します。
func (s *ViewServer) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)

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

func (s *ViewServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	article := s.article
	comments := append([]Comment(nil), s.comments...)
	commentErr := s.commentErr
	results := append([]Article(nil), s.articles...)
	s.mu.RUnlock()

	dateRange := FormatDateRange(results)

	data := struct {
		HasArticle bool
		Article    *Article
		BodyHTML   template.HTML
		Comments   []struct {
			UserID    string
			CreatedAt string
			BodyHTML  template.HTML
		}
		CommentErr string
		Results    []Article
		DateRange  string
		CreatedAt  string
		UpdatedAt  string
	}{
		HasArticle: article != nil,
		Article:    article,
		CommentErr: commentErr,
		Results:    results,
		DateRange:  dateRange,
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
		return t.In(jstZone).Format("2006/01/02")
	},
}).Parse(`<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{if .HasArticle}}{{.Article.Title}} - Qiita TUI{{else}}Qiita TUI ローカルビューア{{end}}</title>
<style>
  :root {
    --bg: #f6f8fa;
    --card: #ffffff;
    --text: #1f2328;
    --muted: #59636e;
    --border: #d0d7de;
    --accent: #55c500;
    --accent-dark: #3f9100;
    --code-bg: #f0f3f6;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "Hiragino Kaku Gothic ProN", "Yu Gothic UI", sans-serif;
    background: var(--bg);
    color: var(--text);
    line-height: 1.7;
  }
  .container {
    max-width: 960px;
    margin: 0 auto;
    padding: 24px 16px 64px;
  }
  .header-bar {
    background: var(--accent);
    color: #fff;
    padding: 12px 20px;
    font-weight: 700;
    font-size: 15px;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }
  .header-bar span.sub { font-weight: 400; font-size: 13px; opacity: 0.92; }
  .card {
    background: var(--card);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 28px;
    margin-bottom: 20px;
  }
  h1.title {
    margin: 0 0 12px;
    font-size: 26px;
    line-height: 1.35;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 18px;
    color: var(--muted);
    font-size: 13px;
    margin-bottom: 14px;
  }
  .stats {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 16px;
  }
  .stat-pill {
    background: #f0f3f6;
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 3px 12px;
    font-size: 13px;
    font-weight: 600;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 20px;
  }
  .tag {
    background: #eef7e6;
    color: var(--accent-dark);
    border: 1px solid #cce5b4;
    border-radius: 4px;
    padding: 2px 8px;
    font-size: 12px;
  }
  .article-body {
    border-top: 1px solid var(--border);
    padding-top: 20px;
    overflow-wrap: anywhere;
  }
  .article-body pre {
    background: #24292e;
    color: #f6f8fa;
    padding: 14px;
    border-radius: 6px;
    overflow-x: auto;
    font-size: 13px;
    line-height: 1.5;
  }
  .article-body code {
    background: var(--code-bg);
    padding: 2px 5px;
    border-radius: 4px;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 0.92em;
  }
  .article-body pre code {
    background: transparent;
    padding: 0;
  }
  .article-body img { max-width: 100%; height: auto; }
  .article-body table { border-collapse: collapse; width: 100%; margin: 12px 0; }
  .article-body th, .article-body td { border: 1px solid var(--border); padding: 6px 10px; }
  .article-body blockquote {
    border-left: 4px solid var(--border);
    margin: 12px 0;
    padding: 4px 14px;
    color: var(--muted);
  }
  h2.section-title {
    font-size: 18px;
    margin: 0 0 14px;
    padding-bottom: 8px;
    border-bottom: 2px solid var(--accent);
  }
  .comment {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 14px 16px;
    margin-bottom: 12px;
    background: #fcfcfd;
  }
  .comment-meta {
    font-size: 12px;
    color: var(--muted);
    margin-bottom: 8px;
  }
  .comment-body { font-size: 14px; overflow-wrap: anywhere; }
  .comment-body pre {
    background: #24292e;
    color: #f6f8fa;
    padding: 10px;
    border-radius: 6px;
    overflow-x: auto;
    font-size: 12px;
  }
  .list-item {
    padding: 12px 0;
    border-bottom: 1px solid var(--border);
  }
  .list-item:last-child { border-bottom: none; }
  .list-title { font-weight: 700; margin-bottom: 4px; }
  .list-meta { font-size: 12px; color: var(--muted); display: flex; flex-wrap: wrap; gap: 10px; }
  .empty { color: var(--muted); text-align: center; padding: 40px 10px; }
  a { color: #0969da; }
</style>
</head>
<body>
  <div class="header-bar">
    <span>Qiita TUI ローカルビューア</span>
    <span class="sub">{{if .DateRange}}表示中: {{len .Results}}件 ({{.DateRange}}){{else}}TUIで記事を左クリックするとここに表示されます{{end}}</span>
  </div>
  <div class="container">
    {{if .HasArticle}}
      <div class="card">
        <h1 class="title">{{.Article.Title}}</h1>
        <div class="meta">
          <span>投稿者: <strong>@{{.Article.User.ID}}</strong></span>
          <span>作成: {{.CreatedAt}}</span>
          <span>更新: {{.UpdatedAt}}</span>
          <span><a href="{{.Article.URL}}" target="_blank" rel="noopener noreferrer">Qiitaで開く</a></span>
        </div>
        <div class="stats">
          <span class="stat-pill">♡ {{.Article.LikesCount}}</span>
          <span class="stat-pill">⭳{{.Article.StocksCount}}</span>
          <span class="stat-pill">↳{{.Article.CommentsCount}}</span>
        </div>
        <div class="tags">
          {{range .Article.Tags}}<span class="tag">#{{.Name}}</span>{{end}}
        </div>
        <div class="article-body">
          {{.BodyHTML}}
        </div>
      </div>

      <div class="card">
        <h2 class="section-title">コメント ({{.Article.CommentsCount}}件)</h2>
        {{if .CommentErr}}
          <p style="color:#cf222e;">コメント取得エラー: {{.CommentErr}}</p>
        {{else if .Comments}}
          {{range .Comments}}
            <div class="comment">
              <div class="comment-meta"><strong>@{{.UserID}}</strong> ・ {{.CreatedAt}}</div>
              <div class="comment-body">{{.BodyHTML}}</div>
            </div>
          {{end}}
        {{else}}
          <p style="color:var(--muted);">コメントはありません。</p>
        {{end}}
      </div>
    {{else}}
      <div class="card empty">
        <h2>記事が選択されていません</h2>
        <p>TUI上で記事を<strong>左クリック</strong>し、このページを再読み込み（F5）してください。</p>
      </div>
    {{end}}

    {{if .Results}}
      <div class="card">
        <h2 class="section-title">検索結果一覧 ({{len .Results}}件){{if .DateRange}} — {{.DateRange}}{{end}}</h2>
        {{range .Results}}
          <div class="list-item">
            <div class="list-title"><a href="{{.URL}}" target="_blank" rel="noopener noreferrer">{{.Title}}</a></div>
            <div class="list-meta">
              <span>@{{.User.ID}}</span>
              <span>{{fmtDate .CreatedAt}}</span>
              <span>♡ {{.LikesCount}}</span>
              <span>⭳{{.StocksCount}}</span>
              <span>↳{{.CommentsCount}}</span>
              <span>{{range .Tags}}#{{.Name}} {{end}}</span>
            </div>
          </div>
        {{end}}
      </div>
    {{end}}
  </div>
</body>
</html>
`))
