#!/bin/sh
set -eu

destination=$1
platform=$2
checkout=$3
shift 3
[ "$#" -gt 0 ] || { echo "A downstream provider patch is required" >&2; exit 1; }
hack_dir=$(cd "$(dirname "$0")" && pwd)
checksums=$hack_dir/terraform-SHA256SUMS
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

archive="terraform_${TERRAFORM_VERSION}_${platform}.zip"
checksum=$(awk -v file="$archive" '$2 == file { print $1 }' "$checksums")
[ -n "$checksum" ] || { echo "No pinned checksum for $archive" >&2; exit 1; }
cd "$work"
curl -fsSL --retry 3 "https://releases.hashicorp.com/terraform/$TERRAFORM_VERSION/$archive" -o "$archive"
if command -v sha256sum >/dev/null 2>&1; then
    printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c -
else
    printf '%s  %s\n' "$checksum" "$archive" | shasum -a 256 -c -
fi

mkdir src
git -C "$checkout" archive "$TERRAFORM_PROVIDER_COMMIT" -o "$work/upstream.tar"
tar -xf upstream.tar -C src
cd src
for downstream_patch do
    patch --batch -p1 < "$downstream_patch"
done
host_os=$(go env GOHOSTOS)
host_arch=$(go env GOHOSTARCH)
if [ "$platform" = "${host_os}_${host_arch}" ]; then
    GOOS="$host_os" GOARCH="$host_arch" go test -mod=readonly ./internal/provider -run '^TestGrantReadFromSeededState$' -count=1
    GOOS="$host_os" GOARCH="$host_arch" go test -mod=readonly ./scylladb -run '^TestSetTLS' -count=1
fi
plugin_dir="$destination/provider-mirror/registry.terraform.io/$TERRAFORM_PROVIDER_SOURCE/$TERRAFORM_PROVIDER_VERSION/$platform"
mkdir -p "$destination/bin" "$destination/licenses/retailnext-scylladb" "$plugin_dir"
CGO_ENABLED=0 GOOS="${platform%_*}" GOARCH="${platform#*_}" go build -mod=readonly -buildvcs=false -trimpath \
    -ldflags "-s -w -X main.version=${TERRAFORM_PROVIDER_VERSION}+crossplane" -o provider .
mv provider "$plugin_dir/terraform-provider-scylladb_v$TERRAFORM_PROVIDER_VERSION"
cp LICENSE "$destination/licenses/retailnext-scylladb/"
tar --exclude '*_test.go' -czf "$destination/licenses/retailnext-scylladb/source.tar.gz" \
    LICENSE main.go go.mod go.sum internal/provider scylladb
mkdir -p "$destination/licenses/terraform"
cp "$hack_dir/terraform-LICENSE" "$destination/licenses/terraform/LICENSE"
printf 'Terraform %s source: https://github.com/hashicorp/terraform/tree/v%s\n' \
    "$TERRAFORM_VERSION" "$TERRAFORM_VERSION" > "$destination/licenses/terraform/SOURCE"
unzip -oq "$work/$archive" terraform -d "$destination/bin"
