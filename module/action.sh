#!/system/bin/sh
MODDIR=${0%/*}
case "${DROPBEAR_WEBUI_CMD:-toggle}" in
    start|stop|restart|toggle) exec "$MODDIR/bin/sshctl" "${DROPBEAR_WEBUI_CMD:-toggle}" ;;
    *) exit 2 ;;
esac
