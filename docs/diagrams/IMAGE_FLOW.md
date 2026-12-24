# Image flow

What `BuildImage` does inside the app's release workflow. Every branch has a test in `tests/image_test.go`.

```mermaid
flowchart TD
    A[BuildImage tag] --> G0{config/ declares App?}
    G0 -->|yes| G1[appkitc.GenerateMainForRelease<br/>go.mod untouched]
    G0 -->|no| B
    G1 --> B{Is it an app?<br/>web/server/main.go}
    B -->|no| X0[ErrNotApp]
    B -->|yes| C{Working tree clean?}
    C -->|no| X1[ErrDirtyTree]
    C -->|yes| D{Tag points at HEAD?}
    D -->|no| X2[ErrTagNotAtHead]
    D -->|yes| O{origin is a github.com repo?}
    O -->|no| X3[ErrNoOrigin]
    O -->|yes| F[Build web/public with sitec<br/>server and migrate for linux/amd64]
    F --> G[Write the Dockerfile<br/>docker build; push with GITHUB_TOKEN]
    G --> H{Registry gave a digest?}
    H -->|no| X4[ErrNoDigest]
    H -->|yes| I[Image name, tag and digest]
```
