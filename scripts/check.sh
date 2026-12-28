#!/usr/bin/env bash
# Callers control resource scheduling. Never acquire a second host lock here.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
(cd "$work" && GOWORK=off go work init "$root" "$root/examples")
export GOWORK="$work/go.work"
cd "$root/examples"
case "${1:-}" in
 sample)
    go test -p=1 -parallel=1 -count=1 -ldflags='-s -w' -timeout=120s -v -run '^TestSample$' ./sample
    ;;
 manager)
    go build -p=1 -ldflags='-s -w' -o "$work/observer" ./manageronly
    go list -deps ./manageronly > "$work/deps"
    if grep -E '^github.com/norastack/controlplane/(apiserver|storage)(/|$)' "$work/deps"; then
        echo 'manager-only binary imports standalone control plane packages' >&2
        exit 1
    fi
    grep -Fx github.com/norastack/controlplane/manager "$work/deps"
    "$work/observer" -h
    if "$work/observer" >"$work/missing" 2>&1; then
        echo 'missing kubeconfig accepted' >&2
        exit 1
    fi
    grep -F -- '--kubeconfig is required' "$work/missing"
    echo 'B3 built. No standalone API/storage packages. Cluster runtime untested.'
    ;;
 deps)
    go list -deps ./sample ./manageronly > "$work/deps"
    if grep -E '^(k8s.io/kubernetes|github.com/(LiangNing7|norastack)/(nora|kai|nexorax|invar))(/|$)' "$work/deps"; then
        echo 'unexpected runtime dependency' >&2
        exit 1
    fi
    go list -m -f '{{.Path}} {{.Version}} {{.GoVersion}}' github.com/norastack/controlplane example.com/controlplane k8s.io/api k8s.io/apimachinery k8s.io/apiserver k8s.io/client-go sigs.k8s.io/controller-runtime go.etcd.io/etcd/client/v3
    ;;
 *) echo 'usage: scripts/check.sh sample|manager|deps' >&2; exit 2 ;;
esac
