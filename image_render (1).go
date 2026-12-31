package main

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

var (
	mdImgRe   = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)[^)]*\)`)
	htmlImgRe = regexp.MustCompile(`(?i)<img[^>]+src=["'](https?://[^"']+)["']`)
)

// extractImageURLs はMarkdown/HTML本文からユニークな画像URL（最大5件）を抽出します。
func extractImageURLs(markdownBody, htmlBody string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	for _, m := range mdImgRe.FindAllStringSubmatch(markdownBody, -1) {
		if len(m) > 1 {
			add(m[1])
		}
		if len(out) >= 5 {
			return out
		}
	}
	for _, m := range htmlImgRe.FindAllStringSubmatch(htmlBody, -1) {
		if len(m) > 1 {
			add(m[1])
		}
		if len(out) >= 5 {
			return out
		}
	}
	return out
}

// fetchAndRenderImageANSI はPNG/JPG/JPEG/GIF/SVGを取得し、ターミナル用の24bitハーフブロック文字列に変換します。
func fetchAndRenderImageANSI(rawURL string, maxCols int) ([]string, error) {
	if maxCols < 12 {
		maxCols = 12
	}
	if maxCols > 80 {
		maxCols = 80
	}

	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "qiita-tui/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	const maxBytes = 8 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, err
	}

	img, err := decodeAnyImage(data, resp.Header.Get("Content-Type"), rawURL, maxCols*2)
	if err != nil {
		return nil, err
	}
	return imageToHalfBlocks(img, maxCols), nil
}

func decodeAnyImage(data []byte, contentType, rawURL string, targetPxW int) (image.Image, error) {
	ct := strings.ToLower(contentType)
	lu := strings.ToLower(rawURL)

	isSVG := strings.Contains(ct, "svg") ||
		strings.HasSuffix(lu, ".svg") ||
		strings.Contains(lu, ".svg?") ||
		bytes.Contains(data[:minInt(len(data), 512)], []byte("<svg"))

	if isSVG {
		icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
		if err != nil {
			return nil, fmt.Errorf("SVG解析エラー: %w", err)
		}
		vw := icon.ViewBox.W
		vh := icon.ViewBox.H
		if vw <= 0 || vh <= 0 {
			vw, vh = 256, 256
		}
		dstW := targetPxW
		if dstW < 32 {
			dstW = 32
		}
		dstH := int(float64(dstW) * vh / vw)
		if dstH < 16 {
			dstH = 16
		}
		if dstH > dstW*2 {
			dstH = dstW * 2
		}
		icon.SetTarget(0, 0, float64(dstW), float64(dstH))
		rgba := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
		// 透明背景はダーク背景で下塗り
		for y := 0; y < dstH; y++ {
			for x := 0; x < dstW; x++ {
				off := rgba.PixOffset(x, y)
				rgba.Pix[off+0] = 0x0f
				rgba.Pix[off+1] = 0x17
				rgba.Pix[off+2] = 0x2a
				rgba.Pix[off+3] = 0xff
			}
		}
		scanner := rasterx.NewScannerGV(dstW, dstH, rgba, rgba.Bounds())
		dasher := rasterx.NewDasher(dstW, dstH, scanner)
		icon.Draw(dasher, 1)
		return rgba, nil
	}

	if strings.Contains(ct, "png") || strings.HasSuffix(lu, ".png") || bytes.HasPrefix(data, []byte("\x89PNG")) {
		return png.Decode(bytes.NewReader(data))
	}
	if strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") || strings.HasSuffix(lu, ".jpg") || strings.HasSuffix(lu, ".jpeg") || bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return jpeg.Decode(bytes.NewReader(data))
	}
	if strings.Contains(ct, "gif") || strings.HasSuffix(lu, ".gif") || bytes.HasPrefix(data, []byte("GIF8")) {
		return gif.Decode(bytes.NewReader(data))
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func blendOverDark(r, g, b, a uint32) (uint8, uint8, uint8) {
	if a == 0 {
		return 0x0f, 0x17, 0x2a
	}
	const bgR, bgG, bgB = 0x0f, 0x17, 0x2a
	alpha := float64(a) / 65535.0
	rr := uint8(float64(r>>8)*alpha + float64(bgR)*(1-alpha))
	gg := uint8(float64(g>>8)*alpha + float64(bgG)*(1-alpha))
	bb := uint8(float64(b>>8)*alpha + float64(bgB)*(1-alpha))
	return rr, gg, bb
}

// imageToHalfBlocks は画像を ▀ (上半ブロック) と24bit ANSIカラーでターミナル行に変換します。
func imageToHalfBlocks(img image.Image, maxCols int) []string {
	b := img.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	dstW := maxCols
	if dstW > srcW {
		dstW = srcW
	}
	if dstW < 8 {
		dstW = 8
	}
	dstH := int(float64(dstW) * float64(srcH) / float64(srcW))
	if dstH < 2 {
		dstH = 2
	}
	if dstH > 40 {
		dstH = 40
		dstW = int(float64(dstH) * float64(srcW) / float64(srcH))
		if dstW > maxCols {
			dstW = maxCols
		}
		if dstW < 4 {
			dstW = 4
		}
	}
	// 上下2ピクセルを1文字に詰めるため偶数高さに揃える
	if dstH%2 != 0 {
		dstH++
	}

	lines := make([]string, 0, dstH/2)
	for y := 0; y < dstH; y += 2 {
		var sb strings.Builder
		for x := 0; x < dstW; x++ {
			sx := b.Min.X + int(float64(x)*float64(srcW)/float64(dstW))
			sy1 := b.Min.Y + int(float64(y)*float64(srcH)/float64(dstH))
			sy2 := b.Min.Y + int(float64(y+1)*float64(srcH)/float64(dstH))
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			if sy1 >= b.Max.Y {
				sy1 = b.Max.Y - 1
			}
			if sy2 >= b.Max.Y {
				sy2 = b.Max.Y - 1
			}
			r1, g1, b1, a1 := img.At(sx, sy1).RGBA()
			r2, g2, b2, a2 := img.At(sx, sy2).RGBA()
			tr, tg, tb := blendOverDark(r1, g1, b1, a1)
			br, bg, bb := blendOverDark(r2, g2, b2, a2)
			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb))
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}
