package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	_ "github.com/KarpelesLab/goavif"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

type imgProtocol int

const (
	protoHalfBlock imgProtocol = iota
	protoKitty
	protoITerm2
)

func (p imgProtocol) String() string {
	switch p {
	case protoKitty:
		return "Kitty Graphics Protocol"
	case protoITerm2:
		return "iTerm2 Inline Images (OSC 1337)"
	default:
		return "Half-Block Truecolor (最適化)"
	}
}

// detectImgProtocol は環境変数から最適な画像描画プロトコルを自動判定します。
// QIITA_TUI_IMG_PROTO=kitty|iterm2|halfblock で明示指定も可能です。
func detectImgProtocol() imgProtocol {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("QIITA_TUI_IMG_PROTO"))) {
	case "kitty":
		return protoKitty
	case "iterm2", "iterm", "wezterm":
		return protoITerm2
	case "halfblock", "half", "ansi":
		return protoHalfBlock
	}

	term := strings.ToLower(os.Getenv("TERM"))
	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))

	if os.Getenv("KITTY_WINDOW_ID") != "" ||
		os.Getenv("GHOSTTY_RESOURCES_DIR") != "" ||
		strings.Contains(term, "kitty") ||
		strings.Contains(term, "ghostty") ||
		termProg == "ghostty" {
		return protoKitty
	}

	if termProg == "iterm.app" ||
		termProg == "wezterm" ||
		termProg == "mintty" ||
		os.Getenv("ITERM_SESSION_ID") != "" ||
		os.Getenv("WEZTERM_EXECUTABLE") != "" {
		return protoITerm2
	}

	return protoHalfBlock
}

