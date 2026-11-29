#!/bin/sh
set -eu

destination=$1
checkout=$2
shift 2
[ "$#" -gt 0 ] || { echo "A downstream provider patch is required" >&2; exit 1; }

mkdir -p "$destination"
git -C "$checkout" archive "$TERRAFORM_PROVIDER_COMMIT" -o "$destination/upstream.tar"
tar -xf "$destination/upstream.tar" -C "$destination"
rm "$destination/upstream.tar"
cd "$destination"
for downstream_patch do
    patch --batch -p1 < "$downstream_patch"
done
