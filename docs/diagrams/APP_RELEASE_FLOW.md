# App release flow

What `.github/workflows/release.yml` (`gorelease.AppReleaseWorkflow`) does on a pushed `v*` tag of a webtyp app. The
build step's branches have tests in `tests/release_app_test.go`; the workflow's shape in `tests/ci_test.go`.

```mermaid
flowchart TD
    A["tag v* pushed by gopush"] --> B["go run webtyp.com/gorelease/cmd/gorelease app tag dist"]
    B --> P{"deploy.Scan(rootDir)"}
    P -->|missing or invalid| EP["error from deploy.Scan"]
    P -->|ok| T{"plan.Target == selfupdate.Server?"}
    T -->|no| ET["ErrNotSelfHost"]
    T -->|yes| I["BuildImage(tag, deps)"]
    I -->|error| EI["error from BuildImage"]
    I -->|ok: Image{Name, Tag, Digest}| C["selfupdate.ComposeFile → dist/compose.yaml"]
    C --> M["update.EncodeManifest → dist/manifest.txt"]
    M --> S["sha256sum dist/* → checksums.txt<br/>cosign sign-blob (keyless) → checksums.txt.sigstore.json"]
    S --> R["gh release create tag dist/*"]
    R --> V["server: keyless.Verify(checksums, bundle, update.ReleaseOf(repo), tag)<br/>→ ManifestOfChecksums → CheckCompose"]
```