var (
	mdImgRe   = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)[^)]*\)`)
	htmlImgRe = regexp.MustCompile(`(?i)<img[^>]+src=["'](https?://[^"']+)["']`)

	nextKittyImgID uint32 = 100
)

// renderedImage はプロトコル描画・ハーフブロック描画の両方を保持するキャッシュ要素です。
type renderedImage struct {
	proto      imgProtocol
	kittyID    uint32
	cols       int
	rows       int
	pngB64     string
	halfBlocks []string
	// Kitty で既に端末メモリに転送済みか
	transmitted bool
}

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

// fetchAndPrepareImage は AVIF / BMP / GIF / JPEG / PNG / TIFF / WebP / SVG を取得し、
// 指定プロトコル向けに高解像度・軽量データへ変換します。
func fetchAndPrepareImage(rawURL string, maxCols int, proto imgProtocol) (*renderedImage, error) {
	if maxCols < 16 {
		maxCols = 16
	}
	if maxCols > 140 {
		maxCols = 140
	}

	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; qiita-tui/1.0)")
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/jpeg,image/gif,image/svg+xml,image/*,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	const maxBytes = 15 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("空のレスポンス")
	}

	ct := resp.Header.Get("Content-Type")
	img, err := decodeAnyImage(data, ct, rawURL, maxCols*8)
	if err != nil {
		return nil, err
	}

	b := img.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("無効な画像サイズ (%dx%d)", srcW, srcH)
	}

	// 表示セルサイズの算出（ターミナルの文字セル縦横比 約 1:2 を考慮）
	cols := maxCols
	if cols > 100 {
		cols = 100
	}
	rows := int(float64(cols) * float64(srcH) / float64(srcW) * 0.5)
	if rows < 3 {
		rows = 3
	}
	if rows > 36 {
		rows = 36
		cols = int(float64(rows) * 2.0 * float64(srcW) / float64(srcH))
		if cols > maxCols {
			cols = maxCols
		}
		if cols < 8 {
			cols = 8
		}
	}

	ri := &renderedImage{
		proto: proto,
		cols:  cols,
		rows:  rows,
	}

	if proto == protoKitty || proto == protoITerm2 {
		// プロトコル描画用に最大幅 960px に滑らかにリサイズしてからPNG圧縮（軽量＋高精細）
		targetW := cols * 10
		if targetW > 960 {
			targetW = 960
		}
		if targetW > srcW {
			targetW = srcW
		}
		if targetW < 64 {
			targetW = srcW
		}
		scaled := resizeImageArea(img, targetW)
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := enc.Encode(&buf, scaled); err != nil {
			return nil, fmt.Errorf("PNG変換エラー: %w", err)
		}
		ri.pngB64 = base64.StdEncoding.EncodeToString(buf.Bytes())
		if proto == protoKitty {
			ri.kittyID = atomic.AddUint32(&nextKittyImgID, 1)
		}
		return ri, nil
	}

	// フォールバック: RLE最適化済みハーフブロック24bitカラー描画
	ri.halfBlocks = imageToHalfBlocksRLE(img, maxCols)
	ri.rows = len(ri.halfBlocks)
	return ri, nil
}

// buildKittyTransmitCmd は Kitty Graphics Protocol で画像を端末メモリへ1回だけ転送するコマンドを返します。
func (ri *renderedImage) buildKittyTransmitCmd() string {
	if ri.proto != protoKitty || ri.pngB64 == "" {
		return ""
	}
	const chunkSize = 4096
	var sb strings.Builder
	b64 := ri.pngB64
	total := len(b64)
	for i := 0; i < total; i += chunkSize {
		end := i + chunkSize
		more := 1
		if end >= total {
			end = total
			more = 0
		}
		if i == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=t,f=100,i=%d,q=2,m=%d;%s\x1b\\", ri.kittyID, more, b64[i:end])
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, b64[i:end])
		}
	}
	return sb.String()
}

// buildKittyPlaceCmd は転送済み画像をセル座標 (row, col: 1-indexed) に配置します。
func (ri *renderedImage) buildKittyPlaceCmd(row, col int) string {
	return fmt.Sprintf("\x1b[%d;%dH\x1b_Ga=p,i=%d,p=1,c=%d,r=%d,q=2\x1b\\", row, col, ri.kittyID, ri.cols, ri.rows)
}

// buildITerm2PlaceCmd は iTerm2 / WezTerm / mintty 向けに画像を配置します。
func (ri *renderedImage) buildITerm2PlaceCmd(row, col int) string {
	return fmt.Sprintf("\x1b[%d;%dH\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1:%s\x07",
		row, col, ri.cols, ri.rows, ri.pngB64)
}

// isAnimatedWebP は WebP データがアニメーション（ANIM/ANMF チャンク）を含むか判定します。
func isAnimatedWebP(data []byte) bool {
	if len(data) < 16 || !bytes.Equal(data[0:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WEBP")) {
		return false
	}
	head := data[:minInt(len(data), 1024)]
	return bytes.Contains(head, []byte("ANIM")) || bytes.Contains(head, []byte("ANMF"))
}

// decodeAnyImage は Content-Type / URL拡張子 / マジックバイトで最適デコーダを選び、
// 失敗した場合は他の全デコーダを順にフォールバック試行します。
func decodeAnyImage(data []byte, contentType, rawURL string, targetPxW int) (image.Image, error) {
	ct := strings.ToLower(contentType)
	lu := strings.ToLower(rawURL)

	// HTMLエラーページ判定
	prefix := bytes.TrimSpace(data[:minInt(len(data), 256)])
	if bytes.HasPrefix(bytes.ToLower(prefix), []byte("<!doctype html")) ||
		bytes.HasPrefix(bytes.ToLower(prefix), []byte("<html")) {
		return nil, fmt.Errorf("画像ではなくHTMLが返されました (%s)", ct)
	}

	// SVG
	isSVG := strings.Contains(ct, "svg") ||
		strings.HasSuffix(lu, ".svg") ||
		strings.Contains(lu, ".svg?") ||
		bytes.Contains(data[:minInt(len(data), 512)], []byte("<svg"))
	if isSVG {
		if img, err := decodeSVG(data, targetPxW); err == nil {
			return img, nil
		}
	}

	// 優先順デコーダリスト（マジックバイト・ヘッダ・URLから先に試す）
	type namedDecoder struct {
		name string
		fn   func([]byte) (image.Image, error)
	}
	decoders := []namedDecoder{
		{"webp", func(b []byte) (image.Image, error) { return webp.Decode(bytes.NewReader(b)) }},
		{"png", func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }},
		{"jpeg", func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }},
		{"gif", func(b []byte) (image.Image, error) { return gif.Decode(bytes.NewReader(b)) }},
		{"bmp", func(b []byte) (image.Image, error) { return bmp.Decode(bytes.NewReader(b)) }},
		{"tiff", func(b []byte) (image.Image, error) { return tiff.Decode(bytes.NewReader(b)) }},
		{"auto(avif等)", func(b []byte) (image.Image, error) {
			img, _, err := image.Decode(bytes.NewReader(b))
			return img, err
		}},
	}

	// 最初に試すべき候補を先頭へ移動
	preferred := ""
	switch {
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		preferred = "webp"
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		preferred = "png"
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		preferred = "jpeg"
	case bytes.HasPrefix(data, []byte("GIF8")):
		preferred = "gif"
	case bytes.HasPrefix(data, []byte("BM")):
		preferred = "bmp"
	case bytes.HasPrefix(data, []byte("II*\x00")) || bytes.HasPrefix(data, []byte("MM\x00*")):
		preferred = "tiff"
	case strings.Contains(ct, "webp") || strings.Contains(lu, ".webp"):
		preferred = "webp"
	case strings.Contains(ct, "png") || strings.Contains(lu, ".png"):
		preferred = "png"
	case strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") || strings.Contains(lu, ".jpg") || strings.Contains(lu, ".jpeg"):
		preferred = "jpeg"
	case strings.Contains(ct, "gif") || strings.Contains(lu, ".gif"):
		preferred = "gif"
	case strings.Contains(ct, "bmp") || strings.Contains(lu, ".bmp"):
		preferred = "bmp"
	case strings.Contains(ct, "tiff") || strings.Contains(ct, "tif") || strings.Contains(lu, ".tif"):
		preferred = "tiff"
	}

	if preferred != "" {
		for i, d := range decoders {
			if d.name == preferred {
				if img, err := d.fn(data); err == nil {
					return img, nil
				}
				// 失敗したら残りを試すため、先頭から除外
				decoders = append(decoders[:i], decoders[i+1:]...)
				break
			}
		}
	}

	var firstErr error
	for _, d := range decoders {
		img, err := d.fn(data)
		if err == nil {
			return img, nil
		}
		if firstErr == nil {
			firstErr = fmt.Errorf("%s: %w", d.name, err)
		}
	}

	// すべて失敗した場合のわかりやすいエラー情報
	if isAnimatedWebP(data) {
		return nil, fmt.Errorf("アニメーションWebPは未対応です (静止画WebPのみ対応)")
	}
	magic := ""
	if len(data) >= 12 {
		magic = fmt.Sprintf("%x", data[:12])
	}
	return nil, fmt.Errorf("未対応形式 ct=%q magic=%s (%v)", ct, magic, firstErr)
}

func decodeSVG(data []byte, targetPxW int) (image.Image, error) {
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
	if dstW < 128 {
		dstW = 128
	}
	if dstW > 800 {
		dstW = 800
	}
	dstH := int(float64(dstW) * vh / vw)
	if dstH < 48 {
		dstH = 48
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

// sampleAreaAverage は元画像の矩形領域を平均して滑らかに縮小します。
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

// resizeImageArea はプロトコル描画用に画像を滑らかにリサイズします。
func resizeImageArea(img image.Image, dstW int) *image.RGBA {
	b := img.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstW >= srcW {
		rgba := image.NewRGBA(image.Rect(0, 0, srcW, srcH))
		for y := 0; y < srcH; y++ {
			for x := 0; x < srcW; x++ {
				r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				rr, gg, bb := blendOverDark(r, g, bl, a)
				off := rgba.PixOffset(x, y)
				rgba.Pix[off+0] = uint8(rr)
				rgba.Pix[off+1] = uint8(gg)
				rgba.Pix[off+2] = uint8(bb)
				rgba.Pix[off+3] = 0xff
			}
		}
		return rgba
	}
	dstH := int(float64(dstW) * float64(srcH) / float64(srcW))
	if dstH < 1 {
		dstH = 1
	}
	rgba := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy0 := b.Min.Y + y*srcH/dstH
		sy1 := b.Min.Y + (y+1)*srcH/dstH
		for x := 0; x < dstW; x++ {
			sx0 := b.Min.X + x*srcW/dstW
			sx1 := b.Min.X + (x+1)*srcW/dstW
			rr, gg, bb := sampleAreaAverage(img, sx0, sy0, sx1, sy1)
			off := rgba.PixOffset(x, y)
			rgba.Pix[off+0] = rr
			rgba.Pix[off+1] = gg
			rgba.Pix[off+2] = bb
			rgba.Pix[off+3] = 0xff
		}
	}
	return rgba
}

// imageToHalfBlocksRLE はRLE（同一色のエスケープシーケンス省略）で軽量化した
// 高解像度・24bitカラーハーフブロック（▀）文字列を生成します。
func imageToHalfBlocksRLE(img image.Image, maxCols int) []string {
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
		var prevTR, prevTG, prevTB, prevBR, prevBG, prevBB int = -1, -1, -1, -1, -1, -1
		for x := 0; x < dstW; x++ {
			sx0 := b.Min.X + x*srcW/dstW
			sx1 := b.Min.X + (x+1)*srcW/dstW
			tr, tg, tb := sampleAreaAverage(img, sx0, sy0, sx1, sy1)
			br, bg, bb := sampleAreaAverage(img, sx0, sy1, sx1, sy2)
			if int(tr) != prevTR || int(tg) != prevTG || int(tb) != prevTB {
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", tr, tg, tb)
				prevTR, prevTG, prevTB = int(tr), int(tg), int(tb)
			}
			if int(br) != prevBR || int(bg) != prevBG || int(bb) != prevBB {
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm", br, bg, bb)
				prevBR, prevBG, prevBB = int(br), int(bg), int(bb)
			}
			sb.WriteRune('▀')
		}
		sb.WriteString("\x1b[0m")
		lines = append(lines, sb.String())
	}
	return lines
}
