package oneboxservice

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func coverTarget(page *url.URL, raw string) *url.URL {
	if raw == "" || len(raw) > 2048 {
		return nil
	}
	ref, err := page.Parse(raw)
	if err != nil {
		return nil
	}
	return settings().target(ref.String())
}

// Only a small, re-encoded raster can leave the fetcher. Never send the
// origin image URL to the browser or store externally supplied image bytes.
func thumbnail(ctx context.Context, page *url.URL, raw string) []byte {
	target := coverTarget(page, raw)
	if target == nil {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "GooseForum-Onebox/1.0")
	res, err := request(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	const limit = 3 << 20
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return nil
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "jpeg" && kind != "png" && kind != "webp") || cfg.Width < 32 || cfg.Height < 32 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 4_000_000 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	edge := max(320, cfg.Width, cfg.Height)
	dst := image.NewRGBA(image.Rect(0, 0, 320*cfg.Width/edge, 320*cfg.Height/edge))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80}) != nil {
		return nil
	}
	return buf.Bytes()
}
