#!/usr/bin/env bash
# Run from Wapi with Bash, after reviewing upstream scripts/prepare-web.sh.
set -euo pipefail
cd "$(dirname "$0")"
for tool in go git flutter dart curl unzip yq sed; do
  command -v "$tool" >/dev/null || { echo "Missing $tool"; exit 1; }
done
if [[ ! -d client ]]; then go run ./cmd/setup; fi
cd client
flutter pub get --enforce-lockfile
flutter gen-l10n
bash -e scripts/prepare-web.sh
flutter build web --release --dart-define="WAPI_HOME=${WAPI_HOME:-localhost}" --dart-define="WAPI_ROOM=${WAPI_ROOM:-}"
echo 'Built client/build/web. Use a local HTTP server to test.'
