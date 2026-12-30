#!/usr/bin/env bash
# strip_test.sh: run capture.sh and dump.sh over a made-up cluster and fail unless what they write
# leaves out the settings an app's record holds: today's, those of earlier versions and the last-applied
# copy, and keeps the rest.
# Needs yq and jq. Never contacts a cluster: the scripts run from a copy in a scratch directory,
# with a stand-in for kubectl first on PATH and a kubeconfig that names nothing.
set -euo pipefail

SRC=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
SCRATCH=$(mktemp -d)
trap 'rm -rf "$SCRATCH"' EXIT

mkdir -p "$SCRATCH/test/e2e" "$SCRATCH/bin" "$SCRATCH/.e2e"
cp "$SRC"/*.sh "$SRC/versions.env" "$SCRATCH/test/e2e/"
echo '{}' >"$SCRATCH/.e2e/kubeconfig"

cat >"$SCRATCH/instances.yaml" <<'EOF'
apiVersion: v1
kind: List
items:
  - apiVersion: opmodel.dev/v1alpha1
    kind: ModuleInstance
    metadata:
      name: shop
      namespace: default
      annotations: {kubectl.kubernetes.io/last-applied-configuration: '{"spec":{"values":{"password":"s3cr3t-copy"}}}'}
    spec: {prune: true, values: {password: s3cr3t-today}}
    status:
      phase: p
      revisions:
        - {revision: 1, module: {path: m, version: v1.1.0}, values: {password: s3cr3t-1}, appliedAt: "2026-10-19T09:00:00Z", renderDigest: "sha256:1"}
        - {revision: 2, module: {path: m, version: v1.2.0}, restore: TooLarge}
        - {revision: 3, module: {path: m, version: v1.3.0}, values: {password: s3cr3t-3}, restoredFrom: 1}
  - apiVersion: opmodel.dev/v1alpha1
    kind: ModuleInstance
    metadata: {name: without-list, namespace: default}
    spec: {prune: true}
    status: {phase: p}
  - apiVersion: opmodel.dev/v1alpha1
    kind: ModuleInstance
    metadata: {name: without-status, namespace: default}
    spec: {prune: true}
EOF
cat >"$SCRATCH/packages.yaml" <<'EOF'
apiVersion: v1
kind: List
items:
  - apiVersion: opmodel.dev/v1alpha1
    kind: ModulePackage
    metadata: {name: pack, namespace: default}
    spec: {path: ., values: {password: s3cr3t-today}}
    status: {revisions: [{revision: 1, values: {password: s3cr3t-1}}]}
EOF
# What must be left of them, by name.
cat >"$SCRATCH/want.yaml" <<'EOF'
pack: {spec: {path: .}, status: {revisions: [{revision: 1}]}}
shop:
  spec: {prune: true}
  status:
    phase: p
    revisions:
      - {revision: 1, module: {path: m, version: v1.1.0}, appliedAt: "2026-10-19T09:00:00Z", renderDigest: "sha256:1"}
      - {revision: 2, module: {path: m, version: v1.2.0}, restore: TooLarge}
      - {revision: 3, module: {path: m, version: v1.3.0}, restoredFrom: 1}
without-list: {spec: {prune: true}, status: {phase: p}}
without-status: {spec: {prune: true}}
EOF

cat >"$SCRATCH/bin/kubectl" <<'EOF'
#!/usr/bin/env bash
# Stands in for kubectl; STAND_IN is the scratch directory.
case " $* " in
  *" config current-context "*) echo kind-opm-portal-e2e ;;
  *" config view "*) echo https://127.0.0.1:1 ;;
  *" version "*) echo '{"serverVersion": {"gitVersion": "v0"}}' ;;
  *" get deployment "*) echo '{"spec": {"template": {"spec": {"containers": [{"image": "i"}]}}}}' ;;
  *" get moduleinstances.opmodel.dev "*jsonpath*) ;;
  *" get moduleinstances.opmodel.dev "*) yq -o json . "$STAND_IN/instances.yaml" ;;
  *" get modulepackages.opmodel.dev "*) yq -o json . "$STAND_IN/packages.yaml" ;;
  *" get platforms,moduleinstances,modulepackages,"*)
    yq ea '{"apiVersion": "v1", "kind": "List", "items": [.items[]]}' "$STAND_IN/instances.yaml" "$STAND_IN/packages.yaml" ;;
  *" get "*) echo '{"apiVersion": "v1", "kind": "List", "items": []}' ;;
  *" logs "*) echo log ;;
  *) echo "kubectl stand-in: unexpected call: $*" >&2; exit 1 ;;
esac
EOF
chmod +x "$SCRATCH/bin/kubectl"

failures=0
fail() {
  failures=$((failures + 1))
  echo "FAIL $*" >&2
}

# run <script> <out-dir>: run the copy of the script against the stand-in.
run() {
  if ! env -u E2E_CLUSTER -u E2E_PROVIDER STAND_IN="$SCRATCH" PATH="$SCRATCH/bin:$PATH" \
    "$SCRATCH/test/e2e/$1" "$2" >"$SCRATCH/$1.log" 2>&1; then
    fail "$1 exits non-zero"
    sed 's/^/  /' "$SCRATCH/$1.log" >&2
  fi
}

# holds <script> <file>...: the files together hold the objects of want.yaml, and nothing in their
# directory holds a setting.
holds() {
  local script=$1 leaks file
  shift
  for file in "$@"; do
    [ -s "$file" ] || { fail "$script wrote no $(basename "$file")"; return; }
  done
  if leaks=$(grep -rn s3cr3t "$(dirname "$1")"); then
    fail "$script writes settings:"
    sed 's/^/  /' <<<"$leaks" >&2
  fi
  yq ea -o json '[.items[]]' "$@" |
    jq -S 'map({key: .metadata.name, value: (del(.apiVersion, .kind, .metadata))}) | from_entries' >"$SCRATCH/$script.got"
  yq -o json . "$SCRATCH/want.yaml" | jq -S . >"$SCRATCH/want.json"
  if ! diff -u "$SCRATCH/want.json" "$SCRATCH/$script.got" >"$SCRATCH/$script.diff"; then
    fail "$script writes other objects than wanted:"
    sed 's/^/  /' "$SCRATCH/$script.diff" >&2
  fi
}

run capture.sh "$SCRATCH/capture"
holds capture.sh "$SCRATCH/capture/moduleinstances.yaml" "$SCRATCH/capture/modulepackages.yaml"
run dump.sh "$SCRATCH/dump"
holds dump.sh "$SCRATCH/dump/opm.yaml"

if [ "$failures" -gt 0 ]; then
  echo "strip_test: $failures failures" >&2
  exit 1
fi
echo "strip_test: ok"
