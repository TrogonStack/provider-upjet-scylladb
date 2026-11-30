import importlib.util
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import tarfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("release", Path(__file__).parents[2] / "hack/release.py")
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)
TAG = "v0.1.0"
SHA = "a" * 40
WORKFLOW_SHA = "b" * 40
BACKEND = "c" * 40


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        self.workspace = tempfile.TemporaryDirectory()
        self.addCleanup(self.workspace.cleanup)
        self.root = Path(self.workspace.name)
        self.remote = {}
        self.starters = {}
        self.starter_sizes = {}
        self.calls = []
        self.anonymous_configs = []
        self.original = {}
        self.failed = False
        self.fail_upload = False
        self.reject_signature = False
        self.reject_registry_signature = False
        self.reject_ancestor = False
        self.missing_evidence = False
        self.copy_calls = 0
        stage = patch.object(release, "staged_index").start()
        stage.return_value.__enter__.return_value = ("127.0.0.1:5000/package@sha256:" + "3" * 64, "sha256:" + "3" * 64)
        self.addCleanup(patch.stopall)
        patch.dict(os.environ, GITHUB_RUN_ID="101", GITHUB_RUN_ATTEMPT="1", GITHUB_SHA=WORKFLOW_SHA).start()
        patch.object(release, "run", side_effect=self.fake_run).start()
        for arch, digit in [("amd64", "1"), ("arm64", "2")]:
            package = f"{release.PACKAGE}-{TAG}-linux_{arch}.xpkg"
            sbom = f"{release.PACKAGE}-{TAG}-linux_{arch}.spdx.json"
            files = {package: f"package-{arch}".encode(), sbom: json.dumps({"arch": arch}).encode()}
            self.original[arch] = files
            for name, content in files.items():
                (self.root / name).write_bytes(content)
            release.write_json(self.root / f"package-{arch}.json", {
                "architecture": arch, "tag": TAG, "version": "0.1.0", "commit": SHA, "backendCommit": BACKEND,
                "manifestDigest": "sha256:" + digit * 64,
                "files": {name: release.digest(self.root / name) for name in files},
            })

    def fake_run(self, *args, env=None):
        self.calls.append(args)
        if env is not None:
            config = Path(env["DOCKER_CONFIG"]) / "config.json"
            self.anonymous_configs.append(json.loads(config.read_text()))
        if args[:2] == ("cosign", "sign-blob"):
            Path(args[args.index("--bundle") + 1]).write_text('{"signed":true}\n')
            return ""
        if args[:2] == ("cosign", "verify-blob"):
            if self.reject_signature:
                raise RuntimeError("signature rejected")
            return ""
        if args[0] == "cosign":
            if args[1] == "verify" and self.reject_registry_signature:
                raise RuntimeError("registry signature rejected")
            return ""
        if args[:2] == ("crane", "manifest"):
            return json.dumps(self.index())
        if args[:2] == ("oras", "copy"):
            self.copy_calls += 1
            return ""
        if args[:2] in {("oras", "tag"), ("gh", "workflow")}:
            return ""
        if args[:2] == ("oras", "discover"):
            subject = args[-1].rsplit("@", 1)[1]
            graph = {"sha256:" + "3" * 64: ["4", "5"],
                     "sha256:" + "1" * 64: ["6"], "sha256:" + "2" * 64: ["7"]}
            values = graph.get(subject, [])
            if self.missing_evidence and args[-1].startswith(release.UPBOUND_REPOSITORY):
                values = []
            return json.dumps({"referrers": [{"digest": "sha256:" + value * 64} for value in values]})
        if args[:2] == ("crossplane", "xpkg"):
            return ""
        if args[:3] == ("gh", "release", "upload"):
            file = Path(args[-1])
            if self.fail_upload and file.name != "release-state.json" and not self.failed:
                self.failed = True
                raise RuntimeError("interrupted asset upload")
            if file.name in self.remote:
                raise RuntimeError("existing asset collision")
            self.remote[file.name] = file.read_bytes()
            return ""
        if args[:3] == ("gh", "release", "download"):
            name = args[args.index("--pattern") + 1]
            (Path(args[args.index("--dir") + 1]) / name).write_bytes(self.remote[name])
            return ""
        if args[:3] == ("gh", "run", "download"):
            arch = args[args.index("--name") + 1].split("-")[-1]
            target = Path(args[args.index("--dir") + 1])
            for name, content in self.original[arch].items():
                (target / name).write_bytes(content)
            return ""
        if args[:4] == ("gh", "api", "--method", "DELETE"):
            asset_id = int(args[-1].rsplit("/", 1)[1])
            self.starters = {name: value for name, value in self.starters.items() if value != asset_id}
            return ""
        if args[:2] == ("gh", "api"):
            if "/actions/runs/" in args[2]:
                return json.dumps({"head_sha": WORKFLOW_SHA, "head_branch": "main", "event": "push",
                                   "path": ".github/workflows/release.yaml", "repository": {"full_name": release.REPOSITORY}})
            return json.dumps({"assets": ([{"name": name, "state": "uploaded"} for name in self.remote] +
                                           [{"name": name, "state": "starter", "size": self.starter_sizes.get(name, 0), "id": value} for name, value in self.starters.items()]),
                               "draft": False, "prerelease": False, "tag_name": TAG})
        if args[:2] == ("crane", "digest"):
            if "--tarball" not in args:
                return "sha256:" + "3" * 64
            return "sha256:" + ("1" if "amd64" in args[-1] else "2") * 64
        if args[:3] == ("git", "rev-parse", "--verify"):
            return SHA
        if args[:2] == ("git", "merge-base"):
            if self.reject_ancestor:
                raise RuntimeError("release commit is not an ancestor")
            return ""
        raise AssertionError(args)

    def index(self):
        return {"schemaVersion": 2, "mediaType": release.INDEX_MEDIA_TYPE,
                "annotations": release.artifact_annotations(SHA, "0.1.0"), "manifests": [
            {"digest": "sha256:" + digit * 64, "platform": {"os": "linux", "architecture": arch}}
            for arch, digit in [("amd64", "1"), ("arm64", "2")]
        ]}

    def probe(self, stderr="", index=None):
        if stderr:
            return subprocess.CompletedProcess([], 1, "", stderr)
        return subprocess.CompletedProcess([], 0, json.dumps(index or self.index()), "")

    def archive(self):
        release.collect(self.root, TAG, SHA, False)
        release.archive_release(self.root, TAG)

    def test_distribution_paths_and_artifact_versions_are_explicit(self):
        self.assertEqual(release.artifact_version(TAG), "0.1.0")
        self.assertEqual(release.GHCR_REPOSITORY,
                         "ghcr.io/trogonstack/crossplane/provider-upjet-scylladb/provider-upjet-scylladb")
        self.assertEqual(release.UPBOUND_REPOSITORY, "xpkg.upbound.io/trogonstack/provider-upjet-scylladb")
        release.collect(self.root, TAG, SHA, False)
        with patch.object(release.subprocess, "run", return_value=self.probe("MANIFEST_UNKNOWN")):
            release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        receipt = json.loads((self.root / "ghcr.io-publication.json").read_text())
        self.assertEqual(receipt["version"], "0.1.0")
        self.assertEqual(receipt["gitTag"], TAG)
        self.assertIn(("oras", "tag", receipt["reference"], "0.1.0"), self.calls)

    def test_package_version_cannot_disagree_with_its_git_release(self):
        path = self.root / "package-amd64.json"
        metadata = json.loads(path.read_text())
        metadata["version"] = "0.2.0"
        release.write_json(path, metadata)
        with self.assertRaisesRegex(ValueError, "identity differs"):
            release.collect(self.root, TAG, SHA, False)

    def test_unannotated_existing_package_is_not_modified(self):
        release.collect(self.root, TAG, SHA, False)
        index = self.index()
        index.pop("annotations")
        with patch.object(release.subprocess, "run", return_value=self.probe(index=index)):
            with self.assertRaisesRegex(ValueError, "annotations"):
                release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any(call[:2] in {("oras", "copy"), ("cosign", "sign")} for call in self.calls))

    def test_existing_index_with_different_digest_is_not_replaced(self):
        release.collect(self.root, TAG, SHA, False)
        def different_digest(*args, env=None):
            if args[:2] == ("crane", "digest"):
                return "sha256:" + "9" * 64
            return self.fake_run(*args, env=env)
        with patch.object(release, "run", side_effect=different_digest):
            with patch.object(release.subprocess, "run", return_value=self.probe()):
                with self.assertRaisesRegex(ValueError, "index digest differs"):
                    release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any(call[:2] in {("oras", "copy"), ("cosign", "sign")} for call in self.calls))

    def test_mirror_copies_existing_evidence_without_generating_new_signatures(self):
        release.collect(self.root, TAG, SHA, False)
        with patch.object(release.subprocess, "run", return_value=self.probe()):
            release.publish(self.root, "xpkg.upbound.io/trogonstack", TAG, "crossplane")
        self.assertIn(("oras", "copy", "--recursive", release.GHCR_REPOSITORY + "@sha256:" + "3" * 64,
                       release.UPBOUND_REPOSITORY), self.calls)
        self.assertFalse(any(call[:2] in {("cosign", "sign"), ("cosign", "attest")} for call in self.calls))

    def test_incomplete_evidence_copy_cannot_publish_a_release_tag(self):
        release.collect(self.root, TAG, SHA, False)
        self.missing_evidence = True
        with patch.object(release.subprocess, "run", return_value=self.probe("MANIFEST_UNKNOWN")):
            with self.assertRaisesRegex(ValueError, "missing canonical"):
                release.publish(self.root, "xpkg.upbound.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any(call[:2] == ("oras", "tag") for call in self.calls))
        self.assertFalse((self.root / "xpkg.upbound.io-publication.json").exists())

    def test_dispatch_uses_the_reviewed_workflow_and_validated_git_tag(self):
        with patch.dict(os.environ, RELEASE_TAG=TAG):
            release.dispatch()
        self.assertIn(("gh", "workflow", "run", "release.yaml", "--repo", release.REPOSITORY,
                       "--ref", "main", "-f", "tag=" + TAG), self.calls)
        with patch.dict(os.environ, RELEASE_TAG="main"):
            with self.assertRaises(ValueError):
                release.dispatch()

    def test_identity_matches_only_trusted_main_workflows(self):
        for workflow in ["release", "publish"]:
            self.assertRegex(f"https://github.com/{release.REPOSITORY}/.github/workflows/{workflow}.yaml@refs/heads/main", release.IDENTITY)
        for identity in [f"https://github.com/{release.REPOSITORY}/.github/workflows/test.yaml@refs/heads/main",
                         f"https://github.com/{release.REPOSITORY}/.github/workflows/publish.yaml@refs/heads/topic",
                         "https://github.com/another/provider/.github/workflows/publish.yaml@refs/heads/main"]:
            self.assertIsNone(re.fullmatch(release.IDENTITY, identity))

    def test_rejects_unsafe_tags_and_asset_paths(self):
        for tag in ["main", "v01.0.0", "v0.1.0; command", "v0.1.0\n", "v0.1.0-rc1"]:
            with self.assertRaises(ValueError):
                release.tag_value(tag)
        for name in ["..", "../payload", "/payload", "*.xpkg"]:
            with self.assertRaises(ValueError):
                release.filename(name)

    def test_partial_upload_recovers_original_bytes_without_rebuild(self):
        self.fail_upload = True
        with self.assertRaisesRegex(RuntimeError, "interrupted"):
            self.archive()
        self.assertEqual(set(self.remote), {"release-state.json"})
        retry = self.root / "retry"
        release.collect(retry, TAG, SHA, True)
        release.archive_release(retry, TAG)
        for files in self.original.values():
            for name, content in files.items():
                self.assertEqual(self.remote[name], content)
        self.assertTrue(any(call[:3] == ("gh", "run", "download") for call in self.calls))
        self.assertEqual(sum(call[:2] == ("cosign", "sign-blob") for call in self.calls), 1)
        release.archive_release(retry, TAG)

    def test_zero_byte_starter_assets_are_recovered_without_replacing_uploaded_assets(self):
        self.starters["release-state.json"] = 1
        self.starters["unrelated.json"] = 2
        output = self.root / "outputs"
        with patch.dict(os.environ, GITHUB_OUTPUT=str(output)):
            release.resolve(TAG)
        self.assertIn("reuse=false", output.read_text())
        self.archive()
        self.assertEqual(self.starters, {"unrelated.json": 2})
        payload = next(name for name in self.remote if name.endswith(".xpkg"))
        del self.remote[payload]
        self.starters[payload] = 3
        retry = self.root / "retry"
        release.collect(retry, TAG, SHA, True)
        release.archive_release(retry, TAG)
        self.assertEqual(self.starters, {"unrelated.json": 2})
        self.assertIn(payload, self.remote)

    def test_retry_rejects_moved_tag_before_recovery(self):
        self.archive()
        before = len(self.calls)
        with self.assertRaisesRegex(ValueError, "moved"):
            release.collect(self.root / "retry", TAG, "d" * 40, True)
        self.assertFalse(any(call[:3] == ("gh", "run", "download") for call in self.calls[before:]))

    def test_retry_rejects_invalid_signature_before_recovery(self):
        self.archive()
        self.reject_signature = True
        before = len(self.calls)
        with self.assertRaisesRegex(RuntimeError, "signature rejected"):
            release.collect(self.root / "retry", TAG, SHA, True)
        self.assertFalse(any(call[:3] == ("gh", "run", "download") for call in self.calls[before:]))

    def test_retry_rejects_corrupt_release_asset(self):
        self.archive()
        name = next(name for name in self.remote if name.endswith(".xpkg"))
        self.remote[name] = b"different package"
        with self.assertRaisesRegex(ValueError, "checksum"):
            release.collect(self.root / "retry", TAG, SHA, True)

    def test_retry_rejects_tampered_checkpoint_metadata(self):
        self.archive()
        state = json.loads(self.remote["release-state.json"])
        manifest = json.loads(state["release-manifest.json"])
        manifest["runId"] = "999"
        state["release-manifest.json"] = json.dumps(manifest)
        self.remote["release-state.json"] = json.dumps(state).encode()
        with self.assertRaisesRegex(ValueError, "checkpoint metadata"):
            release.collect(self.root / "retry", TAG, SHA, True)

    def test_published_index_must_preserve_both_platform_digests(self):
        packages = [json.loads((self.root / f"package-{arch}.json").read_text()) for arch in ["amd64", "arm64"]]
        index = {"manifests": [{"digest": p["manifestDigest"], "platform": {"os": "linux", "architecture": p["architecture"]}} for p in packages]}
        release.verify_index(index, packages)
        index["manifests"][0]["digest"] = "sha256:" + "f" * 64
        with self.assertRaisesRegex(ValueError, "differs"):
            release.verify_index(index, packages)

    def test_registry_auth_failure_never_becomes_push(self):
        release.collect(self.root, TAG, SHA, False)
        failure = subprocess.CompletedProcess([], 1, "", "UNAUTHORIZED")
        with patch.object(release.subprocess, "run", return_value=failure):
            with self.assertRaisesRegex(RuntimeError, "authentication or transport"):
                release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any("xpkg" in call for call in self.calls))

    def test_unstructured_registry_errors_never_become_push(self):
        release.collect(self.root, TAG, SHA, False)
        for error in ["GET token endpoint: 404 Not Found", "connection reset", "UNAUTHORIZED: access denied"]:
            with self.subTest(error=error):
                with patch.object(release.subprocess, "run", return_value=self.probe(error)):
                    with self.assertRaisesRegex(RuntimeError, "authentication or transport"):
                        release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any(call[:2] == ("crossplane", "xpkg") for call in self.calls))
        self.assertFalse(any(call[:2] == ("cosign", "sign") for call in self.calls))

    def test_structured_missing_manifest_publishes_then_verifies(self):
        release.collect(self.root, TAG, SHA, False)
        with patch.object(release.subprocess, "run", return_value=self.probe("MANIFEST_UNKNOWN: manifest not found")):
            release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        pushes = [call for call in self.calls if call[:2] == ("oras", "copy")]
        self.assertEqual(len(pushes), 1)
        self.assertIn("--from-plain-http", pushes[0])
        self.assertEqual(pushes[0][-1], release.GHCR_REPOSITORY)
        self.assertTrue((self.root / "ghcr.io-publication.json").exists())
        self.assertTrue(any(call[:2] == ("cosign", "verify-attestation") for call in self.calls))

    def test_different_existing_index_is_not_overwritten_or_signed(self):
        release.collect(self.root, TAG, SHA, False)
        index = self.index()
        index["manifests"][0]["digest"] = "sha256:" + "f" * 64
        with patch.object(release.subprocess, "run", return_value=self.probe(index=index)):
            with self.assertRaisesRegex(ValueError, "differs"):
                release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse(any(call[:2] in {("crossplane", "xpkg"), ("cosign", "sign")} for call in self.calls))
        self.assertFalse((self.root / "ghcr.io-publication.json").exists())

    def test_upbound_anonymous_checks_use_explicit_empty_auth_config(self):
        release.collect(self.root, TAG, SHA, False)
        with patch.object(release.subprocess, "run", return_value=self.probe()):
            with patch.dict(os.environ, REGISTRY_AUTH_FILE="unused-container-auth.json"):
                release.publish(self.root, "xpkg.upbound.io/trogonstack", TAG, "crossplane")
        self.assertGreaterEqual(len(self.anonymous_configs), 5)
        self.assertTrue(all(config == {"auths": {}} for config in self.anonymous_configs))
        receipt = json.loads((self.root / "xpkg.upbound.io-publication.json").read_text())
        self.assertEqual(receipt["reference"], release.UPBOUND_REPOSITORY + "@sha256:" + "3" * 64)

    def test_signature_failure_does_not_write_success_receipt(self):
        release.collect(self.root, TAG, SHA, False)
        self.reject_registry_signature = True
        with patch.object(release.subprocess, "run", return_value=self.probe()):
            with self.assertRaisesRegex(RuntimeError, "signature rejected"):
                release.publish(self.root, "ghcr.io/trogonstack", TAG, "crossplane")
        self.assertFalse((self.root / "ghcr.io-publication.json").exists())

    def test_duplicate_or_non_linux_platforms_are_rejected(self):
        packages = [json.loads((self.root / f"package-{arch}.json").read_text()) for arch in ["amd64", "arm64"]]
        for field, value in [("architecture", "amd64"), ("os", "windows")]:
            with self.subTest(field=field):
                index = self.index()
                index["manifests"][1]["platform"][field] = value
                with self.assertRaisesRegex(ValueError, "Unexpected or duplicate"):
                    release.verify_index(index, packages)

    def test_nonempty_incomplete_asset_is_not_deleted_or_overwritten(self):
        payload = next(name for name in self.original["amd64"] if name.endswith(".xpkg"))
        self.starters[payload] = 1
        self.starter_sizes[payload] = 12
        with self.assertRaisesRegex(ValueError, "requires review"):
            release.upload_asset(TAG, self.root / payload)
        self.assertEqual(self.starters, {payload: 1})
        self.assertFalse(any(call[:4] == ("gh", "api", "--method", "DELETE") for call in self.calls))
        self.assertFalse(any(call[:3] == ("gh", "release", "upload") for call in self.calls))

    def test_existing_uploaded_bytes_are_never_replaced(self):
        self.archive()
        name = next(name for name in self.remote if name.endswith(".xpkg"))
        self.remote[name] = b"different existing bytes"
        before = dict(self.remote)
        with self.assertRaisesRegex(ValueError, "Refusing to replace"):
            release.archive_release(self.root, TAG)
        self.assertEqual(self.remote, before)

    def test_unpublished_or_different_release_is_rejected_before_git_resolution(self):
        for fields in [{"draft": True}, {"prerelease": True}, {"tag_name": "v0.2.0"}]:
            with self.subTest(fields=fields):
                def response(*args, env=None):
                    value = json.loads(self.fake_run(*args, env=env))
                    return json.dumps({**value, **fields})
                before = len(self.calls)
                with patch.object(release, "run", side_effect=response):
                    with self.assertRaisesRegex(ValueError, "existing published stable release"):
                        release.resolve(TAG)
                self.assertFalse(any(call[0] == "git" for call in self.calls[before:]))

    def test_release_commit_outside_main_is_rejected(self):
        output = self.root / "outputs"
        self.reject_ancestor = True
        with patch.dict(os.environ, GITHUB_OUTPUT=str(output)):
            with self.assertRaisesRegex(RuntimeError, "not an ancestor"):
                release.resolve(TAG)
        self.assertFalse(output.exists())

    def test_platform_package_metadata_checks_real_archive_configuration(self):
        package = self.root / f"{release.PACKAGE}-{TAG}-linux_amd64.xpkg"
        with tarfile.open(package, "w") as archive:
            for name, value in [("manifest.json", [{"Config": "config.json"}]),
                                ("config.json", {"os": "linux", "architecture": "arm64"})]:
                content = json.dumps(value).encode()
                member = tarfile.TarInfo(name)
                member.size = len(content)
                archive.addfile(member, io.BytesIO(content))
        with self.assertRaisesRegex(ValueError, "architecture"):
            release.metadata(self.root, "amd64", TAG, SHA, BACKEND)

    def test_platforms_with_different_backend_revisions_are_rejected(self):
        path = self.root / "package-arm64.json"
        package = json.loads(path.read_text())
        package["backendCommit"] = "d" * 40
        release.write_json(path, package)
        with self.assertRaisesRegex(ValueError, "different backend revisions"):
            release.collect(self.root, TAG, SHA, False)


