# Tests

| Test | Rule |
|---|---|
| [TestBinaryRelease_BuildsSignsAndPublishesOnce](../tests/binary_release_test.go) | BinaryRelease Builds Signs And Publishes Once |
| [TestBinaryRelease_ImagePinnedInsideTheSignature](../tests/binary_release_test.go) | BinaryRelease Image Pinned Inside The Signature |
| [TestBinaryRelease_MovesActionTag](../tests/binary_release_test.go) | BinaryRelease Moves Action Tag |
| [TestBinaryRelease_PrivateSourcePublishesElsewhere](../tests/binary_release_test.go) | BinaryRelease Private Source Publishes Elsewhere |
| [TestAppReleaseWorkflow_BuildsInsideTheSignedRecipe](../tests/ci_test.go) | The app's release workflow builds with the pinned gorelease and signs keyless like every binary (D41) |
| [TestActions_ID](../tests/release_app_test.go) | `gorelease.Actions` is the CI id an app declares |
| [TestBuildAppRelease_NoDeployFile](../tests/release_app_test.go) | No `config/deploy.go` → `deploy.ErrNoPlan` |
| [TestBuildAppRelease_WrongTarget](../tests/release_app_test.go) | A target other than `selfupdate.Server` → `ErrNotSelfHost` |
| [TestBuildAppRelease_WritesTheFilesTheSignatureCovers](../tests/release_app_test.go) | `compose.yaml` and `manifest.txt` land in dist for the signed checksums; nothing is signed locally |
| [TestCI_CheckProvisionsTheReleaseWorkflow](../tests/ci_test.go) | Check asks for the release workflow (automatic), then for gopush to publish it, then for a tag |
| [TestCI_StatusFollowsTheTagRun](../tests/ci_test.go) | Status follows the release workflow's run for the tag |
| [TestCI_Validation](../tests/ci_test.go) | CI Validation |
| [TestImage_Builds](../tests/image_test.go) | Image Builds |
| [TestImage_BuildsMigrateFromCmd](../tests/image_test.go) | Image Builds Migrate From Cmd |
| [TestImage_BuildsMigrateFromRoot](../tests/image_test.go) | Image Builds Migrate From Root |
| [TestImage_DirtyTree](../tests/image_test.go) | Image Dirty Tree |
| [TestImage_GeneratesTheMainsOfACleanCheckout](../tests/image_test.go) | A clean checkout's mains are generated with the pinned appkitc before the build (C10) |
| [TestImage_PushSignsInWithTheWorkflowToken](../tests/image_test.go) | docker push signs in to ghcr.io with the workflow's GITHUB_TOKEN through a temporary DOCKER_CONFIG |
| [TestImage_PushRefusedSaysWhereToGiveThePermission](../tests/image_test.go) | A 403 on push names the missing permission and links the page that gives it; another failure is left as it is |
| [TestImage_NoRegistryToken](../tests/image_test.go) | Image No Registry Token |
| [TestImage_LatestTag](../tests/image_test.go) | Image Latest Tag |
| [TestImage_NoDigest](../tests/image_test.go) | Image No Digest |
| [TestImage_NoMigrate](../tests/image_test.go) | Image No Migrate |
| [TestImage_NotApp](../tests/image_test.go) | Image Not App |
| [TestImage_TagNotAtHead](../tests/image_test.go) | Image Tag Not At Head |
| [TestWorkflowsAreInSync](../tests/workflow_sync_test.go) | Workflows Are In Sync |
| [TestThisComputer_BuildsTheTagAndSignsIt](../tests/this_computer_test.go) | The version is built once from its tag in a folder of its own, signed with the person's key, and the folder is removed |
| [TestThisComputer_SaysWhatItLacks](../tests/this_computer_test.go) | Without Docker or a tag it says so; an app with an old gorelease gets `ErrOldGorelease` |
| [TestThisComputer_AppImageIsWrittenNotPushed](../tests/this_computer_test.go) | `app-image` writes the image and compose.yaml and pushes nothing |
