// Package app assembles the apisite server.
package app

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"unicode"

	"github.com/LeKovr/go-kit/config"
	"github.com/LeKovr/go-kit/server"
	httpserver "github.com/LeKovr/go-kit/server/http"
	"github.com/LeKovr/go-kit/slogger"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/apisite/apisite/tplfunc"
	"github.com/apisite/apitpl"
	"github.com/apisite/apitpl/httptpl"
	"github.com/apisite/apitpl/lookupfs"
	"github.com/apisite/procapi"
	"github.com/apisite/procapi/httpproc"
)

// Config holds command line and environment settings.
type Config struct {
	config.EnableShowVersion
	ContentType string            `long:"content_type" default:"text/html; charset=utf-8" description:"Default content type"`
	Error404    string            `long:"error_404" default:".404" description:"Template for missing pages"`
	Static      string            `long:"static" default:"static" description:"Static files directory"`
	BufferSize  int               `long:"buffer_size" default:"64" description:"Number of reusable template buffers"`
	ParseAlways bool              `long:"parse-always" description:"Reparse templates on every request"`
	HTTP        httpserver.Config `group:"HTTP Options" namespace:"http" env-namespace:"HTTP"`
	Server      server.Config     `group:"Server Options" namespace:"server" env-namespace:"SERVER"`
	Log         slogger.Config    `group:"Logging Options" namespace:"log" env-namespace:"LOG"`
	FS          lookupfs.Config   `group:"Filesystem Options" namespace:"fs" env-namespace:"FS"`
	RPC         RPCConfig         `group:"RPC Options" namespace:"rpc" env-namespace:"RPC"`
	API         procapi.Config    `group:"API Options" namespace:"api" env-namespace:"API"`
}

// RPCConfig controls the HTTP routes for RPC methods.
type RPCConfig struct {
	Prefix string `long:"prefix" env:"PREFIX" default:"/rpc" description:"URL path prefix for RPC methods"`
}

func (rpc RPCConfig) validate() error {
	p := rpc.Prefix
	if !path.IsAbs(p) || p == "/" || path.Clean(p) != p || strings.ContainsAny(p, "{}%?#\\") ||
		strings.ContainsFunc(p, unicode.IsSpace) || strings.ContainsFunc(p, unicode.IsControl) {
		return fmt.Errorf("invalid rpc.prefix %q: expected a literal path like /api/v1 without a trailing slash", p)
	}
	return nil
}

func (rpc RPCConfig) reserved(p string) bool {
	return p == rpc.Prefix || strings.HasPrefix(p, rpc.Prefix+"/")
}

func initialConfig() Config {
	return Config{HTTP: httpserver.Config{AccessLog: httpserver.AccessLogDisabled, MaxBodyBytes: 1 << 20}}
}

// Run reports application errors through its own logger and returns the exit status.
func Run(ctx context.Context, version string, args []string) int {
	cfg := initialConfig()
	if err := config.Open(&cfg, args...); err != nil {
		return config.ExitCode(err)
	}
	log, closeLog, err := slogger.New(cfg.Log, nil)
	if err != nil {
		slog.ErrorContext(ctx, "Configure logging", slogger.ErrAttr(err))
		return config.ExitError
	}
	err = serve(ctx, cfg, version, log, httpserver.New(cfg.HTTP))
	if err != nil {
		log.ErrorContext(ctx, "Application error", slogger.ErrAttr(err))
	}
	if closeErr := closeLog(); closeErr != nil {
		slog.ErrorContext(ctx, "Close log", slogger.ErrAttr(closeErr))
		return config.ExitError
	}
	return config.ExitCode(err)
}

