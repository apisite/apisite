package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LeKovr/go-kit/config"
	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		flag string
		code int
	}{
		{"--help", config.ExitHelp},
		{"--version", config.ExitNormal},
		{"--unknown", config.ExitBadArgs},
		{"--buffer_size=-1", config.ExitError},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			require.Equal(t, tc.code, Run(t.Context(), "test", []string{tc.flag}))
		})
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := config.Defaults(initialConfig())
	require.NoError(t, err)
	cfg.FS.Root = "testdata/tmpl"
	cfg.Static = "testdata/static"
	return cfg
}

func TestRouter(t *testing.T) {
	for _, reparse := range []bool{false, true} {
		cfg := testConfig(t)
		cfg.ParseAlways = reparse
		mux := http.NewServeMux()
		require.NoError(t, setupRouter(mux, cfg, slog.Default(), "v1", nil))
		for _, tc := range []struct {
			path   string
			status int
			body   string
		}{
			{"/", 200, "home v1"},
			{"/markup?q=%3Ci%3EA%26B%3C%2Fi%3E", 200, "<strong>&lt;i&gt;A&amp;B&lt;/i&gt;</strong>\n"},
			{"/assets/test.txt", 200, "asset\n"},
			{"/assets/", 404, "missing /assets/"},
			{"/unknown", 404, "missing /unknown"},
			{"/.404", 404, "missing /.404"},
			{"/%3Cx%3E", 404, "missing /&lt;x&gt;"},
		} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
			require.Equal(t, tc.status, rec.Code, tc.path)
			require.Equal(t, tc.body, rec.Body.String(), tc.path)
		}
	}
}

func TestPageMetadata(t *testing.T) {
	cfg := testConfig(t)
	cfg.FS.Root = t.TempDir()
	cfg.FS.Includes = ""
	cfg.FS.DefLayout = "site"
	cfg.ContentType = "text/plain"
	for file, body := range map[string]string{
		"page/index.tmpl":  `{{if request.URL.RawQuery}}{{.SetTitle "First"}}{{.SetStatus 201}}{{.SetContentType "text/html"}}{{.AddJS "app.js"}}{{.AddCSS "app.css"}}{{end}}body`,
		"layout/site.tmpl": `{{.Title}}|{{.Status}}|{{range .JS}}{{.}}{{end}}|{{range .CSS}}{{.}}{{end}}|{{content}}`,
	} {
		path := filepath.Join(cfg.FS.Root, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0600))
	}
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	for _, tc := range []struct {
		url               string
		status            int
		contentType, body string
	}{
		{"/?custom", 201, "text/html", "First|201|app.js|app.css|body"},
		{"/", 200, "text/plain", "|200|||body"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", tc.url, nil))
		require.Equal(t, tc.status, rec.Code)
		require.Equal(t, tc.contentType, rec.Header().Get("Content-Type"))
		require.Equal(t, tc.body, rec.Body.String())
	}
}

func TestStaticRoot(t *testing.T) {
	cfg := testConfig(t)
	cfg.Error404 = ""
	dir := t.TempDir()
	cfg.Static = filepath.Join(dir, "public")
	require.NoError(t, os.Mkdir(cfg.Static, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "private"), []byte("secret"), 0600))
	require.NoError(t, os.Symlink("../private", filepath.Join(cfg.Static, "link")))
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "v1", nil))
	for _, path := range []string{"/link", "/%2e%2e/private"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, rec.Code, path)
		require.Equal(t, "404 page not found\n", rec.Body.String())
	}
}

func TestStaticIndex(t *testing.T) {
	cfg := testConfig(t)
	cfg.Static = t.TempDir()
	dir := filepath.Join(cfg.Static, "my files")
	require.NoError(t, os.Mkdir(dir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("index"), 0600))
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/my%20files/", 200, "index"},
		{"/my%20files", 404, "missing /my files"},
		{"/my%20files/%2e/index.html", 404, "missing /my files/./index.html"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, tc.status, rec.Code, tc.path)
		require.Equal(t, tc.body, rec.Body.String(), tc.path)
	}
}

func TestMissingTemplates(t *testing.T) {
	cfg := testConfig(t)
	cfg.FS.Root = t.TempDir()
	require.ErrorContains(t, setupRouter(http.NewServeMux(), cfg, slog.Default(), "", nil), "load templates")
}

func TestRPCConfig(t *testing.T) {
	require.Equal(t, "/rpc", testConfig(t).RPC.Prefix)
	t.Setenv("RPC_PREFIX", "/from/env")
	var cfg Config
	require.NoError(t, config.Open(&cfg, []string{}...))
	require.Equal(t, "/from/env", cfg.RPC.Prefix)
	require.NoError(t, config.Open(&cfg, "--rpc.prefix=/api/v1"))
	require.Equal(t, "/api/v1", cfg.RPC.Prefix)
}

