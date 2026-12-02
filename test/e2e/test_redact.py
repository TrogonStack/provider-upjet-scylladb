import base64
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

from redact import redact


class DiagnosticsRedactionTest(unittest.TestCase):
    def run_failed_collection(self, invalid_input):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            value = os.urandom(24).hex()
            fixture = root / "backend" / "test" / "integration"
            fixture.mkdir(parents=True)
            (fixture / "fixture.sh").write_text("#!/bin/sh\nexit 0\n")
            package = root / "provider.xpkg"
            package.touch()
            receipt = root / "work"
            scripts = {
                "git": "import sys\nfrom pathlib import Path\nsys.stdout.buffer.write((Path(sys.argv[2])/'test/integration/fixture.sh').read_bytes())\n",
                "kind": "import sys\nfrom pathlib import Path\n"
                        "if sys.argv[1] != 'create': sys.exit(0)\n"
                        "config=Path(sys.argv[sys.argv.index('--kubeconfig')+1])\n"
                        "config.touch()\n"
                        "work=config.parent\n"
                        "Path(" + repr(str(receipt)) + ").write_text(str(work))\n"
                        "auth=work/'database'/'auth'\n"
                        "auth.mkdir(parents=True)\n"
                        + ("(auth/'password').symlink_to(auth/'missing')\n" if invalid_input else "(auth/'password').write_text(" + repr(value) + ")\n")
                        + "sys.exit(7)\n",
                "kubectl": "import sys\n"
                           "if 'pods' in sys.argv and 'name' in sys.argv: print('pod/example')\n"
                           "else: print('ordinary diagnostic ' + " + repr(value) + ")\n",
            }
            for name, body in scripts.items():
                path = root / name
                path.write_text("#!/usr/bin/env python3\n" + body)
                path.chmod(0o700)
            environment = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"], KIND=str(root / "kind"),
                               KUBECTL=str(root / "kubectl"), HELM=str(root / "unused"), CROSSPLANE_CLI=str(root / "unused"),
                               E2E_PACKAGE=str(package), E2E_FIXTURES=str(root / "backend"))
            runner = Path(__file__).with_name("run.sh")
            result = subprocess.run(["bash", str(runner), "scylla", "password"], env=environment, capture_output=True)
            self.assertTrue(receipt.is_file(), "runner fixture did not reach owned cluster failure")
            artifact_dir = runner.resolve().parents[2] / "_output" / "e2e" / Path(receipt.read_text()).name
            try:
                self.assertTrue(result.returncode != 0, "diagnostic cleanup hid the original failure")
                self.assertTrue(value.encode() not in result.stdout + result.stderr, "runner emitted unfiltered credentials")
                artifact = artifact_dir / "diagnostics.log"
                if invalid_input:
                    self.assertTrue(not artifact.exists(), "failed redaction retained a diagnostic artifact")
                    self.assertTrue(b"Cannot safely collect diagnostics" in result.stderr, "redaction failure was not reported")
                else:
                    contents = artifact.read_bytes()
                    self.assertTrue(value.encode() not in contents and b"[REDACTED]" in contents, "runner wrote unfiltered credentials")
            finally:
                shutil.rmtree(artifact_dir)

    def test_runner_redacts_before_emitting_or_writing_diagnostics(self):
        self.run_failed_collection(False)

    def test_runner_discards_artifacts_when_redaction_fails(self):
        self.run_failed_collection(True)

    def test_failed_lifecycle_does_not_emit_raw_resource_conditions(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            value = os.urandom(24).hex()
            kubectl = root / "kubectl"
            kubectl.write_text("#!/usr/bin/env python3\nimport sys\nif 'create' in sys.argv: sys.exit(1)\nif 'get' in sys.argv: print(" + repr(value) + ")\n")
            kubectl.chmod(0o700)
            docker = root / "docker"
            docker.write_text("#!/bin/sh\nexit 0\n")
            docker.chmod(0o700)
            environment = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"], KUBECTL=str(kubectl),
                               TEST_KUBECONFIG=str(root / "kubeconfig"), TEST_NAMESPACE="tests", PROVIDER_CONFIG="database",
                               KEYSPACE="example", CQL_CONTAINER="fixture", CQL_ENGINE="scylla")
            result = subprocess.run(["bash", str(Path(__file__).with_name("lifecycle.sh")), "namespaced"], env=environment, capture_output=True)
            self.assertTrue(result.returncode != 0, "lifecycle fixture did not exercise failure cleanup")
            self.assertTrue(value.encode() not in result.stdout + result.stderr, "failure cleanup emitted unfiltered resource conditions")

    def test_scrubs_current_previous_and_encoded_credentials(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            values = []
            for name in ("username", "password", "old-password", "wrong-password", ".password-next"):
                value = os.urandom(24).hex().encode()
                (root / name).write_bytes(value)
                values.append(value)
            body = b"ordinary message\n" + b"\n".join(values + [base64.b64encode(value) for value in values])
            result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), directory], input=body, capture_output=True)
            self.assertTrue(result.returncode == 0, "redactor did not complete")
            self.assertTrue(b"ordinary message" in result.stdout, "ordinary diagnostics were removed")
            self.assertTrue(all(value not in result.stdout + result.stderr and base64.b64encode(value) not in result.stdout + result.stderr for value in values), "credential appeared in diagnostic output")
            artifact = root / "diagnostics.log"
            with artifact.open("wb") as output:
                result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), directory], input=body, stdout=output, stderr=subprocess.PIPE)
            self.assertTrue(result.returncode == 0, "artifact redaction did not complete")
            self.assertTrue(all(value not in artifact.read_bytes() and base64.b64encode(value) not in artifact.read_bytes() for value in values), "credential appeared in diagnostic artifact")

    def test_scrubs_fixture_private_key_fragments(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            value = base64.b64encode(os.urandom(32))
            (root / "client.key").write_bytes(b"-----BEGIN PRIVATE KEY-----\n" + value + b"\n-----END PRIVATE KEY-----\n")
            result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), directory], input=b"key fragment: " + value, capture_output=True)
            self.assertTrue(result.returncode == 0 and value not in result.stdout, "private key fragment appeared in diagnostic output")

    def test_scrubs_managed_role_rotation_passwords(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            values = []
            for name in ("original-password", "first-password", "second-password", "third-password", "recovery-password"):
                value = (os.urandom(24).hex() + "'${literal}%{directive}\\\"\n").encode()
                (root / name).write_bytes(value)
                values.extend((value, value.replace(b"'", b"''"), json.dumps(value.decode())[1:-1].encode(), base64.b64encode(value)))
            result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), directory], input=b"\n".join(values), capture_output=True)
            self.assertEqual(result.returncode, 0, "managed credential redaction did not complete")
            self.assertTrue(all(value not in result.stdout + result.stderr for value in values), "managed credential appeared in diagnostics")

    def test_password_assertion_preserves_public_role_identity(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            identity = b"managed_application_role"
            password = os.urandom(24).hex().encode()
            (root / "username").write_bytes(identity)
            (root / "first-password").write_bytes(password)
            public = b"external-name: " + identity
            self.assertEqual(redact(public, [root], include_usernames=False), public,
                             "password assertion flagged the public role identity")
            for value in (password, base64.b64encode(password)):
                self.assertNotIn(value, redact(value, [root], include_usernames=False),
                                 "password assertion missed protected credential bytes")
            self.assertNotIn(identity, redact(public, [root]),
                             "diagnostic redaction stopped hiding usernames")

    def test_unreadable_input_fails_without_releasing_buffer(self):
        with tempfile.TemporaryDirectory() as directory:
            missing = str(Path(directory) / "missing")
            result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), missing], input=os.urandom(24), capture_output=True)
            self.assertTrue(result.returncode != 0 and not result.stdout, "redaction failure released unfiltered diagnostics")
            artifact = Path(directory) / "diagnostics.log"
            with artifact.open("wb") as output:
                result = subprocess.run([sys.executable, str(Path(__file__).with_name("redact.py")), missing], input=os.urandom(24), stdout=output, stderr=subprocess.PIPE)
            self.assertTrue(result.returncode != 0 and not artifact.read_bytes(), "redaction failure wrote unfiltered artifacts")


if __name__ == "__main__":
    unittest.main()
