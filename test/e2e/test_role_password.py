import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class RolePasswordFixtureTest(unittest.TestCase):
    def test_private_cql_files_are_installed_for_the_container_user(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            trace = root / "copy-trace.json"
            docker = root / "docker"
            docker.write_text("""#!/usr/bin/env python3
import json,os,sys,tarfile
from pathlib import Path
args=sys.argv[1:]
if args == ['exec','fixture','id','-u']:
    print('1001')
elif args == ['exec','fixture','id','-g']:
    print('1002')
elif args[:3] == ['cp','-a','-']:
    with tarfile.open(fileobj=sys.stdin.buffer,mode='r|') as archive:
        entry=next(iter(archive))
        Path(os.environ['COPY_TRACE']).write_text(json.dumps({'uid':entry.uid,'gid':entry.gid,'mode':entry.mode,'archive':True}))
elif args and args[0] == 'cp':
    Path(os.environ['COPY_TRACE']).write_text(json.dumps({'archive':False}))
elif args[:2] == ['exec','fixture']:
    raise SystemExit(7)
else:
    raise SystemExit(8)
""")
            docker.chmod(0o700)
            environment = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"],
                               COPY_TRACE=str(trace), TEST_KUBECONFIG=str(root / "kubeconfig"), TEST_NAMESPACE="tests",
                               PROVIDER_CONFIG="database", CQL_CONTAINER="fixture", CQL_AUTH_MODE="password-mtls", CQL_ENGINE="scylla",
                               FIXTURE_DIR=str(root / "database"))
            result = subprocess.run(["bash", str(Path(__file__).with_name("role-password.sh")), "namespaced"], env=environment, capture_output=True)
            self.assertNotEqual(result.returncode, 0, "fixture transport did not stop at the controlled CQL boundary")
            self.assertTrue(trace.is_file(), "private file copy did not reach the container transport")
            self.assertEqual(json.loads(trace.read_text()), {"uid": 1001, "gid": 1002, "mode": 0o600, "archive": True}, "private file ownership or permissions are incorrect")
            for path in (root / "managed-passwords").rglob("*-password"):
                self.assertTrue(path.read_bytes() not in result.stdout + result.stderr, "fixture setup exposed a generated credential")


    def test_fault_injection_waits_for_cassandra_password_change_interval_only(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            trace = root / "sleep-trace"
            sleeper = root / "sleep"
            sleeper.write_text('#!/bin/sh\nprintf "%s" "$1" > "$BARRIER_TRACE"\n')
            sleeper.chmod(0o700)
            environment = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"], BARRIER_TRACE=str(trace))
            barrier = str(Path(__file__).with_name("password-change-barrier.sh"))
            for engine in ("cassandra", "scylla"):
                trace.unlink(missing_ok=True)
                result = subprocess.run(["bash", barrier, engine], env=environment, capture_output=True)
                self.assertEqual(result.returncode, 0, "supported database barrier failed")
                if engine == "cassandra":
                    self.assertGreater(float(trace.read_text()), 5, "Cassandra fault injection did not honor the server interval")
                else:
                    self.assertFalse(trace.exists(), "Scylla fault injection gained an unnecessary delay")
            result = subprocess.run(["bash", barrier, "unknown"], env=environment, capture_output=True)
            self.assertNotEqual(result.returncode, 0, "unknown database engine bypassed explicit barrier selection")


if __name__ == "__main__":
    unittest.main()