func TestInvalidRPCPrefix(t *testing.T) {
	cfg := testConfig(t)
	for _, prefix := range []string{"", "/", "rpc", "//api", "/api/", "/api//v1", "/api/..", "/./rpc",
		"/{method}", "/%72pc", "/a b", "/a\tb", "/a?b", "/a#b", "/a\\b"} {
		cfg.RPC.Prefix = prefix
		err := setupRouter(http.NewServeMux(), cfg, slog.Default(), "", nil)
		require.ErrorContains(t, err, "rpc.prefix", "prefix %q", prefix)
	}
}

func TestReservedRoutes(t *testing.T) {
	for _, tc := range []struct{ prefix, name string }{
		{"/rpc", "rpc"}, {"/rpc", "rpc/index"}, {"/rpc", "rpc/echo"},
		{"/rpc", "rpc/__method"}, {"/rpc", "rpc/extra/page"}, {"/rpc", "%72pc/echo"},
		{"/api/v1", "api/v1"}, {"/api/v1", "api/v1/__method"},
		{"/api/v1", "api/%761/echo"}, {"/api/v1", "api%2Fv1/echo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.RPC.Prefix = tc.prefix
			cfg.FS.Root = t.TempDir()
			require.NoError(t, os.CopyFS(cfg.FS.Root, os.DirFS("testdata/tmpl")))
			file := filepath.Join(cfg.FS.Root, "page", tc.name+".tmpl")
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
			require.NoError(t, os.WriteFile(file, []byte("page"), 0600))
			err := setupRouter(http.NewServeMux(), cfg, slog.Default(), "", nil)
			require.ErrorContains(t, err, tc.prefix)
			require.ErrorContains(t, err, file)
		})
	}
}

func TestRPCNamespace(t *testing.T) {
	cfg := testConfig(t)
	cfg.FS.Root = t.TempDir()
	require.NoError(t, os.CopyFS(cfg.FS.Root, os.DirFS("testdata/tmpl")))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.FS.Root, "page/__section.tmpl"), []byte(`section {{param "section"}}`), 0600))
	cfg.Static = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(cfg.Static, "rpc", "assets"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.Static, "rpc", "assets", "file"), []byte("file"), 0600))
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	other := httptest.NewRecorder()
	mux.ServeHTTP(other, httptest.NewRequest("GET", "/rpc2", nil))
	require.Equal(t, "section rpc2", other.Body.String())
	for _, path := range []string{"/rpc", "/rpc/", "/rpc/assets/file", "/rpc%2Fassets/file", "/%72pc/assets/file"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, rec.Code, path)
		require.Equal(t, "404 page not found\n", rec.Body.String(), path)
	}
}

func TestCustomRPCNamespace(t *testing.T) {
	cfg := testConfig(t)
	cfg.RPC.Prefix = "/api/v1"
	cfg.FS.Root = t.TempDir()
	require.NoError(t, os.CopyFS(cfg.FS.Root, os.DirFS("testdata/tmpl")))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.FS.Root, "page/rpc.tmpl"), []byte("page"), 0600))
	cfg.Static = t.TempDir()
	for _, dir := range []string{"api/v1", "api/v10", "rpc"} {
		root := filepath.Join(cfg.Static, dir, "assets")
		require.NoError(t, os.MkdirAll(root, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(root, "file"), []byte("asset"), 0600))
	}
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/rpc", 200, "page"},
		{"/rpc/assets/file", 200, "asset"},
		{"/api/v10/assets/file", 200, "asset"},
		{"/api/v1", 404, "404 page not found\n"},
		{"/api/v1/assets/file", 404, "404 page not found\n"},
		{"/api%2Fv1/assets/file", 404, "404 page not found\n"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, tc.status, rec.Code, tc.path)
		require.Equal(t, tc.body, rec.Body.String(), tc.path)
	}
}

func TestStartupLog(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "startup.log")
	code := Run(t.Context(), "test", []string{"--log.format=json", "--log.dest=" + logFile, "--buffer_size=-1"})
	require.Equal(t, config.ExitError, code)
	data, err := os.ReadFile(logFile)
	require.NoError(t, err)
	var entry map[string]any
	require.NoError(t, json.Unmarshal(data, &entry))
	require.Equal(t, "ERROR", entry["level"])
	require.Contains(t, string(data), "buffer_size")
}

func TestHTTPListenDefault(t *testing.T) {
	// Restore the original environment after checking the unset case.
	t.Setenv("HTTP_LISTEN", "")
	require.NoError(t, os.Unsetenv("HTTP_LISTEN"))
	var cfg Config
	require.NoError(t, config.Open(&cfg, []string{}...))
	require.Equal(t, ":8080", cfg.HTTP.Listen)
}

func TestHTTPBodyLimit(t *testing.T) {
	t.Setenv("HTTP_MAX_BODY_BYTES", "")
	require.NoError(t, os.Unsetenv("HTTP_MAX_BODY_BYTES"))
	cfg := initialConfig()
	require.NoError(t, config.Open(&cfg, []string{}...))
	require.EqualValues(t, 1<<20, cfg.HTTP.MaxBodyBytes)

	t.Setenv("HTTP_MAX_BODY_BYTES", "2097152")
	cfg = initialConfig()
	require.NoError(t, config.Open(&cfg, []string{}...))
	require.EqualValues(t, 2<<20, cfg.HTTP.MaxBodyBytes)
	cfg = initialConfig()
	require.NoError(t, config.Open(&cfg, "--http.max_body_bytes=0"))
	require.Zero(t, cfg.HTTP.MaxBodyBytes)
}

