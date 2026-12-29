#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
STAGE=build/package
VERSION=$(sed -n 's/^version=//p' module/module.prop)
[[ $VERSION =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
OUTPUT="dropbear-ksu-$VERSION-arm64.zip"
rm -rf "$STAGE"
mkdir -p "$STAGE/bin" "$STAGE/legal"
cp -R module/. "$STAGE/"
for name in dropbear dropbearkey scp sftp-server sshctl; do
    file "build/out/$name" | grep -q 'ARM aarch64'
    install -m755 "build/out/$name" "$STAGE/bin/"
done
cp LICENSE "$STAGE/legal/module-LICENSE"
cp build/src-android/LICENSE "$STAGE/legal/dropbear-LICENSE"
cp build/src-android/argon2/LICENSE "$STAGE/legal/argon2-LICENSE"
cp "$(go env GOROOT)/LICENSE" "$STAGE/legal/go-LICENSE"
for dep in github.com/pkg/sftp github.com/kr/fs golang.org/x/{crypto,sys,term}; do
    dir=$(go list -m -f '{{.Dir}}' "$dep")
    cp "$dir/LICENSE" "$STAGE/legal/${dep//\//-}-LICENSE"
done
chmod 0755 "$STAGE"/*.sh
python3 - "$STAGE" "$OUTPUT" <<'PY'
import sys
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

stage = Path(sys.argv[1])
with ZipFile(sys.argv[2], "w", compression=ZIP_DEFLATED, compresslevel=9) as out:
    for path in sorted(stage.rglob("*")):
        if path.is_file():
            out.write(path, path.relative_to(stage))
PY
echo "Created $OUTPUT"
