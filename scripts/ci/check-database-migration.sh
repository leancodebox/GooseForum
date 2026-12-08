#!/usr/bin/env bash
set -euo pipefail

dialect="${1:?database dialect required}"
dsn="${2:?database DSN required}"
work_dir="$(mktemp -d)"
trap 'rm -rf -- "$work_dir"' EXIT

go build -tags=nomsgpack -o "$work_dir/gooseforum" .

cd "$work_dir"
cat > config.toml <<EOF
[app]
env = "production"

[db]
migration = "on"

[db.default]
connection = "$dialect"
url = "$dsn"

[db.file]
connection = "$dialect"
url = "$dsn"

[log]
type = "stdout"
EOF

./gooseforum migrate
