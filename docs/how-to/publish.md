# Publish provider packages

The release workflow publishes versioned, multi-platform Crossplane packages to
`ghcr.io/trogonstack/crossplane/provider-upjet-scylladb/provider-upjet-scylladb` and the public
`xpkg.upbound.io/trogonstack/provider-upjet-scylladb` mirror. The provider runtime is embedded in each
package; it does not require a separate runtime image publication.

The general registry path is `crossplane/<source-repository>/<package-metadata-name>`.
The `crossplane` prefix identifies the artifact kind. The namespace is the source repository's
registry-safe name fixed at first publication, and the final segment is the full `metadata.name`
from `package/crossplane.yaml`. Both are `provider-upjet-scylladb` here. A source repository can
publish multiple independently named packages; each uses its own full metadata name as the final
segment under the same repository namespace. Upbound uses that full package name as its repository
name instead of the general registry hierarchy.
Git tags and GitHub release asset names retain `v0.1.0`; both registry references use `0.1.0`.
The package's metadata name remains `provider-upjet-scylladb`.
The layout follows the shared [OCI artifact registry policy](https://github.com/straw-hat-team/adr/blob/main/src/adrs/6497710059/README.md).

## Configure the publishing identity

Manage the repository variables and GCP Workload Identity Federation grants as infrastructure as
code. The federation admits this repository by its immutable ID, on `main`, from the reviewed workflow files.
Repository variables provide non-secret publishing configuration. The federation separates
Releaser and publisher access using their exact caller and reusable-workflow identities.

Release Please reads the existing Releaser App key from Secret Manager and mints a repository-scoped
App token. The publisher reads the Upbound robot access ID and token from Secret Manager. CI does
not access 1Password or use a copied Upbound credential in GitHub secrets. GHCR uses the job token
with package write permission. Build jobs receive neither publishing credential.

The following repository Actions variables must be managed before enabling releases:

| Purpose | Variables |
|---|---|
| Release Please | `RELEASER_PROJECT_ID`, `RELEASER_WORKLOAD_IDENTITY_PROVIDER`, `RELEASER_PRIVATE_KEY_SECRET`, `RELEASER_APP_CLIENT_ID` |
| Upbound | `UPBOUND_PROJECT_ID`, `UPBOUND_WORKLOAD_IDENTITY_PROVIDER`, `UPBOUND_ROBOT_ACCESS_ID_SECRET`, `UPBOUND_ROBOT_TOKEN_SECRET` |

The Upbound robot needs write access to the package repository, which must have public visibility.
GHCR package visibility and source repository visibility are separate settings.

## Approve a release

The shared TrogonStack Release Please action creates a release pull request from the configuration in
`.github/`. Its initial version is explicitly `0.1.0`. Review that pull request before merging it:
merging a release pull request creates the tag and GitHub release and starts package publication.

The publisher resolves an existing, stable, published release tag and verifies its commit belongs
to `main`. Native AMD64 and ARM64 jobs build that exact commit, verify the embedded Terraform runtime
offline, and produce runtime SPDX SBOMs. The official CLI is also exercised against an owned,
loopback-only registry to record its normalized manifest digest and prove that repository names and
tags do not change that identity. The same real package-push check runs in the CI platform matrix. The Crossplane metadata requires the tested Crossplane
version, `2.5.0` or later.

Publication preserves the packages, SBOMs, provenance, and checksums as GitHub release assets. A
Sigstore-signed checkpoint binds their identities to the original Actions run. The official
Crossplane CLI normalizes each platform package. ORAS constructs the final multi-platform index
with its source, revision and unprefixed version annotations in an owned local registry before any
external release tag is created. Existing
version tags must match both expected platform digests; publication refuses to replace different
content or treat an authentication failure as a missing tag.

Cosign signs the canonical GHCR index and attaches SLSA provenance and platform SBOM attestations
as OCI referrers. ORAS recursively copies that artifact and its existing evidence to Upbound without
re-signing it. The publisher verifies the same index digest, annotations and original evidence graph
at the destination, including evidence attached to each platform package. Only then does it add the
unprefixed release tag. For Upbound, it repeats verification with an explicitly empty registry
credential configuration, then installs the exact package digest into a disposable Crossplane
cluster without pull credentials. The deployment records the human-readable release in
`app.kubernetes.io/version`; the package reference stays digest-only because Crossplane's package
source/dependency bookkeeping does not preserve a combined tag-and-digest source identity. The
version label is display metadata and does not supply a SemVer version to its dependency resolver. Installation checks `Installed` and `Healthy`; database
authentication and reconciliation are covered separately by the provider's installed-package CI.

Registry signing, public mirror access and installation are not proven until a real publishing run
passes. The Upbound documentation describes these security artifacts for Official packages; a
successful run is the evidence that this organization-owned package supports the same registry
operations. See [Upbound package security](https://docs.upbound.io/manuals/marketplace/security-features/).

## Retry an interrupted publication

Dispatch `release.yaml` on `main` with the existing release tag:

```sh
gh workflow run release.yaml --ref main -f tag=v0.1.0
# The Make entry point dispatches the same validated workflow.
make publish RELEASE_TAG=v0.1.0
```

An explicit tag bypasses Release Please and cannot create a new release. Retries verify the signed
checkpoint and reuse preserved bytes. If upload was interrupted, missing files are recovered from
the original run's platform artifacts, not rebuilt. Zero-byte GitHub `starter` uploads can be removed
only for the matching expected asset; uploaded assets with different checksums are never replaced.

The recovery artifacts are retained for seven days. If those artifacts expire before a partial
release is completed, recovery stops. Restore the exact original artifacts through a reviewed
repair; do not replace a published version with a fresh build. A failure before the atomic checkpoint
was uploaded leaves no committed artifact inventory and can safely start a fresh build.

## Verify a download

Download `SHA256SUMS`, its `SHA256SUMS.sigstore.json` bundle, and the desired release assets. Verify
the inventory before checking file hashes:

```sh
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/TrogonStack/provider-upjet-scylladb/\.github/workflows/(release|publish)\.yaml@refs/heads/main$' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS
sha256sum --check SHA256SUMS
```

The public Upbound mirror carries the canonical index signatures, provenance and per-platform SBOM
attestations copied from GHCR, attached to the same subject digests. Use the immutable digest from the publication receipt for registry
verification and installation. The GitHub release also carries the signed checksum inventory and
its verification bundle for downloadable assets. The anonymous checks above verify public registry access.


## Registry policy checks

`make test-package-push` exercises the official Crossplane normalization and a real recursive copy
between owned loopback repositories. Its opaque evidence fixture covers the image index, both
platform manifests and nested referrers, without generating signing keys or using publishing
credentials. CI runs this check on both native architectures. The generic Make publisher and
moving-tag promotion shortcuts are disabled; `make publish` requires an explicit existing Git
release tag and dispatches the reviewed release workflow.
