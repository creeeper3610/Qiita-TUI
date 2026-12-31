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

	_ "github.com/KarpelesLab/goavif"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

var (
	mdImgRe   = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)[^)]*\)`)
	htmlImgRe = regexp.MustCompile(`(?i)<img[^>]+src=["'](https?://[^"']+)["']`)
)

// extractImageURLs はMarkdown/HTML本文からユニークな画像URL（最大6件）を抽出します。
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
		if len(out) >= 6 {
			return out
		}
	}
	for _, m := range htmlImgRe.FindAllStringSubmatch(htmlBody, -1) {
		if len(m) > 1 {
			add(m[1])
		}
		if len(out) >= 6 {
			return out
		}
	}
	return out
}

// fetchAndRenderImageANSI は AVIF / BMP / GIF / JPEG / PNG / TIFF / WebP / SVG を取得し、
// エリア平均縮小した高解像度24bitカラーハーフブロック（▀）文字列に変換します。
func fetchAndRenderImageANSI(rawURL string, maxCols int) ([]string, error) {
	if maxCols < 16 {
		maxCols = 16
	}
	if maxCols > 140 {
		maxCols = 140
	}

	client := &http.Client{Timeout: 10 * time.Second}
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

	const maxBytes = 12 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, err
	}

	img, err := decodeAnyImage(data, resp.Header.Get("Content-Type"), rawURL, maxCols*2)
	if err != nil {
		return nil, err
	}
	return imageToHalfBlocksHD(img, maxCols), nil
}

func decodeAnyImage(data []byte, contentType, rawURL string, targetPxW int) (image.Image, error) {
	ct := strings.ToLower(contentType)
	lu := strings.ToLower(rawURL)

	// SVG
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
		if dstW < 64 {
			dstW = 64
		}
		dstH := int(float64(dstW) * vh / vw)
		if dstH < 32 {
			dstH = 32
		}
		if dstH > dstW*2 {
			dstH = dstW * 2
		}
		icon.SetTarget(0, 0, float64(dstW), float64(dstH))
		rgba := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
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

	// WebP
	if strings.Contains(ct, "webp") || strings.HasSuffix(lu, ".webp") || strings.Contains(lu, ".webp?") ||
		(len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))) {
		return webp.Decode(bytes.NewReader(data))
	}

	// PNG
	if strings.Contains(ct, "png") || strings.HasSuffix(lu, ".png") || bytes.HasPrefix(data, []byte("\x89PNG")) {
		return png.Decode(bytes.NewReader(data))
	}

	// JPEG
	if strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") ||
		strings.HasSuffix(lu, ".jpg") || strings.HasSuffix(lu, ".jpeg") ||
		bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return jpeg.Decode(bytes.NewReader(data))
	}

	// GIF
	if strings.Contains(ct, "gif") || strings.HasSuffix(lu, ".gif") || bytes.HasPrefix(data, []byte("GIF8")) {
		return gif.Decode(bytes.NewReader(data))
	}

	// BMP
	if strings.Contains(ct, "bmp") || strings.HasSuffix(lu, ".bmp") || bytes.HasPrefix(data, []byte("BM")) {
		return bmp.Decode(bytes.NewReader(data))
	}

	// TIFF
	if strings.Contains(ct, "tiff") || strings.Contains(ct, "tif") ||
		strings.HasSuffix(lu, ".tiff") || strings.HasSuffix(lu, ".tif") ||
		bytes.HasPrefix(data, []byte("II*\x00")) || bytes.HasPrefix(data, []byte("MM\x00*")) {
		return tiff.Decode(bytes.NewReader(data))
	}

	// AVIF を含む登録済みフォーマットすべて（goavif が image.Decode に自動登録済み）
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func blendOverDark(r, g, b, a uint32) (float64, float64, float64) {
	const bgR, bgG, bgB = 15.0, 23.0, 42.0 // #0f172a
	if a == 0 {
		return bgR, bgG, bgB
	}
	alpha := float64(a) / 65535.0
	rr := float64(r>>8)*alpha + bgR*(1-alpha)
	gg := float64(g>>8)*alpha + bgG*(1-alpha)
	bb := float64(b>>8)*alpha + bgB*(1-alpha)
	return rr, gg, bb
}

// sampleAreaAverage は元画像の矩形領域を平均して滑らかに縮小します（高解像度・アンチエイリアス）。
func sampleAreaAverage(img image.Image, x0, y0, x1, y1 int) (uint8, uint8, uint8) {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}

	// 巨大画像での高速化のため最大4x4サンプル
	stepX := 1
	stepY := 1
	if x1-x0 > 4 {
		stepX = (x1 - x0) / 4
	}
	if y1-y0 > 4 {
		stepY = (y1 - y0) / 4
	}

	var sumR, sumG, sumB float64
	var cnt float64
	for y := y0; y < y1; y += stepY {
		for x := x0; x < x1; x += stepX {
			r, g, bl, a := img.At(x, y).RGBA()
			rr, gg, bb := blendOverDark(r, g, bl, a)
			sumR += rr
			sumG += gg
			sumB += bb
			cnt++
		}
	}
	if cnt == 0 {
		return 15, 23, 42
	}
	return uint8(sumR / cnt), uint8(sumG / cnt), uint8(sumB / cnt)
}

// imageToHalfBlocksHD は高解像度・エリア平均縮小された画像を24bitカラーハーフブロック（▀）に変換します。
func imageToHalfBlocksHD(img image.Image, maxCols int) []string {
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
	if dstH < 4 {
		dstH = 4
	}
	// 高解像度化: 最大96ピクセル高（＝48文字行）まで許容
	if dstH > 96 {
		dstH = 96
		dstW = int(float64(dstH) * float64(srcW) / float64(srcH))
		if dstW > maxCols {
			dstW = maxCols
		}
		if dstW < 8 {
			dstW = 8
		}
	}
	if dstH%2 != 0 {
		dstH++
	}

	lines := make([]string, 0, dstH/2)
	for y := 0; y < dstH; y += 2 {
		sy0 := b.Min.Y + y*srcH/dstH
		sy1 := b.Min.Y + (y+1)*srcH/dstH
		sy2 := b.Min.Y + (y+2)*srcH/dstH
		var sb strings.Builder
		for x := 0; x < dstW; x++ {
			sx0 := b.Min.X + x*srcW/dstW
			sx1 := b.Min.X + (x+1)*srcW/dstW
			tr, tg, tb := sampleAreaAverage(img, sx0, sy0, sx1, sy1)
			br, bg, bb := sampleAreaAverage(img, sx0, sy1, sx1, sy2)
			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb))
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}
