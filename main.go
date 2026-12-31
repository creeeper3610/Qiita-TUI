package main

import (
	"fmt"
	"net"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// detectLocalIP は同じLAN内の他デバイスから接続できるIPv4アドレスを自動検出します。
func detectLocalIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	fallback := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			// 192.168.x.x を最優先
			if len(ip) == 4 && ip[0] == 192 && ip[1] == 168 {
				return s
			}
			if fallback == "" {
				fallback = s
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

func main() {
	cfg, _ := LoadConfig()
	client := NewQiitaClient(cfg)
	localIP := detectLocalIP()
	port := "8080"
	serverURL := fmt.Sprintf("http://%s:%s/", localIP, port)

	server := NewViewServer("0.0.0.0:"+port, serverURL, cfg, client)
	if err := server.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "ローカルサーバー起動エラー: %v\n", err)
	}

	m := newModel(cfg, client, server, serverURL)
	p := tea.NewProgram(
		m,
		tea.WithAltScreen(),      // 代替スクリーンバッファー（既存のPowerShellスクロールバーを隠す）
		tea.WithMouseAllMotion(), // 左クリック・ダブルクリック・ホバー・ドラッグ・ホイール対応
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "起動エラー: %v\n", err)
		os.Exit(1)
	}
}
