package gorelease

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"webtyp.com/appkitc"
	gitmod "webtyp.com/git"
	"webtyp.com/server"
	"webtyp.com/sitec"
)

var (
	ErrNotApp       = errors.New("gorelease: not a webtyp app (no web/server/main.go)")
	ErrDirtyTree    = errors.New("gorelease: the working tree has uncommitted changes; commit or stash them first")
	ErrTagNotAtHead = errors.New("gorelease: the tag does not point at the current commit")
	ErrNoDigest     = errors.New("gorelease: the registry did not report the image digest")
	// ErrPackageNotWritable: ghcr.io answered 403 to the push; the error says where the owner gives the permission.
	ErrPackageNotWritable = errors.New("gorelease: the repository may not write its image package")
	// ErrNoRegistryToken: BuildImage has no GITHUB_TOKEN/GH_TOKEN to push with: it runs in the app's release workflow
	// (AppReleaseWorkflow), never on a developer machine.
	ErrNoRegistryToken = errors.New("gorelease: no GITHUB_TOKEN to push the image to ghcr.io (the app's release workflow builds it)")
	// ErrNoOrigin: the app's origin remote is not a github.com repository, so the image has no ghcr.io name.
	ErrNoOrigin = errors.New("gorelease: the app's origin remote is not a github.com repository")
)

const (
	appServerEntry = "web/server/main.go"
	appServerPkg   = "./web/server"
	appPublicDir   = "web/public"
	imageRegistry  = "ghcr.io/"
	imagePlatform  = "linux/amd64"
	ctxAppDir      = "app"
	ctxServer      = "server"
	ctxMigrate     = "migrate"
	ctxCerts       = "certs"
	ctxFiles       = "files" // FILES_LOCATION=/app/files, owned by the image's non-root user
	registryHost   = "ghcr.io"
	dockerfileName = "Dockerfile"
	digestMark     = "@"
	digestPrefix   = "sha256:"
	inspectFormat  = "{{index .RepoDigests 0}}"
)

// dockerfile is the whole image: the built tree on a minimal non-root base. The source label (%s = owner/repo) links
// the ghcr.io package to the app repository, whose release workflow then pushes it with its own token.
const dockerfile = `FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source=https://github.com/%s
WORKDIR /app
COPY --chown=65532:65532 app/ /app/
ENTRYPOINT ["/app/server"]
`

var crossEnv = []string{"CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64"}

var appMigrateDirs = []string{"migrate", "cmd/migrate"}

// Image is a pushed container image, pinned by its digest.
type Image struct {
	Name   string // "ghcr.io/owner/repo", lower case
	Tag    string
	Digest string // "sha256:<hex>"
}

// Reference is what a server pulls: the image at its digest.
// Example: img.Reference() == "ghcr.io/acme/shop@sha256:…"
func (i Image) Reference() string { return i.Name + digestMark + i.Digest }

// ghTokenEnv are the variables a CI runner sets with its own token, in order.
var ghTokenEnv = []string{"GH_TOKEN", "GITHUB_TOKEN"}

// AppDeps are the tools BuildImage runs. Tests replace them; nil uses the real ones.
type AppDeps struct {
	Run  func(dir string, env []string, name string, args ...string) (string, error)
	Site func(rootDir, outDir, appName string) error
	// Generate writes the app's generated mains from a clean checkout; nil = appkitc.GenerateMainForRelease.
	Generate func(rootDir string) error
}

// IsApp reports whether dir is a webtyp app (it has web/server/main.go).
// Example: if gorelease.IsApp(".") { … }
func IsApp(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, appServerEntry))
	return err == nil
}

