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
ui_print "- $result"
ui_print "- Existing host identity, credentials and settings are retained."
ui_print "- New installs listen on loopback only after you add a key."
ui_print "- After reboot, as root use /data/adb/modules/dropbear-ksu/bin/sshctl"
ui_print "- Import a public key with key-add or configure password login."
