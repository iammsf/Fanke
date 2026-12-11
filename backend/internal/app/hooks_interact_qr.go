package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const qrMaxDownloadBytes = 8 << 20

var qrHTTPClient = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("重定向次数过多")
		}
		return validProbeURL(req.URL.String())
	},
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         safeProbeDial,
		TLSHandshakeTimeout: 5 * time.Second,
		DisableKeepAlives:   true,
	},
}

func isAllowedTipImageURL(u string) bool {
	s := strings.TrimSpace(u)
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return true
	}
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

func isSafeLaunchURL(u string) bool {
	s := strings.TrimSpace(u)
	if s == "" || strings.ContainsAny(s, "\r\n\x00") {
		return false
	}
	parsed, err := url.Parse(s)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "alipay", "alipays", "alipayqr", "weixin", "wechat", "wxp", "mqqapi":
		return true
	default:
		return false
	}
}

func detectQRPlatform(qrPayload, label string) string {
	low := strings.ToLower(strings.TrimSpace(qrPayload))
	lbl := strings.ToLower(strings.TrimSpace(label))
	switch {
	case strings.Contains(low, "alipay.com") || strings.HasPrefix(low, "alipay://") || strings.HasPrefix(low, "alipays://") || strings.HasPrefix(low, "alipayqr://"):
		return "alipay"
	case strings.HasPrefix(low, "wxp://") || strings.HasPrefix(low, "weixin://") || strings.HasPrefix(low, "wechat://") || strings.Contains(low, "u.wechat.com") || strings.Contains(low, "tenpay.com") || strings.Contains(low, "wechat"):
		return "wechat"
	case strings.Contains(low, "qianbao.qq.com") || strings.HasPrefix(low, "mqqapi://"):
		return "qq"
	case strings.Contains(lbl, "支付宝") || strings.Contains(lbl, "alipay"):
		return "alipay"
	case strings.Contains(lbl, "微信") || strings.Contains(lbl, "wechat"):
		return "wechat"
	case strings.Contains(lbl, "qq"):
		return "qq"
	default:
		return "custom"
	}
}

// mapQRToLaunchURL 将解码出的二维码文本转换为移动端可一键调起的 Deep Link 协议地址。
func mapQRToLaunchURL(qrPayload, label string) (platform, launchURL string) {
	raw := strings.TrimSpace(qrPayload)
	platform = detectQRPlatform(raw, label)
	if raw == "" {
		return platform, ""
	}
	low := strings.ToLower(raw)
	switch platform {
	case "alipay":
		if strings.HasPrefix(low, "alipay://") || strings.HasPrefix(low, "alipays://") || strings.HasPrefix(low, "alipayqr://") {
			return platform, raw
		}
		return platform, "alipays://platformapi/startapp?saId=10000007&qrcode=" + url.QueryEscape(raw)
	case "wechat":
		if strings.HasPrefix(low, "weixin://") || strings.HasPrefix(low, "wechat://") {
			return platform, raw
		}
		// 微信个人收款码(wxp://...)在外部浏览器无法绕过微信沙箱直跳付款页，统一用 weixin://scanqrcode 拉起微信扫一扫
		return platform, "weixin://scanqrcode"
	case "qq":
		if strings.HasPrefix(low, "mqqapi://") {
			return platform, raw
		}
		return platform, raw
	default:
		if isSafeLaunchURL(raw) {
			return platform, raw
		}
		return platform, ""
	}
}

func (a *App) fetchQRImageBytes(ctx context.Context, imgURL string) ([]byte, error) {
	u := strings.TrimSpace(imgURL)
	if strings.HasPrefix(u, "/uploads/") && a != nil && a.Cfg != nil && strings.TrimSpace(a.Cfg.MediaLocalDir) != "" {
		rel := strings.TrimPrefix(u, "/uploads/")
		if idx := strings.IndexAny(rel, "?#"); idx >= 0 {
			rel = rel[:idx]
		}
		clean := filepath.Clean(rel)
		if clean != "." && !strings.HasPrefix(clean, "..") && !filepath.IsAbs(clean) {
			baseDir := filepath.Clean(a.Cfg.MediaLocalDir)
			fullPath := filepath.Join(baseDir, clean)
			if strings.HasPrefix(fullPath, baseDir+string(filepath.Separator)) {
				if data, err := os.ReadFile(fullPath); err == nil {
					return data, nil
				}
			}
		}
	}
	if strings.HasPrefix(u, "/") && a != nil && a.Cfg != nil && strings.TrimSpace(a.Cfg.SiteURL) != "" {
		u = strings.TrimRight(a.Cfg.SiteURL, "/") + u
	}
	if err := validProbeURL(u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Fanke-QR-Parser/1.0")
	resp, err := qrHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("获取二维码图片失败")
	}
	return io.ReadAll(io.LimitReader(resp.Body, qrMaxDownloadBytes))
}

