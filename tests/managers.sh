#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
MODPATH=$(mktemp -d)
trap 'rm -rf "$MODPATH"' EXIT
mkdir -p "$MODPATH/bin"
cp -R module/. "$MODPATH/"
cat >"$MODPATH/bin/sshctl" <<'STUB'
#!/bin/sh
echo "called $*"
if [ "$1" = init ] && [ "${FRESH:-}" = yes ]; then
    echo "Host key: SHA256:test"
    printf '%s\n' 'Initial SSH password: A3j$k!9?bT7+'
fi
STUB
chmod +x "$MODPATH/bin/sshctl"

simulate() (
    unset KSU APATCH MAGISK_VER_CODE
    ARCH=arm64 API=23
    for setting in "$@"; do export "$setting"; done
    ui_print() { echo "$*"; }
    abort() { echo "$*" >&2; exit 1; }
    set_perm() { test -f "$1"; }
    set_perm_recursive() { test -d "$1"; }
    . "$MODPATH/customize.sh"
)
for manager in Magisk KernelSU APatch; do
    case $manager in
        Magisk) flags=(MAGISK_VER_CODE=28000) ;;
        KernelSU) flags=(KSU=true MAGISK_VER_CODE=26000) ;;
        APatch) flags=(APATCH=true KSU=true MAGISK_VER_CODE=26000) ;;
    esac
    result=$(simulate LANGUAGE=zh_CN "${flags[@]}")
    grep -q "/ $manager" <<<"$result"
    grep -q 'called init' <<<"$result"
    grep -q 'Keeping existing' <<<"$result"
    result=$(simulate LANGUAGE=zh_CN FRESH=yes "${flags[@]}")
    grep -Fqx -- '- Initial SSH password: A3j$k!9?bT7+' <<<"$result"
    grep -Fqx -- "- Do not share the installation log." <<<"$result"
    grep -q 'root@127.0.0.1 port 2222' <<<"$result"
done
if simulate 2>/dev/null || simulate KSU=true ARCH=x64 2>/dev/null || simulate APATCH=true API=22 2>/dev/null; then
    echo "unsupported install accepted" >&2
    exit 1
fi
[[ $(sh "$MODPATH/service.sh") == 'called boot' ]]
touch "$MODPATH/disable"
[[ -z $(sh "$MODPATH/service.sh") ]]
[[ $(sh "$MODPATH/action.sh") == 'called toggle' ]]
[[ $(DROPBEAR_WEBUI_CMD=restart sh "$MODPATH/action.sh") == 'called restart' ]]
[[ $(sh "$MODPATH/uninstall.sh") == 'called stop' ]]
echo "PASS  Magisk, KernelSU and APatch installer and lifecycle adapters"
