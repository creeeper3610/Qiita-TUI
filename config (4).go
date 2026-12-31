package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// SearchMode は検索対象の種類を表します。
type SearchMode string

const (
	ModeKeyword SearchMode = "keyword"
	ModeTag     SearchMode = "tag"
	ModeUser    SearchMode = "user"
)

// FollowItem はフォローしているキーワード・タグ・ユーザーです。
type FollowItem struct {
	Mode      SearchMode `json:"mode"`
	Value     string     `json:"value"`
	CreatedAt time.Time  `json:"created_at"`
}

// StockItem はローカルに保存されたストック記事です。
type StockItem struct {
	Article   Article   `json:"article"`
	StockedAt time.Time `json:"stocked_at"`
}

// RateInfo はAPIレート制限と1時間あたりの利用履歴です。
type RateInfo struct {
	Timestamps []time.Time `json:"timestamps"`
	Limit      int         `json:"limit"`
	Remaining  int         `json:"remaining"`
	ResetUnix  int64       `json:"reset_unix"`
	HasHeader  bool        `json:"has_header"`
}

// AppConfig は設定ファイルに永続化される全データです。
type AppConfig struct {
	Token   string       `json:"token"`
	Follows []FollowItem `json:"follows"`
	Stocks  []StockItem  `json:"stocks"`
	Rate    RateInfo     `json:"rate"`

	mu   sync.Mutex
	path string
}

func defaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".qiita-tui")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// LoadConfig は設定ファイルを読み込みます。存在しない場合は初期値を返します。
func LoadConfig() (*AppConfig, error) {
	p, err := defaultConfigPath()
	if err != nil {
		return &AppConfig{
			Rate: RateInfo{Limit: 60, Remaining: 60},
		}, err
	}

	cfg := &AppConfig{
		path: p,
		Rate: RateInfo{Limit: 60, Remaining: 60},
	}

	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			if env := os.Getenv("QIITA_TOKEN"); env != "" {
				cfg.Token = env
				cfg.Rate.Limit = 1000
				cfg.Rate.Remaining = 1000
			}
			return cfg, nil
		}
		return cfg, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return &AppConfig{
			path: p,
			Rate: RateInfo{Limit: 60, Remaining: 60},
		}, err
	}

	if cfg.Token == "" {
		if env := os.Getenv("QIITA_TOKEN"); env != "" {
			cfg.Token = env
		}
	}
	cfg.pruneRateLocked(time.Now())
	if cfg.Rate.Limit <= 0 {
		if cfg.Token != "" {
			cfg.Rate.Limit = 1000
		} else {
			cfg.Rate.Limit = 60
		}
	}
	return cfg, nil
}

// Save は設定ファイルを保存します。
func (c *AppConfig) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.saveLocked()
}

func (c *AppConfig) saveLocked() error {
	if c.path == "" {
		p, err := defaultConfigPath()
		if err != nil {
			return err
		}
		c.path = p
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, data, 0o600)
}

func (c *AppConfig) ConfigPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.path
}

func (c *AppConfig) pruneRateLocked(now time.Time) {
	cutoff := now.Add(-1 * time.Hour)
	kept := make([]time.Time, 0, len(c.Rate.Timestamps))
	for _, ts := range c.Rate.Timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	c.Rate.Timestamps = kept
}

// RecordRequest はAPIリクエスト1回分とレスポンスヘッダー情報を記録・保存します。
func (c *AppConfig) RecordRequest(limit, remaining int, resetUnix int64, hasHeader bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pruneRateLocked(now)
	c.Rate.Timestamps = append(c.Rate.Timestamps, now)

	if hasHeader {
		if limit > 0 {
			c.Rate.Limit = limit
		}
		c.Rate.Remaining = remaining
		c.Rate.ResetUnix = resetUnix
		c.Rate.HasHeader = true
	} else {
		if c.Token != "" {
			c.Rate.Limit = 1000
		} else {
			c.Rate.Limit = 60
		}
	}
	_ = c.saveLocked()
}

// UsageSnapshot は直近1時間の使用回数・上限・リセット時刻を返します。
func (c *AppConfig) UsageSnapshot() (used int, limit int, resetAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.pruneRateLocked(now)

	if c.Rate.Limit > 0 {
		limit = c.Rate.Limit
	} else if c.Token != "" {
		limit = 1000
	} else {
		limit = 60
	}

	used = len(c.Rate.Timestamps)
	if c.Rate.HasHeader && c.Rate.ResetUnix > 0 {
		r := time.Unix(c.Rate.ResetUnix, 0)
		if r.After(now) {
			resetAt = r
			headerUsed := limit - c.Rate.Remaining
			if headerUsed > used {
				used = headerUsed
			}
		}
	}
	if used < 0 {
		used = 0
	}
	if used > limit {
		used = limit
	}
	return used, limit, resetAt
}

// SetToken はアクセストークンを保存します。
func (c *AppConfig) SetToken(token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Token = token
	if token != "" {
		if !c.Rate.HasHeader || c.Rate.Limit <= 60 {
			c.Rate.Limit = 1000
			c.Rate.Remaining = 1000
		}
	} else {
		if !c.Rate.HasHeader || c.Rate.Limit > 60 {
			c.Rate.Limit = 60
			c.Rate.Remaining = 60
		}
	}
	return c.saveLocked()
}

// GetToken は現在のアクセストークンを返します。
func (c *AppConfig) GetToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Token
}

// IsFollowed は指定したモードと値がフォロー済みか返します。
func (c *AppConfig) IsFollowed(mode SearchMode, value string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.Follows {
		if f.Mode == mode && f.Value == value {
			return true
		}
	}
	return false
}

// ToggleFollow はフォローの追加/解除を切り替えて保存します。
func (c *AppConfig) ToggleFollow(mode SearchMode, value string) (added bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, f := range c.Follows {
		if f.Mode == mode && f.Value == value {
			c.Follows = append(c.Follows[:i], c.Follows[i+1:]...)
			return false, c.saveLocked()
		}
	}
	c.Follows = append([]FollowItem{{
		Mode:      mode,
		Value:     value,
		CreatedAt: time.Now(),
	}}, c.Follows...)
	return true, c.saveLocked()
}

// RemoveFollow はフォローを削除して保存します。
func (c *AppConfig) RemoveFollow(mode SearchMode, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, f := range c.Follows {
		if f.Mode == mode && f.Value == value {
			c.Follows = append(c.Follows[:i], c.Follows[i+1:]...)
			return c.saveLocked()
		}
	}
	return nil
}

// GetFollows はフォロー一覧のコピーを返します。
func (c *AppConfig) GetFollows() []FollowItem {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]FollowItem, len(c.Follows))
	copy(out, c.Follows)
	return out
}

// IsStocked は指定した記事IDがストック済みか返します。
func (c *AppConfig) IsStocked(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.Stocks {
		if s.Article.ID == id {
			return true
		}
	}
	return false
}

// ToggleStock は記事のストック追加/解除を切り替えて保存します。
func (c *AppConfig) ToggleStock(a Article) (added bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, s := range c.Stocks {
		if s.Article.ID == a.ID {
			c.Stocks = append(c.Stocks[:i], c.Stocks[i+1:]...)
			return false, c.saveLocked()
		}
	}
	c.Stocks = append([]StockItem{{
		Article:   a,
		StockedAt: time.Now(),
	}}, c.Stocks...)
	return true, c.saveLocked()
}

// GetStocks はストック一覧のコピーを返します。
func (c *AppConfig) GetStocks() []StockItem {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]StockItem, len(c.Stocks))
	copy(out, c.Stocks)
	return out
}
