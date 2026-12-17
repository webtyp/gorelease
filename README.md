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
gorelease [tag]    # in a webtyp app only; elsewhere it refuses: binaries come from the release workflow
gorelease image [tag]
gorelease key      # prints publisher's public key
gorelease version  # prints GORELEASE_VERSION
```

### Apps: `gorelease [tag]` and `gorelease image`

In a self-hosted webtyp app (`config/deploy.go` with `Target: selfupdate.Server` and `CI: gorelease.Local`), running `gorelease [tag]` builds and pushes the image, generates `compose.yaml` with `selfupdate.ComposeFile`, signs `manifest.txt` (`Version`, `Image`, `Digest`, `ComposeDigest`) with the publisher's key in `webtyp/keyring`, and uploads `compose.yaml`, `manifest.txt` and `manifest.sig` to the app's own repository. See the [App Release Flow](docs/diagrams/APP_RELEASE_FLOW.md).

`gorelease image [tag]` builds a self-hosted webtyp app's container image (`linux/amd64`) and pushes it to `ghcr.io`, pinned by digest. Needs Docker and a one-time setup:
```bash
gh auth refresh -s write:packages
gh auth token | docker login ghcr.io -u <user> --password-stdin
```

It refuses to build if the working tree is dirty, the tag is not at HEAD, or tests fail. The resulting image holds:

| Path in the image | Built from |
|---|---|
| `/app/server` | `./web/server` — the entrypoint |
| `/app/migrate` | `migrate/` (or `cmd/migrate/`), only if that folder exists |
| `/app/web/public` | the site, built in release mode by `webtyp.com/sitec` |
| `/app/certs` | an empty folder for the TLS certificate volume |

See the [Image Flow](docs/diagrams/IMAGE_FLOW.md).

`gorelease key` prints the base64 public key for `/opt/<app>/update.pub`.

## Programmatic Usage

`gorelease.NewCI(CIConfig)` implements `deploy.CI` to release from your local machine.

```go
ci, err := gorelease.NewCI(gorelease.CIConfig{
    RootDir:  ".",
    KeyStore: kr,
    GitHub:   gh,
})
```

## Documentation

- [App Release Flow](docs/diagrams/APP_RELEASE_FLOW.md)
- [Image Flow](docs/diagrams/IMAGE_FLOW.md)

## License

MIT