func scaleImageIfNeeded(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}
	nw, nh := maxDim, maxDim
	if w >= h {
		nh = max(1, h*maxDim/w)
	} else {
		nw = max(1, w*maxDim/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func cropImageRegion(src image.Image, x0p, y0p, x1p, y1p float64) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	r := image.Rect(
		b.Min.X+int(float64(w)*x0p),
		b.Min.Y+int(float64(h)*y0p),
		b.Min.X+int(float64(w)*x1p),
		b.Min.Y+int(float64(h)*y1p),
	)
	if r.Dx() < 40 || r.Dy() < 40 {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

func thresholdGrayImage(src image.Image, cutoff uint8) image.Image {
	b := src.Bounds()
	dst := image.NewGray(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := src.At(x, y).RGBA()
			lum := uint8((299*(r>>8) + 587*(g>>8) + 114*(bl>>8)) / 1000)
			if lum >= cutoff {
				dst.SetGray(x-b.Min.X, y-b.Min.Y, color.Gray{Y: 255})
			} else {
				dst.SetGray(x-b.Min.X, y-b.Min.Y, color.Gray{Y: 0})
			}
		}
	}
	return dst
}

func tryDecodeWithZXing(img image.Image) (string, bool) {
	reader := qrcode.NewQRCodeReader()
	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}
	src := gozxing.NewLuminanceSourceFromImage(img)
	for _, binarizer := range []gozxing.Binarizer{
		gozxing.NewHybridBinarizer(src),
		gozxing.NewGlobalHistgramBinarizer(src),
	} {
		if bmp, err := gozxing.NewBinaryBitmap(binarizer); err == nil {
			if res, err := reader.Decode(bmp, hints); err == nil && res != nil && strings.TrimSpace(res.GetText()) != "" {
				return strings.TrimSpace(res.GetText()), true
			}
		}
	}
	return "", false
}

// decodeQRCodeBytes 从图片字节流中多策略识别二维码内容（兼容微信/支付宝海报截图）。
func decodeQRCodeBytes(raw []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	candidates := []image.Image{
		scaleImageIfNeeded(img, 1200),
		scaleImageIfNeeded(img, 760),
		// 微信/支付宝收款海报常见居中/偏中区域裁切重试，剥离顶部彩色文案与底部签名干扰
		scaleImageIfNeeded(cropImageRegion(img, 0.10, 0.18, 0.90, 0.85), 900),
		scaleImageIfNeeded(cropImageRegion(img, 0.15, 0.25, 0.85, 0.80), 900),
	}
	for _, cand := range candidates {
		if txt, ok := tryDecodeWithZXing(cand); ok {
			return txt, nil
		}
		// 高对比二值化兜底（处理渐变底/浅灰码）
		if txt, ok := tryDecodeWithZXing(thresholdGrayImage(cand, 135)); ok {
			return txt, nil
		}
	}
	return "", errors.New("未能在图片中识别到有效二维码")
}

func (a *App) resolveInteractQR(ctx context.Context, qr interactQR, forceDecode bool) interactQR {
	qr.Label = strings.TrimSpace(qr.Label)
	qr.URL = strings.TrimSpace(qr.URL)
	qr.QRURL = strings.TrimSpace(qr.QRURL)
	qr.LaunchURL = strings.TrimSpace(qr.LaunchURL)
	if !isSafeLaunchURL(qr.LaunchURL) {
		qr.LaunchURL = ""
	}
	if qr.URL == "" {
		return qr
	}
	if forceDecode || qr.QRURL == "" {
		pCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		if rawBytes, err := a.fetchQRImageBytes(pCtx, qr.URL); err == nil {
			if decoded, derr := decodeQRCodeBytes(rawBytes); derr == nil && decoded != "" {
				qr.QRURL = decoded
			}
		}
	}
	if qr.QRURL != "" {
		plat, mappedLaunch := mapQRToLaunchURL(qr.QRURL, qr.Label)
		qr.Platform = plat
		if qr.LaunchURL == "" {
			qr.LaunchURL = mappedLaunch
		}
	} else {
		qr.Platform = detectQRPlatform("", qr.Label)
	}
	return qr
}