func serve(ctx context.Context, cfg Config, version string, log *slog.Logger, srv *httpserver.Service) error {
	if cfg.BufferSize < 0 {
		return errors.New("buffer_size cannot be negative")
	}
	poolConfig, err := pgxpool.ParseConfig(cfg.API.DSN)
	if err != nil {
		// A pgx parse error can include credentials from the connection URL.
		return errors.New("invalid PostgreSQL connection settings (api.dsn)")
	}
	if poolConfig.HealthCheckPeriod <= 0 {
		return errors.New("api.dsn: pool_health_check_period must be positive")
	}
	if min(poolConfig.MinConns, poolConfig.MinIdleConns) < 0 || max(poolConfig.MinConns, poolConfig.MinIdleConns) > poolConfig.MaxConns {
		return errors.New("api.dsn: pool_min_conns and pool_min_idle_conns must be between zero and pool_max_conns")
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("PostgreSQL pool: %w", err)
	}
	defer pool.Close()
	db, err := procapi.New(cfg.API, log, pool)
	if err != nil {
		return err
	}
	if err = setupRouter(srv.ServeMux(), cfg, log, version, db); err != nil {
		return err
	}
	if err = db.LoadMethods(ctx); err != nil {
		return fmt.Errorf("load RPC catalog: %w", err)
	}
	log.InfoContext(ctx, "Starting apisite", "version", version, "address", cfg.HTTP.Listen)
	return server.New(cfg.Server).WithShutdown(srv.Shutdown).Run(ctx, srv.Run)
}

func setupRouter(mux *http.ServeMux, cfg Config, log *slog.Logger, version string, db httpproc.Caller) error {
	if err := cfg.RPC.validate(); err != nil {
		return err
	}
	api := httpproc.NewServer(log, db)
	rpc := http.NewServeMux()
	api.Route(cfg.RPC.Prefix, rpc)
	funcs := template.FuncMap{"version": func() string { return version }}
	tplfunc.SetProtoFuncs(funcs)
	api.SetProtoFuncs(funcs)
	files := lookupfs.New(cfg.FS)
	pages, err := apitpl.New(cfg.BufferSize).Funcs(funcs).LookupFS(files).ParseAlways(cfg.ParseAlways).Parse()
	if err != nil {
		return fmt.Errorf("load templates: %w", err)
	}
	view := httptpl.New(log, pages)
	view.RequestHandler = func(r *http.Request, funcs template.FuncMap) httptpl.MetaData {
		tplfunc.SetRequestFuncs(funcs, r)
		api.SetRequestFuncs(funcs, r)
		meta := tplfunc.NewMeta(http.StatusOK, cfg.ContentType)
		meta.SetLayout(cfg.FS.DefLayout)
		return meta
	}
	view.ValidateRoute = func(name, route string) error {
		if cfg.RPC.reserved(route) {
			return fmt.Errorf("template %s conflicts with reserved path %s", files.Pages[name].Path, cfg.RPC.Prefix)
		}
		return nil
	}
	site := http.NewServeMux()
	_, has404 := files.Pages[cfg.Error404]
	site.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if serveStatic(w, r, cfg.Static) {
			return
		}
		if !has404 {
			http.NotFound(w, r)
			return
		}
		view.HTML(w, r, cfg.Error404, http.StatusNotFound)
	})
	if err = view.Route("", site); err != nil {
		return err
	}
	// Dispatch before page wildcards, static files or the custom 404 can match.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if cfg.RPC.reserved(r.URL.Path) {
			rpc.ServeHTTP(w, r)
			return
		}
		site.ServeHTTP(w, r)
	})
	return nil
}

// serveStatic serves regular files and index.html, never directory listings.
func serveStatic(w http.ResponseWriter, r *http.Request, root string) bool {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	// ServeMux cleans the escaped path. A decoded dot segment could
	// otherwise make a second path to a file under the RPC prefix.
	if root == "" || !fs.ValidPath(name) || strings.Contains(name, `\`) {
		return false
	}
	f, err := os.OpenInRoot(root, name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	http.ServeContent(w, r, path.Base(name), info.ModTime(), f)
	return true
}
