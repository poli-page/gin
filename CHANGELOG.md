# Changelog

All notable changes to `poli-page/gin` are documented here. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); the project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Example app: `GET /render/pdf`, `GET /render/stream`, `POST /render/file` and `POST /documents` take the optional query parameters `project`, `template` and `name` (defaults `getting-started`, `welcome` and `SDK Demo`; an empty value uses the default). `GET /documents/{id}/thumbnails` takes `shortSide` (the short side of each page in pixels) and `format` (`png`, `jpeg` or `webp`), sends each only when given and leaves the short side's range to the API; a `shortSide` that is 0 or not an integer, or an unknown format, answers `400` with `{"code": "VALIDATION_ERROR", "message": …, "status": 400, "requestId": null}`. Demo only: a real app should not let the request choose the project or template.
- Example app: `GET /documents/{id}/proof` (`Documents.Proof`) answers the document's integrity proof as JSON, and `GET /documents/{id}/verify` reads the document's SHA-256 (`Documents.Get`) and answers the documents that have it (`Documents.Verify`), or `409` with a JSON error when the document has none.
- Example app: `GET /render/preview` (`Render.Preview`) answers the rendered HTML, with the same optional query parameters as the render routes, and `GET /me` (`Auth.Whoami`) answers the identity of the API key as JSON. Both are calls of the demo page, `GET /me` in a new `Identity` group.
- API 0.31 adds the error code `UNSUPPORTED_FEATURE` (422, not retried: change the template), which the SDK names `polipage.ErrCodeUnsupportedFeature`. The error handler passes it through as it does every code, so no code change was needed.
- API 0.32 names the thumbnail size `shortSide`, which the SDK exposes as `polipage.ThumbnailOptions.ShortSide`; `Width` is its deprecated name.
- API 0.33 adds the render diagnostic kinds `ignored-attribute` and `ignored-style`. The example app's `POST /documents` answers the `diagnostics` as the SDK returns them, so no code change was needed.

