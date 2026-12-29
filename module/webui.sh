#!/system/bin/sh
# Run lifecycle actions in the manager's service cgroup, outside the WebView.
MODDIR=${0%/*}
. "$MODDIR/lib.sh"
case "$1" in
    start|stop|restart) ;;
    *) exit 2 ;;
esac
KSUD=
for path in /data/adb/ksud /data/adb/ksu/bin/ksud; do
    if [ -x "$path" ]; then KSUD=$path; break; fi
done
APD=
[ ! -x /data/adb/apd ] || APD=/data/adb/apd
marker=
[ ! -f /data/adb/ap/package_config ] || marker=1
export DROPBEAR_WEBUI_CMD="$1"
case "$(select_manager "$KSUD" "$APD" "$marker")" in
    ksud) exec "$KSUD" module action dropbear-ksu ;;
    apd) exec "$APD" module action dropbear-ksu ;;
    *) echo "Use the manager Action button or sshctl" >&2; exit 1 ;;
esac