// BuildImage builds the app's image for tag (latest tag when empty) and pushes it.
// It generates the app's mains first, then refuses a dirty tree (a committed generated file that the pinned
// appkitc would write differently) and a tag that is not HEAD.
// Example: img, err := g.BuildImage("v1.2.0", gorelease.AppDeps{})
func (g *Gorelease) BuildImage(tag string, deps AppDeps) (Image, error) {
	run, site := deps.run(), deps.site()
	root := g.rootDir
	if server.HasApp(root) {
		// web/server/main.go and web/browser/main.go are not committed: generate them from the pinned appkitc (C10)
		if err := deps.generate()(root); err != nil {
			return Image{}, err
		}
	}
	if !IsApp(root) {
		return Image{}, ErrNotApp
	}
	if tag == "" {
		t, err := g.git.GetLatestTag()
		if err != nil {
			return Image{}, err
		}
		tag = t
	}
	if out, err := run(root, nil, "git", "status", "--porcelain"); err != nil {
		return Image{}, err
	} else if strings.TrimSpace(out) != "" {
		return Image{}, ErrDirtyTree
	}
	head, err := run(root, nil, "git", "rev-parse", "HEAD")
	if err != nil {
		return Image{}, err
	}
	tagged, err := run(root, nil, "git", "rev-list", "-n", "1", tag)
	if err != nil {
		return Image{}, err
	}
	if strings.TrimSpace(head) != strings.TrimSpace(tagged) {
		return Image{}, ErrTagNotAtHead
	}
	// No gotest here: the tag exists because gopush ran gotest before pushing it, and only administrators create tags (D42).
	origin, err := run(root, nil, "git", "config", "--get", "remote.origin.url")
	if err != nil {
		return Image{}, err
	}
	repo, err := gitmod.RepoOfGitHubURL(origin)
	if err != nil {
		return Image{}, ErrNoOrigin
	}
	repo = strings.ToLower(repo)
	name := imageRegistry + repo

	ctx, err := os.MkdirTemp("", "gorelease-image-*")
	if err != nil {
		return Image{}, err
	}
	defer os.RemoveAll(ctx)
	app := filepath.Join(ctx, ctxAppDir)
	for _, d := range []string{ctxCerts, ctxFiles} {
		if err := os.MkdirAll(filepath.Join(app, d), 0o755); err != nil {
			return Image{}, err
		}
	}
	if err := site(root, filepath.Join(app, appPublicDir), filepath.Base(repo)); err != nil {
		return Image{}, err
	}
	if _, err := run(root, crossEnv, "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", filepath.Join(app, ctxServer), appServerPkg); err != nil {
		return Image{}, err
	}
	for _, dir := range appMigrateDirs {
		if _, err := os.Stat(filepath.Join(root, dir)); err == nil {
			if _, err := run(root, crossEnv, "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", filepath.Join(app, ctxMigrate), "./"+dir); err != nil {
				return Image{}, err
			}
			break
		}
	}
	if err := os.WriteFile(filepath.Join(ctx, dockerfileName), fmt.Appendf(nil, dockerfile, repo), 0o644); err != nil {
		return Image{}, err
	}
	ref := name + ":" + tag
	if _, err := run(ctx, nil, "docker", "build", "--platform", imagePlatform, "-t", ref, ctx); err != nil {
		return Image{}, err
	}
	registry, err := registryLogin()
	if err != nil {
		return Image{}, err
	}
	defer os.RemoveAll(registry)
	dockerEnv := []string{"DOCKER_CONFIG=" + registry}
	if _, err := run(ctx, dockerEnv, "docker", "push", ref); err != nil {
		if strings.Contains(err.Error(), "403 Forbidden") {
			return Image{}, packageNotWritable(repo, err)
		}
		return Image{}, err
	}
	pinned, err := run(ctx, dockerEnv, "docker", "inspect", "--format", inspectFormat, ref)
	if err != nil {
		return Image{}, err
	}
	_, digest, ok := strings.Cut(strings.TrimSpace(pinned), digestMark)
	if !ok || !strings.HasPrefix(digest, digestPrefix) {
		return Image{}, ErrNoDigest
	}
	img := Image{Name: name, Tag: tag, Digest: digest}
	g.consoleOutput("✅ Image → " + img.Reference())
	return img, nil
}

// packageNotWritable says how the owner lets repo's workflow push its image. GitHub refuses it when the package was
// first pushed from elsewhere (a laptop), and only its settings page gives the permission: there is no API for it.
// https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility
func packageNotWritable(repo string, cause error) error {
	owner, pkg, _ := strings.Cut(repo, "/")
	return fmt.Errorf("%w: open https://github.com/orgs/%s/packages/container/%s/settings → Manage Actions access → Add Repository → %s, role Write; then run this workflow again: %w",
		ErrPackageNotWritable, owner, pkg, repo, cause)
}

// registryLogin writes a temporary DOCKER_CONFIG that signs in to ghcr.io with the workflow's token, as `docker login`
// would, and returns its folder; the caller removes it.
func registryLogin() (string, error) {
	tok := ciToken()
	if tok == "" {
		return "", ErrNoRegistryToken
	}
	cfg, err := os.MkdirTemp("", "gorelease-docker-*")
	if err != nil {
		return "", err
	}
	auth := base64.StdEncoding.EncodeToString([]byte("x:" + tok))
	data, err := json.Marshal(map[string]any{"auths": map[string]any{registryHost: map[string]string{"auth": auth}}})
	if err == nil {
		err = os.WriteFile(filepath.Join(cfg, "config.json"), data, 0o600)
	}
	if err != nil {
		os.RemoveAll(cfg)
		return "", err
	}
	return cfg, nil
}

// ciToken is the token a CI runner gives in its environment, or "".
func ciToken() string {
	for _, k := range ghTokenEnv {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func (d AppDeps) run() func(string, []string, string, ...string) (string, error) {
	if d.Run != nil {
		return d.Run
	}
	return runCommand
}

func (d AppDeps) generate() func(string) error {
	if d.Generate != nil {
		return d.Generate
	}
	return func(rootDir string) error {
		_, err := appkitc.GenerateMainForRelease(rootDir, server.ReadModulePath(rootDir), server.MainConfig{})
		return err
	}
}

func (d AppDeps) site() func(string, string, string) error {
	if d.Site != nil {
		return d.Site
	}
	return buildSite
}

func runCommand(dir string, env []string, name string, args ...string) (string, error) {
	var out, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out.String(), nil
}

// buildSite builds web/public in release mode with sitec (as goflare does) and copies it to outDir.
func buildSite(rootDir, outDir, appName string) error {
	site, err := sitec.BuildWithConfig(sitec.BuildConfig{
		RootDir:   rootDir,
		Mode:      sitec.ModeRelease,
		OutputDir: appPublicDir,
		AppName:   appName,
	})
	if err != nil {
		return err
	}
	if err := site.WriteTo(sitec.NewOsFS()); err != nil {
		return err
	}
	return os.CopyFS(outDir, os.DirFS(filepath.Join(rootDir, appPublicDir)))
}