func TestHTTPConfig(t *testing.T) {
	t.Setenv("HTTP_LISTEN", "localhost:9090")
	t.Setenv("HTTP_ACCESS_LOG", "access.log")
	var cfg Config
	require.NoError(t, config.Open(&cfg, "--http.rhto=3s", "--http.ito=8s", "--http.max_body_bytes=2048"))
	require.Equal(t, "localhost:9090", cfg.HTTP.Listen)
	require.Equal(t, "access.log", cfg.HTTP.AccessLog)
	require.Equal(t, 3*time.Second, cfg.HTTP.ReadHeaderTimeout)
	require.Equal(t, 8*time.Second, cfg.HTTP.IdleTimeout)
	require.EqualValues(t, 2048, cfg.HTTP.MaxBodyBytes)
	require.NoError(t, config.Open(&cfg, "--http.listen=:8081", "--http.access_log=-"))
	require.Equal(t, ":8081", cfg.HTTP.Listen)
	require.Equal(t, "-", cfg.HTTP.AccessLog)
}

func TestHTTPEmptyValues(t *testing.T) {
	t.Setenv("HTTP_LISTEN", "localhost:9090")
	t.Setenv("HTTP_ACCESS_LOG", "access.log")
	var cfg Config
	cfg.HTTP.AccessLog = "-"
	require.NoError(t, config.Open(&cfg, "--http.listen=", "--http.access_log="))
	require.Empty(t, cfg.HTTP.Listen)
	require.Empty(t, cfg.HTTP.AccessLog)

	t.Setenv("HTTP_LISTEN", "")
	t.Setenv("HTTP_ACCESS_LOG", "")
	cfg.HTTP.AccessLog = "-"
	require.NoError(t, config.Open(&cfg, []string{}...))
	require.Empty(t, cfg.HTTP.Listen)
	require.Empty(t, cfg.HTTP.AccessLog)
}

func TestNotFoundRaise(t *testing.T) {
	cfg := testConfig(t)
	cfg.FS.Root = t.TempDir()
	require.NoError(t, os.CopyFS(cfg.FS.Root, os.DirFS("testdata/tmpl")))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.FS.Root, "page/.404.tmpl"), []byte(`{{.Raise 404 true "missing <page>"}}`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.FS.Root, "layout/default.tmpl"), []byte(`{{.ErrorMessage}}`), 0600))
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/unknown", nil))
	require.Equal(t, 404, rec.Code)
	require.Equal(t, "missing &lt;page&gt;", rec.Body.String())
}

func TestRunKeepsCallerLogger(t *testing.T) {
	original := slog.Default()
	defer slog.SetDefault(original)
	require.Equal(t, config.ExitError, Run(t.Context(), "test", []string{"--buffer_size=-1", "--log.dest=" + filepath.Join(t.TempDir(), "app.log")}))
	require.Same(t, original, slog.Default())
}

func TestBadDSNLog(t *testing.T) {
	for _, tc := range []struct{ param, message string }{
		{"pool_max_conns=invalid", "api.dsn"},
		{"pool_health_check_period=0", "pool_health_check_period"},
		{"pool_health_check_period=-1s", "pool_health_check_period"},
		{"pool_min_conns=-1", "pool_min_conns"},
		{"pool_min_idle_conns=3&pool_max_conns=2", "pool_min_idle_conns"},
	} {
		t.Run(tc.param, func(t *testing.T) {
			logFile := filepath.Join(t.TempDir(), "error.log")
			code := Run(t.Context(), "test", []string{
				"--log.format=json", "--log.dest=" + logFile,
				"--api.dsn=postgres://localhost/site?password=private-test-value&" + tc.param,
			})
			require.Equal(t, config.ExitError, code)
			data, err := os.ReadFile(logFile)
			require.NoError(t, err)
			require.NotContains(t, string(data), "private-test-value")
			require.Contains(t, string(data), tc.message)
		})
	}
}

func TestStaticPathAliases(t *testing.T) {
	cfg := testConfig(t)
	cfg.Static = t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(cfg.Static, "rpc"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(cfg.Static, "rpc", "asset.txt"), []byte("reserved"), 0600))
	require.NoError(t, os.Mkdir(filepath.Join(cfg.Static, "assets"), 0755))
	mux := http.NewServeMux()
	require.NoError(t, setupRouter(mux, cfg, slog.Default(), "", nil))
	for _, target := range []string{"/%2e/rpc/asset.txt", "/assets/%2e%2e/rpc/asset.txt", "/assets%2F..%2Frpc/asset.txt"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		require.Equal(t, 404, rec.Code, target)
		require.NotContains(t, rec.Body.String(), "reserved")
	}
}
