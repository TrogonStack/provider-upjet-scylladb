"""Validate, preserve and publish versioned Crossplane release artifacts."""

import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import tarfile
import time
import urllib.request


REPOSITORY = "TrogonStack/provider-upjet-scylladb"
PACKAGE = "provider-upjet-scylladb"
ARCHITECTURES = {"amd64", "arm64"}
GHCR_REPOSITORY = "ghcr.io/trogonstack/crossplane/provider-upjet-scylladb/provider-upjet-scylladb"
UPBOUND_REPOSITORY = "xpkg.upbound.io/trogonstack/provider-upjet-scylladb"
DISTRIBUTIONS = {"ghcr.io/trogonstack": GHCR_REPOSITORY,
                 "xpkg.upbound.io/trogonstack": UPBOUND_REPOSITORY}
INDEX_MEDIA_TYPE = "application/vnd.oci.image.index.v1+json"
IDENTITY = r"^https://github\.com/TrogonStack/provider-upjet-scylladb/\.github/workflows/(release|publish)\.yaml@refs/heads/main$"


def failure_summary(stderr):
    codes = ("BLOB_UNKNOWN", "BLOB_UPLOAD_INVALID", "BLOB_UPLOAD_UNKNOWN", "DENIED", "DIGEST_INVALID",
             "MANIFEST_BLOB_UNKNOWN", "MANIFEST_INVALID", "MANIFEST_UNKNOWN", "NAME_INVALID", "NAME_UNKNOWN",
             "SIZE_INVALID", "TAG_INVALID", "TOOMANYREQUESTS", "UNAUTHORIZED", "UNSUPPORTED")
    found = [code for code in codes if re.search(r"\b" + code + r"\b", stderr, re.I)]
    details = ["registry=" + ",".join(found)] if found else []
    statuses = re.findall(r"\b(?:HTTP(?:/\d(?:\.\d)?)?|(?:response\s+)?status(?:\s+code)?)\s*[:=]?\s*([45]\d{2})\b", stderr, re.I)
    statuses += re.findall(r"\bunexpected status from (?:GET|HEAD|POST|PUT|PATCH|DELETE)\b[^\r\n]{0,4096}?:\s*([45]\d{2})(?=\s|$)", stderr, re.I)
    known = {"400", "401", "403", "404", "405", "408", "409", "412", "413", "415", "422", "429", "500", "502", "503", "504"}
    statuses = sorted(set(statuses) & known)
    if statuses:
        details.append("HTTP=" + ",".join(statuses))
    methods = re.findall(r"\b(GET|HEAD|POST|PUT|PATCH|DELETE)\s+(?:request\b|[^\w\s]?https?://)", stderr, re.I)
    if methods:
        details.append("method=" + ",".join(sorted({method.upper() for method in methods})))
    details.extend("resource=" + resource for resource in ("manifests", "blobs", "referrers")
                   if "/" + resource + "/" in stderr.lower())
    categories = {
        "unsupported-media-type": r"(?:unsupported|unknown|invalid|not supported).{0,64}(?:media|artifact)[ -]?type|(?:media|artifact)[ -]?type.{0,64}(?:unsupported|not supported|invalid)",
        "TLS": r"\bx509\b|\btls\b|certificate verify failed",
        "transport": r"\bdial (?:tcp|udp)\b|\b(?:timeout|timed out|connection refused|connection reset|network is unreachable|no such host|unexpected EOF|context deadline exceeded)\b",
        "authentication": r"\b(?:invalid_token|invalid_scope|insufficient_scope|authentication required|authorization failed)\b",
    }
    details.extend("category=" + category for category, pattern in categories.items() if re.search(pattern, stderr, re.I))
    return "; ".join(details) or "reason=unclassified"


