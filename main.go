package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	cfg, _ := LoadConfig()
	client := NewQiitaClient(cfg)
	server := NewViewServer("127.0.0.1:8080")
	if err := server.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "ローカルサーバー起動エラー: %v\n", err)
	}

	m := newModel(cfg, client, server)
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),      // 代替スクリーンバッファー（既存のPowerShellスクロールバーを隠す）
		tea.WithMouseAllMotion(), // 左クリック・ホバー・ドラッグ・ホイール対応
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "起動エラー: %v\n", err)
		os.Exit(1)
	}
}