### Changed
- Docs: the README and the Client access, Configuration, Middleware, Responses, Streaming, Install, Quick start, Errors, Observability and Testing pages take their Go snippets from `example-app/`, which now also holds the patterns they teach (`recipes.go`, `quickstart/`, `observability.go`, `metrics.go`, `renderer.go`). The API page takes its declarations from the library's sources, and the Testing page shows the repository's live smoke test. The Responses page lists the example app's routes. The example app now requires `github.com/prometheus/client_golang`.
- Contract tests: the example app's tests run the contract's `check-consumer.py docs` (each route of the contract's `implDemo` documented in the README and on the docs site, a CHANGELOG entry once the contract pin moves). In CI they fetch the history and tags of a shallow checkout first.
- Contract tests: CI and the nightly Go tip workflow run the integration cases of the Poli Page API contract `v0.33.0-dev.2` (`5af4731`, format 6, was `v0.22.0`), the one of the SDK commit named in the new `sdk.pin`. The example app's contract test requires every case to pass: there is no list of cases allowed to fail, and a missing contract fails the test instead of skipping it. It also compares the JSON body of a request when the case lists one, and a `text` or `base64` answer when the case expects one.
- Contract tests: the example app's demo manifest is checked against the contract's demo routes with the contract's `check-consumer.py`, both ways. Running these tests now also needs `curl`, `python3` and network access to `raw.githubusercontent.com`.
- `go.mod` and `example-app/go.mod` require `github.com/poli-page/sdk-go` at commit `dc375aaf2398` (`v0.19.1-0.20270101012337-dc375aaf2398`, was `v0.19.0`), recorded in `sdk.pin`; the example app's demo page shows that version.
- Example app: the demo page is the shared Poli Page demo explorer (vendored in `example-app/static/poli-demo/`), served at `GET /` with its manifest at `GET /demo-manifest.json`; the code it shows for each call is the handler's own SDK code, checked by a test. The manifest also carries `setup`, the client and middleware wiring of `newRouter`, checked against `main.go` by a test. The old dashboard and its `/static` files are gone. `POST /documents` also answers the document's `id` (next to `documentId`), which the page reads to unlock the calls that need a stored document.
- Example app: `POST /documents` answers the whole document descriptor, with the render `diagnostics`, plus `id` (was `id`, `documentId` and `expiresAt` only), and `GET /documents/{id}/thumbnails` answers the array of thumbnails (was `{"thumbnails": [...]}`).

### Fixed
- Docs: the Observability page said `option.WithOnRetry` and `option.WithOnError` also work on a single call, and built a per-request audit trail on that. The SDK reads them only from `polipage.NewClient` and ignores them on a call, so the trail stayed empty. The page now logs each request's queued error from a middleware.

## [0.17.0] - 2026-12-01

Requires `github.com/poli-page/sdk-go` 0.17 and passes the Poli Page API contract v0.17.0. There was no 0.16: the module shares its major.minor with the Poli Page API and had nothing to ship for that minor.

### Changed
- `go.mod` and `example-app/go.mod` require `github.com/poli-page/sdk-go` `v0.17.0` (was `v0.15.0`). Keep the SDK on `0.17.x` while you use `0.17.x` of this module.
- Contract tests: CI and the nightly Go tip workflow run the integration cases of the Poli Page API contract v0.17.0 (was v0.15.0). Its integration cases are unchanged.
- API 0.17 adds the error codes `API_KEY_EXPIRED` (401, not retried: create a new key in the dashboard and update `POLI_PAGE_API_KEY`) and `PROJECT_OUT_OF_SCOPE` (403, not retried: use a key that includes the project), and `INVALID_API_KEY` now also covers a revoked key, a deleted environment and a disabled or deleted service account. The module passes the SDK's error through its error handler as it does for every code, so no code change was needed.
- The example app's demo page shows `v0.17.0`.

## [0.15.0] - 2026-11-17

Requires `github.com/poli-page/sdk-go` 0.15 and passes the Poli Page API contract v0.15.0. There was no 0.14: the module shares its major.minor with the Poli Page API and had nothing to ship for that minor.

### Changed
- `go.mod` and `example-app/go.mod` require `github.com/poli-page/sdk-go` `v0.15.0` (was `v0.13.0`). Keep the SDK on `0.15.x` while you use `0.15.x` of this module.
- Contract tests: CI and the nightly Go tip workflow run the integration cases of the Poli Page API contract v0.15.0 (was v0.13.0). Its integration cases are unchanged.
- The example app's demo page shows `v0.15.0` (it still said `v0.1.0`).
- The nightly Go tip workflow tests Gin `v1.12.0` (the floor; it still pinned `v1.10.0`) and Gin `master`.

## [0.13.1] - 2026-11-05

Fixes `PDFStream` on Gin v1.11 and later, and on HTTP/2. The Gin floor rises to `v1.12.0`; the module stays on `0.13`, the API's major.minor, so this ships as a patch.

### Added
- A documentation site at <https://poli-page.github.io/gin/>, built from `docs/` and deployed by the new Docs workflow. It replaces the six pages that were in `docs/*.md`, and the README links to the site.
- CodeQL workflow, and coverage uploaded to Codecov from CI.
- The README badge row, as on `poli-page/sdk-go` and with a Gin chip.

### Changed
- `go.mod` requires Gin `v1.12.0` (was `v1.10.0`).
- The Release workflow creates the GitHub Release for the pushed tag, with the `CHANGELOG.md` section as its notes, once its version checks pass.
- CI runs the suite on Gin `v1.11.0` and `v1.12.0` too, next to `v1.9.1` and `v1.10.0`. Coverage is uploaded from the `v1.12.0` leg only.

### Fixed
- `PDFStream`: a failure after the first chunk ended as a short `200` that looks complete in two cases: on Gin v1.11 and later behind a writer wrapper without `Unwrap` (such as `gin-contrib/gzip`), because Gin's `Hijack` now refuses once body bytes are written; and over HTTP/2 behind `gin.Recovery()`. The helper no longer hijacks: it sets a write deadline in the past on the server's own writer, found through `Unwrap` and through the writer a wrapper embeds. The client sees `unexpected EOF` on HTTP/1.x and a stream reset on HTTP/2, behind `gin.Recovery()` too, and `net/http` no longer logs `response.Write on hijacked connection`.

## [0.13.0] - 2026-11-04

Requires `github.com/poli-page/sdk-go` 0.13 and passes the Poli Page API contract v0.13.0. The module now shares its major.minor with the Poli Page API, so it moves from 0.11 to 0.13; there was no 0.12 (see [CONTRIBUTING.md](CONTRIBUTING.md#versions)).

### Added
- Release checks: `scripts/check-release-versions.sh vX.Y.Z` fails unless the version's major.minor is the pinned API contract's (a stable contract tag on the commit `.github/workflows/ci.yml` pins, never the comment next to it) and the `github.com/poli-page/sdk-go` minor that `go.mod` and `example-app/go.mod` require (neither may `replace` it); the error names both versions. Run it before pushing a tag; the new Release workflow re-runs it, with a check of the `CHANGELOG` section, on every pushed `v*` tag.
- `CONTRIBUTING.md`: a "Versions" section on how the module's versions follow the API's.

### Changed
- **Breaking:** requires `github.com/poli-page/sdk-go` `v0.13.0` in both `go.mod` files. A `go.mod` requirement is a minimum, so keep the SDK on `0.13.x` while you use `0.13.x` of this module. With it:
  - a `2xx` from the API whose body is not JSON (usually from a proxy or a captive portal) is `invalid_response` (was `INTERNAL_ERROR` with the `2xx` as its status). The error handler, `ErrorMiddleware` and `WriteError` answer it `502` with the SDK's `ToPayload()` as is, `{"code": "invalid_response", "message": "Invalid response: HTTP 200 body is not JSON", "status": 502, "requestId": ...}`; with SDK 0.11 they answered the `2xx` itself with an error body. `polipage-render` exits `4` for it.
  - `polipage.RenderToFile` write failures are `io_error` (was `io_failed`), with no status: the error handler answers them `500` with `"status": null`.
  - the PDF download of `Render.PDF` and `Render.PDFStream` is bounded by the client's timeout (`POLI_PAGE_TIMEOUT`, `Config.Timeout`): the whole download for `Render.PDF`, each read for `Render.PDFStream`.
- CI pins the API contract v0.13.0 (was the commit tagged v0.12.0, once named v1.3.0) and runs its integration cases, including `impl.invalid-response`, against the example app; all six pass and none is skipped.
- The live API CI job passes the optional `POLI_PAGE_BASE_URL` secret to the integration test and the CLI smoke test (unset: the SDK default), next to the `pp_sandbox_` key in `POLI_PAGE_API_KEY`. The integration test passes `POLI_PAGE_BASE_URL` to the client when it is set.
- Dependency floors of the module: `golang.org/x/net` `v0.58.0` (was `v0.25.0`), `golang.org/x/text` `v0.41.0` (was `v0.15.0`), `golang.org/x/crypto` `v0.55.0` and `golang.org/x/sys` `v0.47.0`, which fix every vulnerability govulncheck reports as reachable from this module with Gin `v1.10.0`, except four HTTP/2 server ones fixed only in `x/net` `v0.60.0`, which needs Go 1.26. `github.com/stretchr/testify` `v1.12.1` (was `v1.10.0`). The minimum Go stays 1.25 (`go 1.25.0`), and so does the Gin floor (`v1.10.0`).
- Example app: Gin `v1.12.0` and `github.com/stretchr/testify` `v1.12.1`.

## [0.11.0] - 2026-10-30

First release. The version matches the `github.com/poli-page/sdk-go` `v0.11.0` release it requires. Entries marked **Breaking** change behaviour of the pre-release code on `main`; no `0.1.0` was ever tagged.

### Added
- `polipagegin.Middleware(client)` — gin.HandlerFunc that attaches a `*polipage.Client` to the gin context. Pair with `polipagegin.ClientFrom(c)` inside handlers.
- `polipagegin.ClientFrom(c *gin.Context) *polipage.Client` — typed accessor for the per-request client; panics with a clear message when the middleware is not installed.
- Response helpers — `polipagegin.PDF(c, bytes, opts)`, `polipagegin.PDFStream(c, reader, opts)`, `polipagegin.Preview(c, html)`, `polipagegin.DocumentRedirect(c, descriptor)`. Each sets `Content-Type`, `Cache-Control: no-store, private`, `X-Content-Type-Options: nosniff`, and an RFC 5987–encoded `Content-Disposition`.
- `polipagegin.PDFOptions{Filename, Inline}` — minimal struct for content-disposition shaping; `Inline: true` renders in the browser viewer, the default sends `attachment`.
- `polipagegin.PDFStream` runs a manual 32 KB read/write/flush loop instead of `c.DataFromReader` so bytes leave the process as they arrive, and sets `X-Accel-Buffering: no` so nginx (and convention-compliant proxies) forward the chunked stream instead of buffering it.
- `polipagegin.ErrorMiddleware()` — gin.HandlerFunc that converts a `*polipage.Error` queued in `c.Errors` into a JSON response. `Middleware(client)` installs the same error handler by default (see Changed); `ErrorMiddleware` places it elsewhere in the chain when it was turned off with `WithoutErrorHandler()`.
- `polipagegin.WriteError(c, err)` — per-handler version of `ErrorMiddleware` for code paths that prefer explicit error rendering.
- `polipagegin.Config` + `polipagegin.FromEnv()` — typed configuration loader that reads `POLI_PAGE_API_KEY`, `POLI_PAGE_BASE_URL`, `POLI_PAGE_TIMEOUT`, `POLI_PAGE_MAX_RETRIES`, `POLI_PAGE_RETRY_DELAY` and validates them before constructing the SDK client.
- `cmd/polipage-render/` — smoke-test binary mirroring the Symfony bundle's `bin/console poli-page:render`.
- Example Gin application at `example-app/` covering every SDK demo step, with the interactive dashboard at `GET /` matching the symfony-bundle aesthetic.
- CI matrix: Go `1.25` × Gin `v1.9.1` and `v1.10.0`, plus a nightly run on Go `tip`.
- `polipagegin.WithoutErrorHandler()` option for `Middleware`.
- Contract tests: `example-app/contract_test.go` runs the integration cases of the Poli Page API contract (`poli-page/api-contract` v1.3.0 in CI) against the example app. CI also vets, lints, tests and builds `example-app/` on every leg of the Gin matrix, and Dependabot proposes each new contract version the next day.

### Changed
- CI: the live API job runs on `main` (and on demand) against the production API with the sandbox key from the `POLI_PAGE_API_KEY` secret, and skips with a notice when the key is absent or not a `pp_sandbox_` key.
- **Breaking:** API keys are `pp_{environment}_{32 lowercase hex}` for any environment (`pp_sandbox_…`, `pp_live_…`, `pp_staging_…`). `FromEnv` no longer rejects a key by its `pp_test_` / `pp_live_` prefix: a missing or empty `POLI_PAGE_API_KEY` is still an error, and any other value that does not match the key format logs one `log/slog` warning (it names the expected format and shows no part of the key, not even its `pp_{environment}_` part) and loads, so the API answers with its own error.
- **Breaking:** requires `github.com/poli-page/sdk-go` `v0.11.0`, the SDK release with environments: renders take a `polipage.RenderInput` with no `Version`, and the key selects the environment whose published copy is rendered. Both `go.mod` files require the published module instead of a `replace` to a sibling `../sdk-go` checkout.
- **Breaking:** `Middleware(client)` installs the error handler by default. A `*polipage.Error` queued with `c.Error(err)` is answered with `Content-Type: application/json`, the error's `ToPayload()` as the body (`{code, message, status, requestId}`, `null` when unknown) and its `status` as the HTTP status (`503` for `network_error`, `504` for `timeout`, `500` when the payload has no status). Turn it off with `Middleware(client, polipagegin.WithoutErrorHandler())`. A response the handler already wrote is never overwritten.
- **Breaking:** `ErrorMiddleware` and `WriteError` write the same body: an error with no status now answers `500` with `"status": null` in the body instead of `"status": 500`, and `requestId` is `null` instead of `""` when the API sent none. The JSON answer drops headers set for another answer (`Content-Disposition`, `X-Accel-Buffering`, `Content-Length`) and always has `Content-Type: application/json`.
- **Breaking:** example app: the demo routes move from `/api/...` to the root (`GET /render/pdf`, `GET /documents/{id}`, `GET /errors/not-found`, ...). `GET /errors/not-found` replaces `GET /api/render/error`: it renders the `does-not-exist` template of `getting-started` with `{}` and answers `404` with code `TEMPLATE_NOT_FOUND` through the default error handler. `GET /documents/{id}` still answers a `302` redirect to the presigned PDF URL. The app reads `.env` from its working directory.
- The integration test skips unless `POLI_PAGE_API_KEY` is a `pp_sandbox_…` key.

### Removed
- **Breaking:** `polipage-render --template-version` and `--inline-template` (and with them the HTML output of inline mode). `--project` and `--template` are both required.
- Example app: `GET /render/preview` and its dashboard button, since the SDK no longer has `Render.Preview`. `GET /documents/:id/preview` (`Documents.Preview`) stays.

### Fixed
- `PDFStream`: a read or write failure after the first chunk no longer ends the chunked body cleanly, which made a truncated PDF look like a complete download. The helper queues the error and closes the HTTP/1.x connection, so the client sees an incomplete transfer; on a writer that cannot be hijacked (HTTP/2, a `httptest.ResponseRecorder`, or a writer wrapper without `Unwrap` whose `Hijack` fails or panics) it panics with `http.ErrAbortHandler`, which `gin.Recovery()` catches. Tests that drive a mid-stream failure through `httptest.NewRecorder` or `gin.CreateTestContext` now see that panic unless a recovery middleware catches it: recover it or assert it. Any other panic from a wrapper's `Hijack` is passed on unchanged.
- `PDFStream` reads the first chunk before it sets any header. A failure on that first read (for example the SDK's `DOWNLOAD_FAILED`) is queued with nothing set, so the error handler answers it as JSON instead of JSON under `Content-Type: application/pdf` and `Content-Disposition: attachment`.
- `PDF` / `PDFStream`: control characters (CR/LF, TAB, DEL, C1) are now stripped from the `Content-Disposition` filename instead of surviving as `_` in the ASCII slot and `%0D%0A`-style escapes in the `filename*` slot; a filename made only of control characters falls back to `document.pdf`.

### Notes
- The integration is server-side only and ships no Edge/wasm build.
- `gin.Recovery()` is a hard prerequisite: `polipagegin.ClientFrom` panics on misuse, and that panic must be caught by Gin's recovery middleware. `gin.Default()` includes it; `gin.New()` does not (you wire `r.Use(gin.Recovery())` yourself before `polipagegin.Middleware`).
- The example app sets `gin.SetMode(gin.ReleaseMode)`, registers `gin.Recovery` explicitly, calls `r.SetTrustedProxies(nil)`, and drains in-flight renders via `http.Server.Shutdown` on `SIGTERM`. Production-shape on purpose — consumers copy this `main.go`.

[Unreleased]: https://github.com/poli-page/gin/compare/v0.17.0...HEAD
[0.17.0]: https://github.com/poli-page/gin/compare/v0.15.0...v0.17.0
[0.15.0]: https://github.com/poli-page/gin/compare/v0.13.1...v0.15.0
[0.13.1]: https://github.com/poli-page/gin/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/poli-page/gin/compare/v0.11.0...v0.13.0
[0.11.0]: https://github.com/poli-page/gin/releases/tag/v0.11.0
