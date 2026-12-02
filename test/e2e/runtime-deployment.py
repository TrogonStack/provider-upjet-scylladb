import json
import subprocess
import sys


def deployment(kubectl, kubeconfig):
    command = [kubectl, '--kubeconfig', kubeconfig]

    def read(*arguments):
        result = subprocess.run(command + list(arguments) + ['-o', 'json'], check=True,
                                capture_output=True)
        return json.loads(result.stdout)

    provider = read('get', 'providers.pkg.crossplane.io', 'provider-upjet-scylladb')
    revision = provider['status']['currentRevision']
    owner = read('get', 'providerrevisions.pkg.crossplane.io', revision)['metadata']['uid']
    deployments = read('--namespace', 'crossplane-system', 'get', 'deployments')['items']
    names = [item['metadata']['name'] for item in deployments
             if any(reference.get('uid') == owner and reference.get('kind') == 'ProviderRevision'
                    and reference.get('controller') is True
                    for reference in item['metadata'].get('ownerReferences', []))]
    if not owner or len(names) != 1:
        raise ValueError('Expected exactly one owned provider deployment')
    return 'deployment.apps/' + names[0]


if __name__ == '__main__':
    try:
        if len(sys.argv) != 3:
            raise ValueError('Expected kubectl and kubeconfig')
        print(deployment(*sys.argv[1:]))
    except (KeyError, OSError, ValueError, subprocess.CalledProcessError):
        raise SystemExit('Cannot identify exactly one Deployment owned by the current provider revision') from None
