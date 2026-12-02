#!/usr/bin/env bash
set -euo pipefail

case ${1:?expected cassandra or scylla} in
    # Cassandra rejects repeated role password changes within five seconds.
    cassandra) sleep 6 ;;
    scylla) ;;
    *) echo 'Unsupported database engine for password-change barrier' >&2; exit 2 ;;
esac
