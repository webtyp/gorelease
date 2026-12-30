# gorelease
<img src="docs/img/badges.svg">

The release tool of webtyp: **the one recipe every webtyp binary release follows** (`BinaryRelease`) and the signed image release of self-hosted apps (`gorelease [tag]`).

## Binary releases: `BinaryRelease`

Binaries are never released from a developer machine. Each repository with binaries generates its `.github/workflows/release.yml` from `BinaryRelease` and keeps it in sync with a test (like any `ghaction` workflow):

```go
// tests/workflow_sync_test.go
w := gorelease.BinaryRelease{Commands: []string{"webtyp"}, PublishTo: "webtyp/app", PrivateModules: true}.Workflow()
changed, err := ghaction.SyncWorkflow("../.github/workflows/release.yml", w)
```

On every pushed `v*` tag it builds each `cmd/<name>` for `update.ReleaseTargets` as `update.AssetName`, writes `checksums.txt`, signs it keyless with Sigstore (`checksums.txt.sigstore.json`: the certificate names the repository, `release.yml` and the tag; no key exists) and creates the release once, whole. A public distribution repository turns on immutable releases. Updaters accept it with `keyless.Verify(sums, bundle, keyless.ReleaseOf("<owner/repo>"), tag)` from `webtyp.com/update/keyless`.

`PrivateModules` (webtyp.com modules include private repositories) and `PublishTo` (another repository) use the repository secret `RELEASE_TOKEN`. `MovesActionTag: "v1"` keeps `owner/repo@v1` pointing at the latest release when the repository is also a GitHub Action. `Image: "ghcr.io/owner/name"` also builds `./Dockerfile`, pushes `:<tag>` and puts `image.txt` (`<image>@sha256:…`) inside the signed checksums; consumers read it with `update.PinnedImage` and pull the digest.

## Usage as CLI

```bash
gorelease app <tag> <dir>  # inside an app's release workflow only: image + compose.yaml + manifest.txt into <dir>
gorelease app-image <tag> <dir>  # on the computer that publishes: image.tar.gz + compose.yaml into <dir>, nothing is pushed
gorelease version          # prints GORELEASE_VERSION
```

### Apps: released by their own workflow (D41)

A self-hosted webtyp app declares `CI: gorelease.Actions` in `config/deploy.go` (with `Target: selfupdate.Server`). Its `.github/workflows/release.yml` is `gorelease.AppReleaseWorkflow()`, written by the DEPLOY tab (`NewCI(...).Provision`) and published by `gopush`. On every pushed `v*` tag GitHub runs it: `go run webtyp.com/gorelease/cmd/gorelease app <tag> dist` (the gorelease version the app's `go.mod` pins) builds and pushes the image with the workflow's own `GITHUB_TOKEN`, then writes `compose.yaml` (`selfupdate.ComposeFile`) and `manifest.txt` (`Version`, `Image`, `Digest`, `ComposeDigest`). The same recipe as every binary release then lists them in `checksums.txt`, signs it keyless with Sigstore and creates the Release once.

In this mode no key exists on any developer machine: the server's supervisor accepts only what that workflow signed for that tag (`update.ReleaseOf(<owner/repo>)`). See the [App Release Flow](docs/diagrams/APP_RELEASE_FLOW.md).

### Apps: built on the computer that publishes them

`gorelease.ThisComputer` (`NewLocalBuild`) builds the version here, so an update in the same local network takes seconds and never leaves it. It checks out the tag in a temporary folder (uncommitted work never reaches the server), runs the gorelease the app's `go.mod` pins (`app-image`), signs the result with the person's key and hands it to `selfupdate.Direct`, which sends it over SSH. It needs Docker on this computer. The server takes it only when that key is in its list, and lets it change nothing but the app's image: see [Who May Send a Version](https://github.com/webtyp/selfupdate/blob/main/docs/ARCHITECTURE.md#45-who-may-send-a-version).

The build first generates the app's mains (`web/server/main.go`, `web/browser/main.go`, not committed) with the pinned `appkitc` and never touches `go.mod`. It refuses a dirty tree (a committed generated file such as `config/backend/migrations.go` that the pinned `appkitc` writes differently) and a tag that is not at HEAD. It does not run `gotest`: `gopush` ran it before pushing the tag, and only administrators create version tags. The resulting image holds:

| Path in the image | Built from |
|---|---|
| `/app/server` | `./web/server` — the entrypoint |
| `/app/migrate` | `migrate/` (or `cmd/migrate/`), only if that folder exists |
| `/app/web/public` | the site, built in release mode by `webtyp.com/sitec` |
| `/app/certs` | an empty folder for the TLS certificate volume |
| `/app/files` | an empty folder owned by the non-root user, for the `files` volume (`FILES_LOCATION`) |

See the [Image Flow](docs/diagrams/IMAGE_FLOW.md).

## Programmatic Usage

`gorelease.NewCI(CIConfig)` implements `deploy.CI` for `gorelease.Actions`: `Check` reports a missing or unpublished release workflow and a missing tag on HEAD, `Provision` writes the workflow, `Release` names the run the tag started and `Status` follows it (`gh run list`).

```go
ci, err := gorelease.NewCI(gorelease.CIConfig{RootDir: "."})
```

## Documentation

- [App Release Flow](docs/diagrams/APP_RELEASE_FLOW.md)
- [Image Flow](docs/diagrams/IMAGE_FLOW.md)

## License

MIT
