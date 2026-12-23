# Tests

| Test | Rule |
|---|---|
| [TestBinaryRelease_BuildsSignsAndPublishesOnce](../tests/binary_release_test.go) | BinaryRelease Builds Signs And Publishes Once |
| [TestBinaryRelease_ImagePinnedInsideTheSignature](../tests/binary_release_test.go) | BinaryRelease Image Pinned Inside The Signature |
| [TestBinaryRelease_MovesActionTag](../tests/binary_release_test.go) | BinaryRelease Moves Action Tag |
| [TestBinaryRelease_PrivateSourcePublishesElsewhere](../tests/binary_release_test.go) | BinaryRelease Private Source Publishes Elsewhere |
| [TestCI_Check_KeyAndGit](../tests/ci_test.go) | CI Check Key And Git |
| [TestCI_Status](../tests/ci_test.go) | CI Status |
| [TestCI_Validation](../tests/ci_test.go) | CI Validation |
| [TestImage_Builds](../tests/image_test.go) | Image Builds |
| [TestImage_BuildsMigrateFromCmd](../tests/image_test.go) | Image Builds Migrate From Cmd |
| [TestImage_BuildsMigrateFromRoot](../tests/image_test.go) | Image Builds Migrate From Root |
| [TestImage_DirtyTree](../tests/image_test.go) | Image Dirty Tree |
| [TestImage_NoRegistryToken](../tests/image_test.go) | Image No Registry Token |
| [TestImage_PushSignsInWithTheRegistryToken](../tests/image_test.go) | Image Push Signs In With The Registry Token |
| [TestImage_LatestTag](../tests/image_test.go) | Image Latest Tag |
| [TestImage_NoDigest](../tests/image_test.go) | Image No Digest |
| [TestImage_NoMigrate](../tests/image_test.go) | Image No Migrate |
| [TestImage_NotApp](../tests/image_test.go) | Image Not App |
| [TestImage_TagNotAtHead](../tests/image_test.go) | Image Tag Not At Head |
| [TestImage_TestsFail](../tests/image_test.go) | Image Tests Fail |
| [TestKeyStore_KeepsThePersonalKey](../tests/keystore_test.go) | KeyStore Keeps The Personal Key |
| [TestKeyStore_MovesTheLegacyKey](../tests/keystore_test.go) | KeyStore Moves The Legacy Key |
| [TestEnsureSigningKey_CreatesAndReuses](../tests/release_app_test.go) | EnsureSigningKey Creates And Reuses |
| [TestEnsureSigningKey_NilStore](../tests/release_app_test.go) | EnsureSigningKey Nil Store |
| [TestLocal_ID](../tests/release_app_test.go) | Local ID |
| [TestReleaseApp_NilKeyStore](../tests/release_app_test.go) | ReleaseApp Nil Key Store |
| [TestReleaseApp_NoDeployFile](../tests/release_app_test.go) | ReleaseApp No Deploy File |
| [TestReleaseApp_PublishesSignedRelease](../tests/release_app_test.go) | ReleaseApp Publishes Signed Release |
| [TestReleaseApp_WrongTarget](../tests/release_app_test.go) | ReleaseApp Wrong Target |
| [TestWorkflowsAreInSync](../tests/workflow_sync_test.go) | Workflows Are In Sync |
