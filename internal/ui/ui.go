package ui

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"time"

	"github.com/kellegous/glue/devmode"
	"github.com/kellegous/poop"

	"github.com/hound-search/hound/internal/config"
)

// content holds our static web server content.
//
//go:embed dist_v1
var assetsFS embed.FS

//go:embed dist_v2
var v2Assets embed.FS

func AssetsV2(
	ctx context.Context,
	dev *devmode.Flag,
	cfg *config.Config,
	addr string,
) (http.Handler, error) {
	cfgJSON, err := cfg.ToJsonString()
	if err != nil {
		return nil, poop.Chain(err)
	}

	a, err := dev.GetAssets(ctx, addr).
		OrElse(embedAssetsV2).
		Build()
	if err != nil {
		return nil, poop.Chain(err)
	}

	return withTemplates(
		map[string]http.Handler{
			"/open_search.xml": openSearchXML(cfg, cfgJSON),
		},
		a,
	), nil
}

func embedAssetsV2() (http.Handler, error) {
	s, err := fs.Sub(v2Assets, "dist_v2")
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(s)), nil
}

func AssetsV1(
	ctx context.Context,
	dev *devmode.Flag,
	cfg *config.Config,
	addr string,
) (http.Handler, error) {
	cfgJSON, err := cfg.ToJsonString()
	if err != nil {
		return nil, poop.Chain(err)
	}

	tpl := map[string]http.Handler{
		"/":                    indexHTML(cfg, cfgJSON),
		"/excluded_files.html": excludedFilesHTML(cfg, cfgJSON),
		"/open_search.xml":     openSearchXML(cfg, cfgJSON),
	}

	if !dev.IsEnabled() {
		a, err := embedAssetsV1()
		if err != nil {
			return nil, poop.Chain(err)
		}
		return withTemplates(tpl, a), nil
	}

	port := strconv.Itoa(dev.Port)
	target := &url.URL{Scheme: "http", Host: "localhost:" + port}
	slog.Info("Starting webpack development server", "url", target.String())

	args := []string{
		"serve",
		"--mode", "development",
		"--port", port,
	}
	if origins := allowedOriginsForAddr(addr); len(origins) > 0 {
		args = append(args, "--allowed-origins-reset")
		for _, origin := range origins {
			args = append(args, "--allowed-origins", origin)
		}
	}

	wp := exec.CommandContext(ctx, "./node_modules/.bin/webpack", args...)
	wp.Dir = dev.Root
	wp.Stdout = os.Stdout
	wp.Stderr = os.Stderr
	if err := wp.Start(); err != nil {
		return nil, poop.Chain(err)
	}

	done := make(chan error, 1)
	go func() {
		err := wp.Wait()
		done <- err
		if err != nil && ctx.Err() == nil {
			slog.Error("webpack development server exited", "error", err)
		}
	}()

	if err := waitForWebpack(ctx, http.DefaultClient, target.String()+"/js/hound.js", done); err != nil {
		return nil, poop.Chain(err)
	}

	return withTemplates(tpl, &httputil.ReverseProxy{
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
		},
	}), nil
}

func allowedOriginsForAddr(addr string) []string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return nil
	}

	origins := []string{
		"http://localhost:" + port,
		"http://127.0.0.1:" + port,
		"http://[::1]:" + port,
	}
	if host != "" && host != "0.0.0.0" && host != "::" {
		origin := "http://" + net.JoinHostPort(host, port)
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	return origins
}

func waitForWebpack(
	ctx context.Context,
	client *http.Client,
	probeURL string,
	done <-chan error,
) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return poop.Chain(ctx.Err())
		case err := <-done:
			if err != nil {
				return poop.Chain(err)
			}
			return poop.New("webpack development server exited unexpectedly")
		default:
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodHead, probeURL, nil)
		if err != nil {
			return poop.Chain(err)
		}

		res, err := client.Do(req)
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return poop.Chain(ctx.Err())
		case err := <-done:
			if err != nil {
				return poop.Chain(err)
			}
			return poop.New("webpack development server exited unexpectedly")
		case <-ticker.C:
		}
	}
}

func embedAssetsV1() (http.Handler, error) {
	s, err := fs.Sub(assetsFS, "dist_v1")
	if err != nil {
		return nil, err
	}
	return http.FileServer(http.FS(s)), nil
}
