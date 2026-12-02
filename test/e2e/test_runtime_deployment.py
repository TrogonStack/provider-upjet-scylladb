import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class RuntimeDeploymentTest(unittest.TestCase):
    def test_selects_the_current_revision_owner_without_deployment_labels(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            kubectl = root / 'kubectl'
            kubectl.write_text('''#!/usr/bin/env python3
import json,os,sys
args=sys.argv[1:]
if 'providers.pkg.crossplane.io' in args:
    print(json.dumps({'status':{'currentRevision':'current-revision'}}))
elif 'providerrevisions.pkg.crossplane.io' in args:
    print(json.dumps({'metadata':{'uid':'current-owner'}}))
elif 'deployments' in args:
    if '-l' in args: raise SystemExit('Deployment metadata has no provider label')
    names=['owned'] if not os.environ.get('MULTIPLE_OWNERS') else ['owned','also-owned']
    items=[{'metadata':{'name':name,'ownerReferences':[{'uid':'current-owner','kind':'ProviderRevision','controller':True}]}} for name in names]
    items.append({'metadata':{'name':'stale','ownerReferences':[{'uid':'stale-owner','kind':'ProviderRevision','controller':True}]}})
    items.append({'metadata':{'name':'decoy','labels':{'pkg.crossplane.io/provider':'provider-upjet-scylladb'}}})
    print(json.dumps({'items':items}))
else: raise SystemExit(8)
''')
            kubectl.chmod(0o700)
            command = [sys.executable, str(Path(__file__).with_name('runtime-deployment.py')), str(kubectl), str(root / 'kubeconfig')]
            result = subprocess.run(command, capture_output=True)
            self.assertEqual(result.returncode, 0, 'the current owned runtime Deployment was not selected')
            self.assertEqual(result.stdout.strip(), b'deployment.apps/owned')
            result = subprocess.run(command, capture_output=True, env=dict(os.environ, MULTIPLE_OWNERS='1'))
            self.assertNotEqual(result.returncode, 0, 'ambiguous runtime ownership was accepted')
            self.assertFalse(result.stdout, 'ambiguous runtime lookup emitted a Deployment name')


if __name__ == '__main__':
    unittest.main()
