# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](http://keepachangelog.com/)
and this project adheres to [Semantic Versioning](http://semver.org/).

## [0.7.1] - 2026-12-20

### Changed

* Update `github.com/jackc/pgx/v5` from v5.9.2 to v5.13.0.

### Fixed

* Pass the release tag to the Docker build so `apisite --version` and
  startup logs report the correct version in published images.

## [0.7.0] - 2026-12-20

### Changed

* Use Go 1.26, net/http, slog, pgx/v5, apitpl v0.4.0 and procapi v0.4.0.
* Build Docker images and run CI from the apisite checkout alone.
* HTTP options use the `--http.*` namespace. The default listener is now
  `:8080` on all interfaces. Use `--http.listen=localhost:8080` for local access.
* The RPC prefix defaults to `/rpc`. The default POST limit is 1 MiB.
* Layouts use `{{content}}`. Migrate template helpers as described in
  [README.md](README.md#running-apisite).

### Fixed

* Isolate template data across requests and enforce read-only GET, HEAD and
  template calls. Roll back writes when encoding an RPC result fails.
* Preserve the caller's default logger and withhold connection strings on
  PostgreSQL configuration errors.
* Reject invalid pool settings before starting background workers. Prevent
  encoded dot segments from exposing static files under reserved RPC paths.

## [0.6.12] - 2023-12-20

### Update deps

* bump versions: golang.org/x/{crypto,net} v0.17.0
* bump versions: go 1.21, gin 1.9.1
* add changelog target
* upd docker workflow deps, add build for arm64v8
* Create codeql-analysis.yml

## [0.2] - 2018-09-09

### Added

* Proof-of-Concept code is working
