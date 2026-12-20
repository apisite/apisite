package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LeKovr/go-kit/config"
	httpserver "github.com/LeKovr/go-kit/server/http"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostgresHTTP(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE")
	if dsn == "" {
		t.Skip("set TEST_DATABASE to a PostgreSQL test database with CREATE privileges")
	}

	t.Run("default", func(t *testing.T) { testPostgresHTTP(t, dsn, testConfig(t), false) })
	t.Run("custom prefix and chunked POST", func(t *testing.T) {
		cfg := testConfig(t)
		cfg.RPC.Prefix = "/api/v1"
		cfg.HTTP.MaxBodyBytes = 64
		testPostgresHTTP(t, dsn, cfg, true)
	})
}

func testPostgresHTTP(t *testing.T, dsn string, cfg Config, chunked bool) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, dsn)
	require.NoError(t, err)
	defer conn.Close(ctx)
	prefix := cfg.RPC.Prefix
	cfg.API.DSN = dsn
	cfg.API.FuncSchema = "apisite_" + strings.ToLower(rand.Text())
	schema := pgx.Identifier{cfg.API.FuncSchema}.Sanitize()
	sql, err := os.ReadFile("testdata/rpc.sql")
	require.NoError(t, err)
	// A single batch commits the fixture atomically for the server's pool.
	_, err = conn.Exec(ctx, "CREATE SCHEMA "+schema+"; SET LOCAL search_path = "+schema+"; "+string(sql))
	require.NoError(t, err)
	defer func() {
		_, err := conn.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		assert.NoError(t, err)
	}()

	for _, tc := range []struct{ name, limit, message string }{
		{"listen failure", "0", "HTTP listen"},
		{"negative POST limit", "-1", "max_body_bytes cannot be negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logFile := filepath.Join(t.TempDir(), "error.log")
			code := Run(ctx, "test", []string{
				"--api.dsn=" + dsn, "--api.schema=" + cfg.API.FuncSchema, "--fs.templates=" + cfg.FS.Root,
				"--http.max_body_bytes=" + tc.limit,
				"--rpc.prefix=" + prefix, "--http.listen=localhost:99999", "--log.format=json", "--log.dest=" + logFile,
			})
			require.Equal(t, config.ExitError, code)
			data, err := os.ReadFile(logFile)
			require.NoError(t, err)
			require.Contains(t, string(data), tc.message)
			require.Equal(t, 1, strings.Count(string(data), `"level":"ERROR"`))
		})
	}

	cfg.HTTP.AccessLog = filepath.Join(t.TempDir(), "access.log")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	cfg.HTTP.Listen = ln.Addr().String()
	base := "http://" + cfg.HTTP.Listen
	serverCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	srv := httpserver.New(cfg.HTTP).WithListener(ln)
	defer srv.Shutdown(context.Background())
	go func() { done <- serve(serverCtx, cfg, "test", slog.Default(), srv) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Error("server failed to stop after cancellation")
		}
	}()

	client := &http.Client{Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	request := func(t *testing.T, method, path, body string, status int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, strings.NewReader(body))
		require.NoError(t, err)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
			if chunked {
				req.ContentLength = -1
			}
		}
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, "%s %s: %s", method, path, b)
		if strings.HasPrefix(path, prefix+"/") {
			require.Contains(t, resp.Header.Get("Content-Type"), "application/json")
		}
		if status == http.StatusMethodNotAllowed {
			require.Equal(t, "POST", resp.Header.Get("Allow"))
		}
		return string(b)
	}
	require.Equal(t, "home test", request(t, "GET", "/", "", 200))
	require.Equal(t, "name/&lt;i&gt;A&amp;B&lt;/i&gt;", request(t, "GET", "/hello/name?name=%3Ci%3EA%26B%3C%2Fi%3E", "", 200))
	require.Equal(t, `"default"`, request(t, "GET", prefix+"/echo", "", 200))
	require.Equal(t, "null", request(t, "GET", prefix+"/echo?name", "", 200))
	require.Equal(t, `""`, request(t, "GET", prefix+"/echo?name=", "", 200))
	require.Equal(t, "9007199254740993", request(t, "POST", prefix+"/echo_id", `{"id":9007199254740993}`, 200))
	for _, value := range []string{`"hello"`, `"123"`, `[9007199254740993]`, `{"id":9007199254740993}`} {
		require.Equal(t, value, request(t, "POST", prefix+"/echo_json", `{"name":`+value+`}`, 200))
	}
	request(t, "GET", prefix+"/unknown", "", 404)
	request(t, "GET", prefix+"/echo_id?id=abc", "", 400)
	request(t, "POST", prefix+"/echo_id", `{"id":true}`, 400)
	request(t, "POST", prefix+"/echo", `{"nme":"typo"}`, 400)
	exact := "{}" + strings.Repeat(" ", int(cfg.HTTP.MaxBodyBytes)-2)
	require.Equal(t, `"default"`, request(t, "POST", prefix+"/echo", exact, 200))
	large := request(t, "POST", prefix+"/echo", exact+" ", 413)
	require.JSONEq(t, `{"code":"BODY_TOO_LARGE","message":"http: request body too large"}`, large)
	request(t, "POST", prefix+"/save", `{"name":"`+strings.Repeat("x", int(cfg.HTTP.MaxBodyBytes))+`"}`, 413)
	request(t, "GET", prefix+"/save?name=get", "", 405)
	require.Empty(t, request(t, "HEAD", prefix+"/echo", "", 200))
	require.Empty(t, request(t, "HEAD", prefix+"/save?name=head", "", 405))
	failed := request(t, "POST", prefix+"/save_invalid", `{"name":"rollback"}`, 500)
	require.JSONEq(t, `{"code":"EncodingFailed","message":"Cannot encode RPC result","data":null}`, failed)
	require.Equal(t, "Internal Server Error\n", request(t, "GET", "/forbidden", "", 500))
	request(t, "POST", prefix+"/save", `{}`, 400)
	request(t, "POST", prefix+"/save", `{"name":`, 400)
	require.Equal(t, `"posted"`, request(t, "POST", prefix+"/save", `{"name":"posted"}`, 200))
	var saved []string
	require.NoError(t, conn.QueryRow(ctx, "SELECT array_agg(value) FROM "+schema+".saved").Scan(&saved))
	require.Equal(t, []string{"posted"}, saved)

	t.Run("parallel pages", func(t *testing.T) {
		for i := range 24 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				url := fmt.Sprintf("/hello/p%d?name=q%d", i, i)
				require.Equal(t, fmt.Sprintf("p%d/q%d", i, i), request(t, "GET", url, "", 200))
			})
		}
	})

	t.Run("request cancellation", func(t *testing.T) {
		tx := lockTable(t, conn, schema)
		reqCtx, stop := context.WithCancel(ctx)
		defer stop()
		result := startRequest(reqCtx, t, client, base+prefix+"/wait_for?name=cancel")
		waitForBlockedQuery(t, tx, schema, true)
		stop()
		require.ErrorIs(t, (<-result).err, context.Canceled)
		waitForBlockedQuery(t, tx, schema, false)
	})
	require.Equal(t, `"after"`, request(t, "GET", prefix+"/echo?name=after", "", 200))

	t.Run("stale read-only catalog", func(t *testing.T) {
		// Replace the function after startup, leaving the service catalog unchanged.
		_, err := conn.Exec(ctx, "CREATE OR REPLACE FUNCTION "+schema+`.echo(a_name text DEFAULT 'default') RETURNS text
			LANGUAGE sql VOLATILE AS $$ INSERT INTO `+schema+`.saved VALUES (a_name) RETURNING value $$`)
		require.NoError(t, err)
		request(t, "GET", prefix+"/echo?name=get", "", 405)
		require.Equal(t, "Internal Server Error\n", request(t, "GET", "/hello/path?name=query", "", 500))
		var count int
		require.NoError(t, conn.QueryRow(ctx, "SELECT count(*) FROM "+schema+".saved").Scan(&count))
		require.Equal(t, 1, count)
	})

	t.Run("shutdown drains an active request", func(t *testing.T) {
		tx := lockTable(t, conn, schema)
		result := startRequest(ctx, t, client, base+prefix+"/wait_for?name=finish")
		waitForBlockedQuery(t, tx, schema, true)
		cancel()
		require.Eventually(t, func() bool {
			c, err := net.DialTimeout("tcp", cfg.HTTP.Listen, 100*time.Millisecond)
			if err != nil {
				return true
			}
			c.Close()
			return false
		}, 3*time.Second, 10*time.Millisecond)
		require.NoError(t, tx.Rollback(ctx))
		resp := <-result
		require.NoError(t, resp.err)
		require.Equal(t, 200, resp.status)
		require.Equal(t, `"finish"`, resp.body)
	})
	log, err := os.ReadFile(cfg.HTTP.AccessLog)
	require.NoError(t, err)
	require.Contains(t, string(log), `"GET `+prefix+`/echo" 200`)
	require.Contains(t, string(log), `"POST `+prefix+`/save" 413`)
}

func lockTable(t *testing.T, conn *pgx.Conn, schema string) pgx.Tx {
	t.Helper()
	tx, err := conn.Begin(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	_, err = tx.Exec(t.Context(), "LOCK TABLE "+schema+".saved IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	return tx
}

// Observe PostgreSQL directly so cancellation cannot pass just because the HTTP
// client stopped waiting. Only the test schema's table participates.
func waitForBlockedQuery(t *testing.T, tx pgx.Tx, schema string, want bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		var blocked bool
		err := tx.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM pg_locks WHERE relation=$1::regclass AND NOT granted)", schema+".saved").Scan(&blocked)
		return err == nil && blocked == want
	}, 3*time.Second, 10*time.Millisecond)
}

type httpResult struct {
	status int
	body   string
	err    error
}

func startRequest(ctx context.Context, t *testing.T, client *http.Client, url string) <-chan httpResult {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	require.NoError(t, err)
	result := make(chan httpResult, 1)
	go func() {
		resp, err := client.Do(req)
		if err != nil {
			result <- httpResult{err: err}
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		result <- httpResult{resp.StatusCode, string(b), err}
	}()
	return result
}
