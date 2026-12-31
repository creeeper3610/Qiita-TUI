package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const qiitaAPIBase = "https://qiita.com/api/v2"

// Tag はQiita記事のタグです。
type Tag struct {
	Name string `json:"name"`
}

// User はQiitaユーザー情報です。
type User struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ProfileImageURL string `json:"profile_image_url"`
}

// Article はQiita記事のデータモデルです。
type Article struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	URL           string    `json:"url"`
	Body          string    `json:"body"`
	RenderedBody  string    `json:"rendered_body"`
	LikesCount    int       `json:"likes_count"`
	StocksCount   int       `json:"stocks_count"`
	CommentsCount int       `json:"comments_count"`
	Tags          []Tag     `json:"tags"`
	User          User      `json:"user"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Comment はQiita記事のコメントです。
type Comment struct {
	ID           string    `json:"id"`
	Body         string    `json:"body"`
	RenderedBody string    `json:"rendered_body"`
	User         User      `json:"user"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// QiitaClient はQiita API v2のクライアントです。
type QiitaClient struct {
	httpClient *http.Client
	cfg        *AppConfig
}

func NewQiitaClient(cfg *AppConfig) *QiitaClient {
	return &QiitaClient{
		httpClient: &http.Client{Timeout: 20 * time.Second},
		cfg:        cfg,
	}
}

func buildQuery(mode SearchMode, raw string) string {
	q := strings.TrimSpace(raw)
	if q == "" {
		return ""
	}
	switch mode {
	case ModeTag:
		parts := strings.Fields(q)
		for i, p := range parts {
			if !strings.HasPrefix(p, "tag:") {
				parts[i] = "tag:" + p
			}
		}
		return strings.Join(parts, " ")
	case ModeUser:
		if strings.HasPrefix(q, "user:") {
			return q
		}
		return "user:" + strings.TrimPrefix(q, "@")
	default:
		return q
	}
}

func (c *QiitaClient) doGet(endpoint string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if tok := strings.TrimSpace(c.cfg.GetToken()); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	limit, errL := strconv.Atoi(resp.Header.Get("Rate-Limit"))
	rem, errR := strconv.Atoi(resp.Header.Get("Rate-Remaining"))
	resetUnix, _ := strconv.ParseInt(resp.Header.Get("Rate-Reset"), 10, 64)
	hasHeader := errL == nil && errR == nil
	c.cfg.RecordRequest(limit, rem, resetUnix, hasHeader)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200] + "..."
		}
		return nil, fmt.Errorf("Qiita APIエラー (%d): %s", resp.StatusCode, msg)
	}
	return body, nil
}

// SearchItems はQiita記事を最大100件取得します。
func (c *QiitaClient) SearchItems(mode SearchMode, query string, page int) ([]Article, error) {
	if page < 1 {
		page = 1
	}
	if page > 100 {
		page = 100
	}
	u, err := url.Parse(qiitaAPIBase + "/items")
	if err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(page))
	params.Set("per_page", "100")
	built := buildQuery(mode, query)
	if built != "" {
		params.Set("query", built)
	}
	u.RawQuery = params.Encode()

	data, err := c.doGet(u.String())
	if err != nil {
		return nil, err
	}

	var articles []Article
	if err := json.Unmarshal(data, &articles); err != nil {
		return nil, fmt.Errorf("レスポンス解析エラー: %w", err)
	}
	return articles, nil
}

// FetchTrend は直近7日間の人気記事（いいね数順）をトレンドとして取得します。
func (c *QiitaClient) FetchTrend(page int) ([]Article, error) {
	if page < 1 {
		page = 1
	}
	if page > 100 {
		page = 100
	}
	jst := time.FixedZone("JST", 9*3600)
	since := time.Now().In(jst).AddDate(0, 0, -7).Format("2006-01-02")
	u, err := url.Parse(qiitaAPIBase + "/items")
	if err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("page", strconv.Itoa(page))
	params.Set("per_page", "100")
	params.Set("query", "created:>="+since)
	u.RawQuery = params.Encode()

	data, err := c.doGet(u.String())
	if err != nil {
		return nil, err
	}
	var articles []Article
	if err := json.Unmarshal(data, &articles); err != nil {
		return nil, fmt.Errorf("トレンド解析エラー: %w", err)
	}
	sort.SliceStable(articles, func(i, j int) bool {
		if articles[i].LikesCount != articles[j].LikesCount {
			return articles[i].LikesCount > articles[j].LikesCount
		}
		return articles[i].CreatedAt.After(articles[j].CreatedAt)
	})
	return articles, nil
}

// FetchComments は記事IDに紐づくコメント一覧を取得します。
func (c *QiitaClient) FetchComments(itemID string) ([]Comment, error) {
	if itemID == "" {
		return nil, nil
	}
	endpoint := fmt.Sprintf("%s/items/%s/comments?per_page=100", qiitaAPIBase, url.PathEscape(itemID))
	data, err := c.doGet(endpoint)
	if err != nil {
		return nil, err
	}
	var comments []Comment
	if err := json.Unmarshal(data, &comments); err != nil {
		return nil, fmt.Errorf("コメント解析エラー: %w", err)
	}
	return comments, nil
}

// FormatDateRange は記事一覧の作成日を新しい順（最新 〜 最古）で返します。
func FormatDateRange(articles []Article) string {
	if len(articles) == 0 {
		return ""
	}
	minT := articles[0].CreatedAt
	maxT := articles[0].CreatedAt
	for _, a := range articles[1:] {
		if a.CreatedAt.IsZero() {
			continue
		}
		if minT.IsZero() || a.CreatedAt.Before(minT) {
			minT = a.CreatedAt
		}
		if maxT.IsZero() || a.CreatedAt.After(maxT) {
			maxT = a.CreatedAt
		}
	}
	if minT.IsZero() || maxT.IsZero() {
		return ""
	}
	jst := time.FixedZone("JST", 9*3600)
	return fmt.Sprintf("%s 〜 %s", maxT.In(jst).Format("2006年01月02日"), minT.In(jst).Format("2006年01月02日"))
}

// relevanceScore は検索キーワードが記事（本文・タイトル・タグ）に合計何回含まれているかを返します。
// 大文字・小文字は区別せず、本文・タイトル・タグの出現回数を単純合算するため、
// タグに該当語がなくても本文に多く書かれていれば上位に来ます。
func relevanceScore(a Article, query string) int {
	raw := strings.TrimSpace(query)
	if raw == "" {
		return 0
	}
	var terms []string
	for _, p := range strings.Fields(raw) {
		p = strings.TrimPrefix(p, "tag:")
		p = strings.TrimPrefix(p, "user:")
		p = strings.TrimPrefix(p, "@")
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			terms = append(terms, p)
		}
	}
	if len(terms) == 0 {
		return 0
	}

	titleLow := strings.ToLower(a.Title)
	bodyLow := strings.ToLower(a.Body)
	var tagLows []string
	for _, t := range a.Tags {
		tagLows = append(tagLows, strings.ToLower(t.Name))
	}

	score := 0
	for _, term := range terms {
		score += strings.Count(bodyLow, term)
		score += strings.Count(titleLow, term)
		for _, tg := range tagLows {
			score += strings.Count(tg, term)
		}
	}
	return score
}
