#!/usr/bin/env bash
# Local sandbox helper: keep Go module/build caches inside the repo.
# In this environment $HOME/go is read-only; on a normal machine this is optional.
# Usage: source scripts/dev-env.sh
set -u
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOMODCACHE="$ROOT/.gomodcache"
export GOCACHE="$ROOT/.gocache"
export GOFLAGS="${GOFLAGS:-} -mod=mod"
export GOSUMDB=off
