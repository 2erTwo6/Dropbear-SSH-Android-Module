#!/system/bin/sh
# Sourced by the manager after extraction.
if [ "${APATCH:-}" = true ]; then
    manager=APatch
elif [ "${KSU:-}" = true ]; then
    manager=KernelSU
elif [ -n "${MAGISK_VER_CODE:-}" ]; then
    manager=Magisk
else
    abort "Install with Magisk, KernelSU or APatch"
fi
[ "${ARCH:-}" = arm64 ] || abort "arm64 Android required"
[ "${API:-0}" -ge 23 ] || abort "Android API 23 or newer required"

ui_print "- Dropbear SSH Server / $manager"
set_perm_recursive "$MODPATH/bin" 0 0 0755 0755
for script in "$MODPATH"/*.sh; do
    set_perm "$script" 0 0 0755
done
set_perm "$MODPATH/config.default" 0 0 0644
set_perm_recursive "$MODPATH/webroot" 0 0 0755 0644
result=$("$MODPATH/bin/sshctl" init 2>&1) || abort "SSH initialization failed: $result"
case "$result" in
    *"Initial SSH password: "*)
        ui_print "- SSH login after reboot: root@127.0.0.1 port 2222"
        ui_print "- Save the initial password now. Change it with sshctl passwd."
        ui_print "- Do not share the installation log."
        ;;
    *)
        ui_print "- Keeping existing SSH settings and credentials."
        ui_print "- Still using the 8-character v2.0.1 password? Run sshctl passwd before reboot."
        ;;
esac
ui_print "- After reboot, as root use /data/adb/modules/dropbear-ksu/bin/sshctl"
printf '%s\n' "$result" | while IFS= read -r line; do
    ui_print "- $line"
done
unset result
