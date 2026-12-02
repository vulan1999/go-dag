# Release Build & README

## Changes

- `.github/workflows/go.yml`
  - Trigger also on `v*` tags; `actions/setup-go` bumped to v5
  - `package` job (tags only): native CGO build on Linux amd64, macOS arm64, Windows amd64; archives binary + `web/static` + README (`.tar.gz` / `.zip`)
  - `release` job: publishes GitHub Release with the archives (`softprops/action-gh-release@v2`, `contents: write`)
- `README.md`: overview, features, stage types, drivers, download, build, config, routes, structure, releasing

## Usage

```sh
git tag v0.1.0 && git push origin v0.1.0
```

Download from the repo's Releases page; run the binary from inside the extracted folder.