class ReleaseDiagnosticTests(unittest.TestCase):
    def setUp(self):
        self.workspace = tempfile.TemporaryDirectory()
        self.addCleanup(self.workspace.cleanup)
        self.root = Path(self.workspace.name)
        self.script = Path(__file__).parents[2] / "hack/release.py"
        for tool in ("gh", "oras"):
            stub = self.root / tool
            stub.write_text(f"#!{sys.executable}\nimport os, sys\nsys.stderr.write(os.environ['RELEASE_STUB_STDERR'])\nsys.exit(1)\n")
            stub.chmod(0o755)
        self.sentinel = "private-diagnostic-sentinel"
        self.environment = {**os.environ, "PATH": str(self.root) + os.pathsep + os.environ.get("PATH", ""),
                            "RELEASE_TAG": TAG}

    def dispatch(self, stderr):
        return subprocess.run([sys.executable, "-B", str(self.script), "dispatch"],
                              env={**self.environment, "RELEASE_STUB_STDERR": stderr},
                              capture_output=True, text=True)

    def test_cli_preserves_allowlisted_registry_errors_without_raw_stderr(self):
        for code in ("DENIED", "UNAUTHORIZED", "UNSUPPORTED", "MANIFEST_INVALID", "BLOB_UNKNOWN", "MANIFEST_UNKNOWN", "NAME_UNKNOWN", "denied", "unauthorized", "unsupported"):
            with self.subTest(code=code):
                result = self.dispatch(f"{code}: credential={self.sentinel}\n")
                self.assertNotEqual(result.returncode, 0)
                self.assertTrue("registry=" + code.upper() in result.stderr, "Safe registry code missing")
                self.assertTrue(self.sentinel not in result.stdout + result.stderr, "Raw diagnostic data leaked")

    def test_cli_preserves_safe_status_and_error_categories(self):
        cases = [("unexpected status from POST request to https://registry.example/v2/example/blobs/uploads/: 403 Forbidden " + self.sentinel, "HTTP=403"),
                 ("response status code 415: " + self.sentinel, "HTTP=415"),
                 ("HTTP/1.1 403 Forbidden " + self.sentinel, "HTTP=403"),
                 ("unsupported artifact media type " + self.sentinel, "category=unsupported-media-type"),
                 ("x509: certificate signed by unknown authority " + self.sentinel, "category=TLS"),
                 ("dial tcp: connection refused " + self.sentinel, "category=transport")]
        for stderr, expected in cases:
            with self.subTest(category=expected):
                result = self.dispatch(stderr)
                self.assertNotEqual(result.returncode, 0)
                self.assertTrue(expected in result.stderr, "Safe error category missing")
                self.assertTrue(self.sentinel not in result.stdout + result.stderr, "Raw diagnostic data leaked")

    def test_cli_reports_safe_request_method_and_resource_class(self):
        result = self.dispatch("unexpected status from POST request to https://registry.example/v2/" +
                               self.sentinel + "/blobs/uploads/: 403 Forbidden")
        self.assertNotEqual(result.returncode, 0)
        for expected in ("HTTP=403", "method=POST", "resource=blobs"):
            self.assertTrue(expected in result.stderr, "Safe request classification missing")
        self.assertTrue(self.sentinel not in result.stdout + result.stderr, "Request URL leaked")

    def test_cli_unknown_stderr_remains_private(self):
        result = self.dispatch(self.sentinel)
        self.assertNotEqual(result.returncode, 0)
        self.assertTrue("reason=unclassified" in result.stderr, "Unknown-error fallback missing")
        self.assertTrue(self.sentinel not in result.stdout + result.stderr, "Raw diagnostic data leaked")

    def test_subprocess_failure_never_echoes_arbitrary_arguments(self):
        driver = ("import importlib.util, os; "
                  "s=importlib.util.spec_from_file_location('release', os.environ['RELEASE_SCRIPT']); "
                  "m=importlib.util.module_from_spec(s); s.loader.exec_module(m); "
                  "m.run('oras', 'copy', os.environ['RELEASE_STUB_ARGUMENT'])")
        result = subprocess.run([sys.executable, "-B", "-c", driver], capture_output=True, text=True,
                                env={**self.environment, "RELEASE_SCRIPT": str(self.script),
                                     "RELEASE_STUB_ARGUMENT": self.sentinel, "RELEASE_STUB_STDERR": "DENIED"})
        self.assertNotEqual(result.returncode, 0)
        self.assertTrue("oras copy" in result.stderr, "Safe operation name missing")
        self.assertTrue(self.sentinel not in result.stdout + result.stderr, "Command argument leaked")


class ReleaseToolTests(unittest.TestCase):
    def setUp(self):
        workspace = tempfile.TemporaryDirectory()
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name)
        shutil.copyfile(Path(__file__).parents[2] / "Makefile", self.root / "Makefile")
        (self.root / "upstream").mkdir()
        (self.root / "upstream/REVISION").write_text("a" * 40 + "\n")

    def make(self, *variables):
        return subprocess.run(["make", "-s", "release-tools", *variables],
                              cwd=self.root, text=True, capture_output=True)

    def test_missing_build_submodule_fails_before_publication(self):
        result = self.make()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("make submodules", result.stderr)

    def test_release_tools_requires_an_executable_cli(self):
        cli = self.root / "crossplane"
        cli.write_text("#!/bin/sh\nexit 0\n")
        result = self.make(f"CROSSPLANE_CLI={cli}")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Crossplane CLI", result.stderr)

    def test_release_tools_accepts_an_available_cli(self):
        cli = self.root / "crossplane"
        cli.write_text("#!/bin/sh\nexit 0\n")
        cli.chmod(0o755)
        result = self.make(f"CROSSPLANE_CLI={cli}")
        self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    unittest.main()
