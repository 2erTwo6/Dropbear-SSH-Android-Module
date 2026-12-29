#!/system/bin/sh
# Credentials and the stable host identity survive reinstalls and upgrades.
exec "${0%/*}/bin/sshctl" stop