def run(*args, env=None, cwd=None):
    result = subprocess.run(args, env=env, cwd=cwd, text=True, capture_output=True)
    if result.returncode:
        tool = Path(str(args[0])).name
        safe_tool = tool if tool in {"oras", "crane", "cosign", "gh", "git", "docker", "crossplane"} else "command"
        verbs = {"api", "release", "workflow", "run", "copy", "discover", "manifest", "push", "tag", "attach",
                 "digest", "sign", "attest", "verify", "verify-attestation", "sign-blob", "verify-blob",
                 "rev-parse", "merge-base", "port", "rm", "xpkg"}
        operation = safe_tool + (" " + args[1] if safe_tool != "command" and len(args) > 1 and args[1] in verbs else "")
        raise RuntimeError(f"Release operation failed: {operation} (exit {result.returncode}; {failure_summary(result.stderr)})")
    return result.stdout.strip()


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def digest(path):
    if path.is_symlink():
        raise ValueError("Release assets must be regular files")
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def tag_value(value):
    if not re.fullmatch(r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", value):
        raise ValueError("Expected a stable vMAJOR.MINOR.PATCH release tag")
    return value


def artifact_version(tag):
    return tag_value(tag)[1:]


def filename(value):
    if value in {"", ".", ".."} or Path(value).name != value or not re.fullmatch(r"[A-Za-z0-9._-]+", value):
        raise ValueError("Unexpected release asset name")
    return value


def resolve(tag):
    tag_value(tag)
    release = json.loads(run("gh", "api", f"repos/{REPOSITORY}/releases/tags/{tag}"))
    if release["draft"] or release["prerelease"] or release["tag_name"] != tag:
        raise ValueError("Publishing requires an existing published stable release")
    sha = run("git", "rev-parse", "--verify", f"refs/tags/{tag}^{{commit}}")
    if not re.fullmatch(r"[a-f0-9]{40}", sha):
        raise ValueError("Expected a full release commit")
    run("git", "merge-base", "--is-ancestor", sha, "refs/remotes/origin/main")
    names = {asset["name"] for asset in release["assets"] if asset["state"] == "uploaded"}
    reuse = "release-state.json" in names
    with Path(os.environ["GITHUB_OUTPUT"]).open("a") as output:
        output.write(f"sha={sha}\ntag={tag}\nreuse={'true' if reuse else 'false'}\n")


@contextmanager
def local_registry():
    image = "registry:2.8.3@sha256:a3d8aaa63ed8681a604f1dea0aa03f100d5895b6a58ace528858a7b332415373"
    container = run("docker", "run", "--rm", "-d", "-p", "127.0.0.1::5000", image)
    try:
        address = run("docker", "port", container, "5000/tcp")
        if not re.fullmatch(r"127\.0\.0\.1:[0-9]{1,5}", address):
            raise ValueError("Unexpected local registry address")
        local_http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        for attempt in range(75):
            try:
                with local_http.open(f"http://{address}/v2/", timeout=1):
                    break
            except OSError:
                if attempt == 74:
                    raise RuntimeError("Local package inspection registry did not become ready") from None
                time.sleep(0.2)
        yield address
    finally:
        run("docker", "rm", "--force", container)


def local_manifest(address, repository, reference):
    request = urllib.request.Request(f"http://{address}/v2/{repository}/manifests/{reference}",
        headers={"Accept": INDEX_MEDIA_TYPE + ", application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"})
    local_http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    with local_http.open(request, timeout=30) as response:
        raw = response.read()
        actual = "sha256:" + hashlib.sha256(raw).hexdigest()
        if response.headers.get("Docker-Content-Digest") != actual:
            raise ValueError("Registry content differs from its advertised manifest digest")
    return json.loads(raw), actual


def package_digest(path, crossplane):
    with local_registry() as address:
        digests = []
        # The official push propagates xpkg layer annotations before hashing. Raw tarball
        # digests do not identify the published manifest; inspect the CLI's actual output.
        for repository, tag in [("crossplane/first/provider", "0.0.0"),
                                ("crossplane/second/provider", "0.0.0"),
                                ("crossplane/second/provider", "9.8.7")]:
            run(crossplane, "xpkg", "push", "--package-files", str(path), f"{address}/{repository}:{tag}")
            _, actual = local_manifest(address, repository, tag)
            digests.append(actual)
        if len(set(digests)) != 1:
            raise ValueError("Normalized package identity depends on destination repository or tag")
        return digests[0]


def metadata(directory, arch, tag, sha, backend, crossplane="crossplane"):
    if arch not in ARCHITECTURES or not re.fullmatch(r"[a-f0-9]{40}", sha) or not re.fullmatch(r"[a-f0-9]{40}", backend):
        raise ValueError("Unexpected build identity")
    tag_value(tag)
    package = directory / f"{PACKAGE}-{tag}-linux_{arch}.xpkg"
    sbom = directory / f"{PACKAGE}-{tag}-linux_{arch}.spdx.json"
    with tarfile.open(package) as archive:
        images = json.load(archive.extractfile("manifest.json"))
        if len(images) != 1:
            raise ValueError("Expected one platform image per package")
        config = json.load(archive.extractfile(images[0]["Config"]))
        if config.get("os") != "linux" or config.get("architecture") != arch:
            raise ValueError("Package architecture does not match its build matrix")
    sbom_data = json.loads(sbom.read_text())
    if sbom_data.get("spdxVersion") != "SPDX-2.3" or not sbom_data.get("packages"):
        raise ValueError("Expected an SPDX 2.3 runtime SBOM")
    image_digest = package_digest(package, crossplane)
    write_json(directory / f"package-{arch}.json", {
        "architecture": arch, "tag": tag, "version": artifact_version(tag), "commit": sha, "backendCommit": backend,
        "manifestDigest": image_digest,
        "files": {package.name: digest(package), sbom.name: digest(sbom)},
    })


def validate_manifest(directory, manifest, tag, sha):
    if (manifest["tag"] != tag or manifest.get("version") != artifact_version(tag)
            or manifest["commit"] != sha or manifest["repository"] != REPOSITORY):
        raise ValueError("Release artifacts do not match the current tag commit")
    packages = manifest["packages"]
    if len(packages) != 2 or {p["architecture"] for p in packages} != ARCHITECTURES:
        raise ValueError("Expected exactly the amd64 and arm64 packages")
    if len({package["backendCommit"] for package in packages}) != 1:
        raise ValueError("Platform packages use different backend revisions")
    for package in packages:
        if (package["tag"] != tag or package.get("version") != artifact_version(tag)
                or package["commit"] != sha or not re.fullmatch(r"[a-f0-9]{40}", package["backendCommit"])):
            raise ValueError("Package build identity differs from its release")
        if not re.fullmatch(r"sha256:[a-f0-9]{64}", package["manifestDigest"]):
            raise ValueError("Invalid OCI package digest")
        expected = {f"{PACKAGE}-{tag}-linux_{package['architecture']}.xpkg",
                    f"{PACKAGE}-{tag}-linux_{package['architecture']}.spdx.json"}
        if set(package["files"]) != expected:
            raise ValueError("Unexpected package files")
        for name, expected_digest in package["files"].items():
            file = directory / filename(name)
            if not re.fullmatch(r"[a-f0-9]{64}", expected_digest) or digest(file) != expected_digest:
                raise ValueError("Release asset checksum mismatch")


def identity_flags():
    return ["--certificate-identity-regexp", IDENTITY,
            "--certificate-oidc-issuer", "https://token.actions.githubusercontent.com"]


def release_assets(tag):
    release = json.loads(run("gh", "api", f"repos/{REPOSITORY}/releases/tags/{tag}"))
    return {asset["name"] for asset in release["assets"] if asset["state"] == "uploaded"}


def upload_asset(tag, file):
    release = json.loads(run("gh", "api", f"repos/{REPOSITORY}/releases/tags/{tag}"))
    for asset in release["assets"]:
        if asset["name"] == file.name and asset["state"] != "uploaded":
            if asset["state"] != "starter" or asset["size"] != 0:
                raise ValueError("Incomplete nonempty release asset requires review")
            run("gh", "api", "--method", "DELETE", f"repos/{REPOSITORY}/releases/assets/{asset['id']}")
    run("gh", "release", "upload", tag, "--repo", REPOSITORY, str(file))


def download(tag, name, directory):
    run("gh", "release", "download", tag, "--repo", REPOSITORY,
        "--pattern", filename(name), "--dir", str(directory))


def collect(directory, tag, sha, reuse):
    directory.mkdir(parents=True, exist_ok=True)
    if reuse:
        download(tag, "release-state.json", directory)
        state = json.loads((directory / "release-state.json").read_text())
        if set(state) != {"release-manifest.json", "provenance.json", "SHA256SUMS", "SHA256SUMS.sigstore.json"}:
            raise ValueError("Unexpected signed checkpoint contents")
        for name, content in state.items():
            (directory / name).write_text(content)
        run("cosign", "verify-blob", "--bundle", str(directory / "SHA256SUMS.sigstore.json"),
            *identity_flags(), str(directory / "SHA256SUMS"))
        for name in ["release-manifest.json", "provenance.json"]:
            checksum_lines = (directory / "SHA256SUMS").read_text().splitlines()
            checksum_map = {line.split("  ", 1)[1]: line.split("  ", 1)[0] for line in checksum_lines}
            if checksum_map.get(name) != digest(directory / name):
                raise ValueError("Signed checkpoint metadata is corrupt")
        manifest = json.loads((directory / "release-manifest.json").read_text())
        if manifest.get("tag") != tag or manifest.get("commit") != sha or manifest.get("repository") != REPOSITORY:
            raise ValueError("Persisted release tag moved or artifacts belong to another commit")
        for key in ["runId", "runAttempt"]:
            if not re.fullmatch(r"[1-9][0-9]*", manifest[key]):
                raise ValueError("Unexpected build invocation")
        if not re.fullmatch(r"[a-f0-9]{40}", manifest["workflowCommit"]):
            raise ValueError("Unexpected workflow commit")
        original = json.loads(run("gh", "api", f"repos/{REPOSITORY}/actions/runs/{manifest['runId']}"))
        if (original["head_sha"] != manifest["workflowCommit"] or original["head_branch"] != "main"
                or original["event"] not in {"push", "workflow_dispatch"}
                or original["path"] != ".github/workflows/release.yaml"
                or original["repository"]["full_name"] != REPOSITORY):
            raise ValueError("Checkpoint does not identify a trusted build run")
        available = release_assets(tag)
        for package in manifest["packages"]:
            arch = package["architecture"]
            if arch not in ARCHITECTURES:
                raise ValueError("Unexpected checkpoint platform")
            for name in package["files"]:
                filename(name)
                if name in available:
                    download(tag, name, directory)
                else:
                    with tempfile.TemporaryDirectory(prefix="release-recovery-") as recovered:
                        run("gh", "run", "download", manifest["runId"], "--repo", REPOSITORY,
                            "--name", f"release-{manifest['runAttempt']}-{arch}", "--dir", recovered)
                        source = Path(recovered) / name
                        if source.is_symlink():
                            raise ValueError("Recovered release assets must be regular files")
                        shutil.copyfile(source, directory / name)
    else:
        packages = [json.loads((directory / f"package-{arch}.json").read_text()) for arch in sorted(ARCHITECTURES)]
        manifest = {"repository": REPOSITORY, "tag": tag, "version": artifact_version(tag), "commit": sha, "packages": packages,
                    "runId": os.environ["GITHUB_RUN_ID"], "runAttempt": os.environ["GITHUB_RUN_ATTEMPT"],
                    "workflowCommit": os.environ["GITHUB_SHA"]}
        write_json(directory / "release-manifest.json", manifest)
        provenance = {
            "buildDefinition": {
                "buildType": f"https://github.com/{REPOSITORY}/blob/main/.github/workflows/publish.yaml",
                "externalParameters": {"gitTag": tag, "version": artifact_version(tag), "platforms": ["linux/amd64", "linux/arm64"]},
                "internalParameters": {},
                "resolvedDependencies": [
                    {"uri": f"git+https://github.com/{REPOSITORY}", "digest": {"gitCommit": sha}},
                    {"uri": "git+https://github.com/TrogonStack/terraform-provider-scylladb",
                     "digest": {"gitCommit": packages[0]["backendCommit"]}},
                ],
            },
            "runDetails": {
                "builder": {"id": f"https://github.com/{REPOSITORY}/.github/workflows/publish.yaml@refs/heads/main"},
                "metadata": {"invocationId": f"https://github.com/{REPOSITORY}/actions/runs/{manifest['runId']}/attempts/{manifest['runAttempt']}"},
            },
        }
        write_json(directory / "provenance.json", provenance)
        files = [directory / name for package in manifest["packages"] for name in package["files"]]
        files += [directory / "release-manifest.json", directory / "provenance.json"]
        (directory / "SHA256SUMS").write_text("".join(f"{digest(file)}  {file.name}\n" for file in sorted(files)))
    validate_manifest(directory, manifest, tag, sha)
    expected = {line.split("  ", 1)[1]: line.split("  ", 1)[0]
                for line in (directory / "SHA256SUMS").read_text().splitlines()}
    required = {"release-manifest.json", "provenance.json"}
    required.update(name for package in manifest["packages"] for name in package["files"])
    if set(expected) != required:
        raise ValueError("Checksum inventory differs from the release inventory")
    for name, expected_digest in expected.items():
        if not re.fullmatch(r"[a-f0-9]{64}", expected_digest) or digest(directory / filename(name)) != expected_digest:
            raise ValueError("Persisted release inventory is corrupt")


def archive_release(directory, tag):
    checkpoint = directory / "release-state.json"
    if not checkpoint.exists():
        run("cosign", "sign-blob", "--yes", "--oidc-provider", "github-actions", "--bundle", str(directory / "SHA256SUMS.sigstore.json"), str(directory / "SHA256SUMS"))
        run("cosign", "verify-blob", "--bundle", str(directory / "SHA256SUMS.sigstore.json"),
            *identity_flags(), str(directory / "SHA256SUMS"))
        names = ["release-manifest.json", "provenance.json", "SHA256SUMS", "SHA256SUMS.sigstore.json"]
        write_json(checkpoint, {name: (directory / name).read_text() for name in names})
        # This single signed checkpoint is atomic and identifies recoverable build artifacts.
        upload_asset(tag, checkpoint)
    files = [directory / filename(line.split("  ", 1)[1])
             for line in (directory / "SHA256SUMS").read_text().splitlines()]
    files += [directory / "SHA256SUMS", directory / "SHA256SUMS.sigstore.json"]
    available = release_assets(tag)
    for file in files:
        if file.name in available:
            with tempfile.TemporaryDirectory(prefix="release-existing-") as existing:
                download(tag, file.name, Path(existing))
                if digest(Path(existing) / file.name) != digest(file):
                    raise ValueError("Refusing to replace a different existing release asset")
        else:
            upload_asset(tag, file)


def artifact_annotations(sha, version):
    return {"org.opencontainers.image.source": f"https://github.com/{REPOSITORY}",
            "org.opencontainers.image.revision": sha,
            "org.opencontainers.image.version": version}


def verify_index(manifest, packages, sha=None, version=None):
    expected = {p["architecture"]: p["manifestDigest"] for p in packages}
    entries = manifest.get("manifests", [])
    if len(entries) != len(expected):
        raise ValueError("Published index does not contain exactly the release packages")
    actual = {}
    for item in entries:
        platform = item.get("platform", {})
        if platform.get("os") != "linux" or platform.get("architecture") in actual:
            raise ValueError("Unexpected or duplicate published package platform")
        actual[platform.get("architecture")] = item.get("digest")
    if actual != expected:
        raise ValueError("Published tag differs from the preserved release artifacts")
    if sha is not None:
        if manifest.get("schemaVersion") != 2 or manifest.get("mediaType") != INDEX_MEDIA_TYPE:
            raise ValueError("Expected an OCI multi-platform package index")
        annotations = manifest.get("annotations", {})
        if any(annotations.get(key) != value for key, value in artifact_annotations(sha, version).items()):
            raise ValueError("Package source, revision or version annotations differ from its release")


@contextmanager
def staged_index(directory, manifest, crossplane):
    with local_registry() as address:
        repository = f"{address}/package"
        archives = [str(directory / f"{PACKAGE}-{manifest['tag']}-linux_{arch}.xpkg") for arch in sorted(ARCHITECTURES)]
        run(crossplane, "xpkg", "push", "--package-files", ",".join(archives), repository + ":normalized")
        original, _ = local_manifest(address, "package", "normalized")
        verify_index(original, manifest["packages"])
        args = ["oras", "manifest", "index", "create", "--plain-http"]
        for key, value in artifact_annotations(manifest["commit"], manifest["version"]).items():
            args += ["--annotation", key + "=" + value]
        args += [repository + ":ready"] + [package["manifestDigest"] for package in manifest["packages"]]
        run(*args)
        index, expected_digest = local_manifest(address, "package", "ready")
        verify_index(index, manifest["packages"], manifest["commit"], manifest["version"])
        yield repository + "@" + expected_digest, expected_digest


def probe_index(reference):
    result = subprocess.run(["crane", "manifest", reference], text=True, capture_output=True)
    if result.returncode == 0:
        return json.loads(result.stdout)
    if re.search(r"MANIFEST_UNKNOWN|NAME_UNKNOWN", result.stderr):
        return None
    raise RuntimeError("Registry lookup failed; refusing to treat an authentication or transport failure as an absent tag")


def check_artifact(reference, manifest, expected_digest, env=None):
    actual = json.loads(run("crane", "manifest", reference, env=env))
    verify_index(actual, manifest["packages"], manifest["commit"], manifest["version"])
    if run("crane", "digest", reference, env=env) != expected_digest:
        raise ValueError("Published OCI index digest differs from the canonical package")


def verify_evidence(reference, manifest, env=None):
    repository = reference.split("@", 1)[0]
    run("cosign", "verify", *identity_flags(), reference, env=env)
    run("cosign", "verify-attestation", *identity_flags(), "--type", "slsaprovenance1", reference, env=env)
    for package in manifest["packages"]:
        run("cosign", "verify-attestation", *identity_flags(), "--type", "spdxjson",
            repository + "@" + package["manifestDigest"], env=env)


def evidence_graph(reference, manifest, env=None, plain_http=False):
    repository, root = reference.split("@", 1)
    pending = [root] + [package["manifestDigest"] for package in manifest["packages"]]
    graph = {}
    while pending:
        subject = pending.pop()
        if subject in graph:
            continue
        args = ["oras", "discover", "--format", "json", "--depth", "1"]
        if plain_http:
            args += ["--plain-http"]
        data = json.loads(run(*args, repository + "@" + subject, env=env))
        referrers = data.get("referrers")
        if not isinstance(referrers, list):
            raise ValueError("Unexpected OCI referrer discovery response")
        digests = set()
        for item in referrers:
            value = item.get("digest", "")
            if not re.fullmatch(r"sha256:[a-f0-9]{64}", value):
                raise ValueError("Invalid OCI evidence descriptor")
            digests.add(value)
        graph[subject] = sorted(digests)
        pending += sorted(digests)
    return graph


def verify_graph(expected, actual):
    for subject, referrers in expected.items():
        if subject not in actual or not set(referrers).issubset(actual[subject]):
            raise ValueError("The destination is missing canonical package evidence")


def sign_canonical(reference, directory, manifest):
    run("cosign", "sign", "--yes", "--oidc-provider", "github-actions", "--new-bundle-format=true", reference)
    run("cosign", "attest", "--yes", "--oidc-provider", "github-actions", "--new-bundle-format=true",
        "--type", "slsaprovenance1", "--predicate", str(directory / "provenance.json"), reference)
    repository = reference.split("@", 1)[0]
    for package in manifest["packages"]:
        sbom = directory / next(name for name in package["files"] if name.endswith(".spdx.json"))
        run("cosign", "attest", "--yes", "--oidc-provider", "github-actions", "--new-bundle-format=true",
            "--type", "spdxjson", "--predicate", str(sbom), repository + "@" + package["manifestDigest"])
    verify_evidence(reference, manifest)


def publish(directory, registry, tag, crossplane):
    version = artifact_version(tag)
    if registry not in DISTRIBUTIONS:
        raise ValueError("Unexpected publication registry")
    repository = DISTRIBUTIONS[registry]
    manifest = json.loads((directory / "release-manifest.json").read_text())
    validate_manifest(directory, manifest, tag, manifest["commit"])
    reference = repository + ":" + version
    existing = probe_index(reference)
    if existing is not None:
        verify_index(existing, manifest["packages"], manifest["commit"], version)
    with staged_index(directory, manifest, crossplane) as (staged, expected_digest):
        immutable = repository + "@" + expected_digest
        if existing is not None:
            check_artifact(reference, manifest, expected_digest)
        if registry == "ghcr.io/trogonstack":
            if existing is None:
                run("oras", "copy", "--from-plain-http", staged, repository)
            check_artifact(immutable, manifest, expected_digest)
            sign_canonical(immutable, directory, manifest)
        else:
            canonical = GHCR_REPOSITORY + "@" + expected_digest
            check_artifact(canonical, manifest, expected_digest)
            verify_evidence(canonical, manifest)
            original_graph = evidence_graph(canonical, manifest)
            subjects = [expected_digest] + [package["manifestDigest"] for package in manifest["packages"]]
            if any(not original_graph.get(subject) for subject in subjects):
                raise ValueError("Canonical signature, provenance or platform SBOM referrers are missing")
            run("oras", "copy", "--recursive", canonical, repository)
            check_artifact(immutable, manifest, expected_digest)
            verify_graph(original_graph, evidence_graph(immutable, manifest))
            verify_evidence(immutable, manifest)
        latest = probe_index(reference)
        if latest is None:
            run("oras", "tag", immutable, version)
        else:
            verify_index(latest, manifest["packages"], manifest["commit"], version)
        check_artifact(reference, manifest, expected_digest)
        if registry == "xpkg.upbound.io/trogonstack":
            with tempfile.TemporaryDirectory(prefix="registry-check-") as empty:
                (Path(empty) / "config.json").write_text('{"auths":{}}\n')
                anonymous = dict(os.environ, DOCKER_CONFIG=empty)
                check_artifact(reference, manifest, expected_digest, env=anonymous)
                verify_graph(original_graph, evidence_graph(immutable, manifest, env=anonymous))
                verify_evidence(immutable, manifest, env=anonymous)
        write_json(directory / (registry.split("/")[0] + "-publication.json"),
                   {"reference": immutable, "gitTag": tag, "version": version, "commit": manifest["commit"]})


def test_evidence_copy():
    with local_registry() as address, tempfile.TemporaryDirectory(prefix="package-copy-") as work:
        directory = Path(work)
        source = address + "/crossplane/source/provider"
        destination = address + "/provider-native"
        packages = []
        for arch in sorted(ARCHITECTURES):
            config = directory / (arch + ".json")
            write_json(config, {"architecture": arch, "os": "linux", "rootfs": {"type": "layers", "diff_ids": []}})
            run("oras", "push", "--plain-http", "--image-spec", "v1.0", "--config",
                str(config) + ":application/vnd.oci.image.config.v1+json", source + ":" + arch)
            _, child = local_manifest(address, "crossplane/source/provider", arch)
            packages.append({"architecture": arch, "manifestDigest": child})
        sha = "a" * 40
        args = ["oras", "manifest", "index", "create", "--plain-http"]
        for key, value in artifact_annotations(sha, "0.1.0").items():
            args += ["--annotation", key + "=" + value]
        run(*args, source + ":0.1.0", *[package["manifestDigest"] for package in packages])
        index, root = local_manifest(address, "crossplane/source/provider", "0.1.0")
        verify_index(index, packages, sha, "0.1.0")
        time.sleep(1.1)
        run(*args, source + ":0.1.0", *[package["manifestDigest"] for package in packages])
        _, repeated = local_manifest(address, "crossplane/source/provider", "0.1.0")
        if repeated != root:
            raise ValueError("The canonical annotated index is not reproducible")
        proof = directory / "proof.json"
        write_json(proof, {"purpose": "opaque OCI evidence transport fixture"})
        for subject in [root] + [package["manifestDigest"] for package in packages]:
            run("oras", "attach", "--plain-http", "--artifact-type", "application/vnd.example.proof",
                source + "@" + subject, proof.name, cwd=directory)
        metadata = {"packages": packages}
        graph = evidence_graph(source + "@" + root, metadata, plain_http=True)
        subjects = [root] + [package["manifestDigest"] for package in packages]
        if any(not graph.get(subject) for subject in subjects):
            raise ValueError("The copy fixture did not attach evidence to every package subject")
        first_proof = graph[root][0]
        run("oras", "attach", "--plain-http", "--artifact-type", "application/vnd.example.proof",
            source + "@" + first_proof, proof.name, cwd=directory)
        graph = evidence_graph(source + "@" + root, metadata, plain_http=True)
        run("oras", "copy", "--recursive", "--from-plain-http", "--to-plain-http", source + "@" + root, destination)
        copied, actual = local_manifest(address, "provider-native", root)
        verify_index(copied, packages, sha, "0.1.0")
        if actual != root:
            raise ValueError("The registry copy changed the canonical index digest")
        target_graph = evidence_graph(destination + "@" + root, metadata, plain_http=True)
        if graph != target_graph:
            raise ValueError("The registry copy did not preserve index, platform and nested evidence")
        run("oras", "tag", "--plain-http", destination + "@" + root, "0.1.0")
        _, tagged = local_manifest(address, "provider-native", "0.1.0")
        if tagged != root:
            raise ValueError("The release tag does not identify the verified copied artifact")
        return root


def dispatch():
    tag = tag_value(os.environ.get("RELEASE_TAG", ""))
    run("gh", "workflow", "run", "release.yaml", "--repo", REPOSITORY, "--ref", "main", "-f", "tag=" + tag)


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("dispatch")
    resolve_args = sub.add_parser("resolve")
    resolve_args.add_argument("tag", type=tag_value)
    meta = sub.add_parser("metadata")
    meta.add_argument("directory", type=Path)
    meta.add_argument("architecture", choices=sorted(ARCHITECTURES))
    meta.add_argument("tag", type=tag_value)
    meta.add_argument("sha")
    meta.add_argument("--backend-revision", required=True)
    meta.add_argument("--crossplane", required=True)
    contract = sub.add_parser("test-package-push")
    contract.add_argument("package", type=Path)
    contract.add_argument("--crossplane", required=True)
    gather = sub.add_parser("collect")
    gather.add_argument("directory", type=Path)
    gather.add_argument("tag", type=tag_value)
    gather.add_argument("sha")
    gather.add_argument("--reuse", action="store_true")
    archive = sub.add_parser("archive")
    archive.add_argument("directory", type=Path)
    archive.add_argument("tag", type=tag_value)
    push = sub.add_parser("publish")
    push.add_argument("directory", type=Path)
    push.add_argument("registry")
    push.add_argument("tag", type=tag_value)
    push.add_argument("--crossplane", required=True)
    args = parser.parse_args()
    if args.command == "dispatch":
        dispatch()
    elif args.command == "resolve":
        resolve(args.tag)
    elif args.command == "metadata":
        metadata(args.directory, args.architecture, args.tag, args.sha, args.backend_revision, args.crossplane)
    elif args.command == "collect":
        collect(args.directory, args.tag, args.sha, args.reuse)
    elif args.command == "test-package-push":
        print("Normalized package manifest: " + package_digest(args.package, args.crossplane))
        print("Preserved package and evidence graph: " + test_evidence_copy())
    elif args.command == "archive":
        archive_release(args.directory, args.tag)
    else:
        publish(args.directory, args.registry, args.tag, args.crossplane)


if __name__ == "__main__":
    main()
