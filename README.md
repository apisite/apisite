<p align="center">
  <span>English</span> |
  <a href="README.ru.md#apisite">Pусский</a>
</p>

---

# apisite
> Platform for websites with API which accessible from templates and external clients

[![GoCard][gc1]][gc2]
 [![GitHub Release][gr1]][gr2]
 [![GitHub code size in bytes][sz]]()
 [![Docker Image][di1]][di2]
 [![GitHub license][gl1]][gl2]

[gc1]: https://goreportcard.com/badge/apisite/apisite
[gc2]: https://goreportcard.com/report/github.com/apisite/apisite
[gr1]: https://img.shields.io/github/release/apisite/apisite.svg
[gr2]: https://github.com/apisite/apisite/releases
[sz]: https://img.shields.io/github/languages/code-size/apisite/apisite.svg
[di1]: https://img.shields.io/badge/docker-apisite/apisite-blue.svg
[di2]: https://github.com/apisite/apisite/pkgs/container/apisite
[gl1]: https://img.shields.io/github/license/apisite/apisite.svg
[gl2]: LICENSE

## Running apisite

Use Go 1.26 or later and PostgreSQL with a [procapi](https://github.com/apisite/procapi)
catalog. [go.mod](go.mod) pins both `apitpl` and `procapi` to `v0.4.0`.
Run these commands from the `apisite` repository.

```sh
make build
./apisite --version
./apisite --api.dsn='postgres://user@localhost/site' --fs.templates=tmpl --static=static
```

The server listens on all interfaces at `:8080` by default. For local access
only, set `--http.listen=localhost:8080`. An explicit empty value
(`--http.listen=` or `HTTP_LISTEN=`) lets the OS choose a free port on all
interfaces.

The pgx driver reads `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD` and `PGDATABASE`.
If you tune the pool via `--api.dsn`, set a positive `pool_health_check_period`
and keep `pool_min_conns` and `pool_min_idle_conns` between zero and
`pool_max_conns`. Use `--log.format=json` for structured
logs and `--help` for all options. SIGINT and SIGTERM start graceful shutdown.

HTTP settings now use the `--http.*` namespace. Replace `--http_addr` and
`HTTP_ADDR` with `--http.listen` and `HTTP_LISTEN`. Use `--http.rto`,
`--http.wto` and `--http.maxheader` for read and write timeouts and the
header size limit.

* Startup errors after logger setup go to `--log.dest`. Access logging is
  disabled by default. Use `--http.access_log=access.log` or
  `HTTP_ACCESS_LOG=access.log` for file output, an empty value for stdout
  or `-` to disable it. The log includes the URI and query string.
* RPC methods are available at `/rpc/{method}` by default. Set
  `--rpc.prefix=/api/v1` or `RPC_PREFIX=/api/v1` to use `/api/v1/{method}`.
  Use an absolute path other than `/`, without a trailing slash, wildcards
  or URL encoding. The server reserves the prefix and its entire subtree.
  Public templates explicitly mapped there cause a startup error that names
  the file. Page wildcards and static files cannot intercept RPC requests.
* The server loads the catalog on startup from the PostgreSQL schema set
  independently by `--api.schema` (default `rpc`). RPC GET requests and
  template functions `api` and `api_map` require `is_ro=true`.
  POST accepts a JSON object up to 1 MiB by default. Set `--http.max_body_bytes`
  or `HTTP_MAX_BODY_BYTES` to change the limit in bytes. Zero disables it.
  Larger requests return HTTP 413 with JSON code `BODY_TOO_LARGE`.
  An omitted parameter keeps its SQL default,
  `?arg` passes NULL and `?arg=` passes an empty string.
* Put pages in `tmpl/page`, includes in `tmpl/inc` and the default layout in
  `tmpl/layout/default.tmpl`. For example, `page/hello/__name.tmpl` matches
  `/hello/{name}`. Read the value with `{{param "name"}}`. Use `--parse-always`
  to reload templates per request. Restart to change the list of routes.
* Unmatched GET and HEAD requests can serve regular files under `static`
  and `index.html` for directory paths ending in `/`. Decoded paths with
  `.` or `..` segments are excluded. Set `--static=` to disable static files.
  Missing pages return HTTP 404 using `page/.404.tmpl` if present.

Each request gets a [`tplfunc.Meta`](tplfunc/tplfunc.go). It embeds
`httptpl.Meta` for HTTP response settings and `apitpl.Meta` through it for
the title, layout and errors. A page can call `{{.SetTitle "Home"}}`,
`{{.AddJS "app.js"}}` and `{{.AddCSS "site.css"}}`. The layout can read
`.Title`, `.JS` and `.CSS` from the same value.

In layouts, replace `{{content | HTML}}` with `{{content}}`, for example
`<main>{{content}}</main>`. The `HTML` helper has been removed. Only the
rendered page is inserted as HTML. Print request and RPC values directly,
as in `{{param "name"}}` or `{{api "echo"}}`, so they are escaped in context.

Templates can iterate over an inclusive range with
`{{range iterator 1 3}}{{.}}{{end}}`. The former `interator` spelling has
been corrected. Both `api` and `api_map` return values directly. Remove
`ref` calls from templates. In Go, `Pager` returns `[]Page` and both
`AddCSS` and `AddJS` return a string.

## Testing and building the image

```sh
make test
TEST_DATABASE='postgres://user@localhost/test' make test-db
docker build -t apisite .
```

The integration test starts a local server and uses [rpc.sql](app/testdata/rpc.sql)
in a unique schema that it drops on completion. The test database user needs
CREATE privileges. Tests cover both RPC prefixes, POST limits, rollback on
JSON encoding failure, cancellation and graceful shutdown.

Docker and CI use the same module versions as the local build. The image
listens on `:8080` and uses `/opt/apisite` as its working directory. Release
tags build `ghcr.io/apisite/apisite` for Linux on amd64 and arm64.

## License

The MIT License (MIT), see [LICENSE](LICENSE).

Copyright (c) 2018 Aleksei Kovrizhkin <lekovr+apisite@gmail.com>

