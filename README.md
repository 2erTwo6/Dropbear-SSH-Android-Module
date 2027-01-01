# Dropbear SSH Server for Android

English | [简体中文](README.zh-CN.md)

Dropbear runs on rooted arm64 Android devices. It supports interactive shells, remote commands, SFTP, both SCP protocols and SSH TCP forwarding. The module uses `skip_mount`, leaves the system partition untouched and works with SELinux enabled.

**Every successful login grants root access.** A fresh installation generates a random 12-character SSH password and accepts either a password or a public key. After reboot, the server listens on `127.0.0.1:2222` with all forwarding disabled. Upgrades preserve authentication settings and never regenerate or display the password.

## Installation

You need an arm64 device running Android 6.0 (API 23) or later and a root manager with module support. Select `dropbear-ksu-v2.0.4-arm64.zip` in the manager’s local installation menu. Save the initial password before rebooting. No recovery flash is needed.

| Manager | Service controls and configuration |
| --- | --- |
| [Magisk](https://topjohnwu.github.io/Magisk/guides.html) | Boot script, module action button where supported, and `sshctl` in a root shell |
| [KernelSU](https://kernelsu.org/guide/module.html) | Same controls plus a WebUI that runs service actions through `ksud module action` |
| [APatch](https://apatch.dev/apm-guide.html) | Same controls plus a WebUI that runs service actions through `apd module action` |

All three managers use the same package. Tests cover simulated installs, protocol tests on Linux and Android cross-compilation. Verify SELinux policies, the manager’s WebUI, background process suspension and reboot behavior on your device.

The installer and WebUI default to English. Select **中文** in the header to switch to Chinese or **English** to switch back. The WebUI remembers your choice when the manager allows local storage.

## First connection

### Use the initial password

On a fresh installation, look for `Initial SSH password` in the installer output. Record all 12 case-sensitive characters. The module uses the system’s secure random source to generate a mix of uppercase and lowercase letters, digits and symbols. It stores only a salted hash. Your manager may keep the installation log, so keep logs and screenshots private.

After rebooting the phone, connect it to a computer authorized for USB debugging. Run these commands on the computer. Before entering the password, compare the fingerprint shown by the SSH client with the installer’s `Host key`.

```sh
adb forward tcp:2222 tcp:2222
ssh -o PreferredAuthentications=password -p 2222 root@127.0.0.1
```

**Change the password after your first login, especially before enabling LAN access.** The initial password never expires automatically. If you lose it, reset it in a root shell on the phone. The management examples below assume a root shell with the following `ctl` variable.

```sh
ctl=/data/adb/modules/dropbear-ksu/bin/sshctl
"$ctl" passwd
```

Enter the new password twice (12–100 bytes). Input stays hidden. New connections use the new password immediately. The SSH password is independent of the Android screen lock. For automation, supply one line on standard input. The WebUI only shows whether a password is set.

### Add a public key

Run these commands on the computer. If you already have an SSH key, skip key generation and substitute your own key paths. The example uses an authorized ADB connection. Your root manager may ask you to grant the shell root access.

```sh
ssh-keygen -t ed25519 -f ~/.ssh/android_dropbear
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl key-add'" < ~/.ssh/android_dropbear.pub
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl start'"
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl status'"
adb forward tcp:2222 tcp:2222
ssh -o IdentitiesOnly=yes -i ~/.ssh/android_dropbear -p 2222 root@127.0.0.1
```

On first connection, compare the SHA256 fingerprint with `HostFingerprint` in the status output. Remove the USB forward with `adb forward --remove tcp:2222`.

In the WebUI, paste one line containing your OpenSSH **public key** under **Authorized keys** and select **Add public key**. You can use it immediately with the default authentication mode. Ed25519, RSA, ECDSA and OpenSSH security keys are supported. Use a separate key for each client so you can revoke individual fingerprints. Keep the private key safe on your computer.

### Choose an authentication mode

In the WebUI, choose a mode and select **Save and restart service** to apply it immediately. This starts the service if it was stopped. **Save only** keeps sessions connected and leaves the current mode active until the next start. The top of the page shows the active mode.

For key-only access, first verify that your key works. Then run these commands in a root shell on the phone. Restarting disconnects all SSH sessions.

```sh
"$ctl" set AUTH_MODE=key
"$ctl" check && "$ctl" restart
```

| AUTH_MODE | Login requirements |
| --- | --- |
| `key` | Public key only. Upgrades from 1.x retain this mode. |
| `password` | Password only. Stored public keys cannot be used to sign in. |
| `any` | Either a valid public key or a password. Default for fresh installations. |
| `both` | Both a public key and a password on the same connection. |

Add a key and set a password before selecting `both`. Keep a local root shell available for recovery when switching modes.

## Network and port forwarding

Set the listen address, SSH port and start-on-boot option. Replace the example IP with an address assigned to your phone. If the Wi-Fi address is unavailable at boot, start the service manually after connecting.

```sh
"$ctl" set LISTEN_ADDRESS=192.168.1.50 PORT=2222 AUTOSTART=1
"$ctl" check && "$ctl" restart
```

`0.0.0.0` listens on every IPv4 interface, potentially including mobile data and hotspot interfaces. Allow access only on trusted networks. Keep the loopback address for USB-only use. The client examples use `root@127.0.0.1` via ADB forwarding. For direct LAN connections, substitute the phone’s IP address.

Clients request port forwards for the lifetime of an SSH connection. Enable the directions you need on the phone and restart the service.

```sh
"$ctl" set LOCAL_FORWARDING=1 REMOTE_FORWARDING=1 GATEWAY_PORTS=0
"$ctl" restart
```

Choose a command to run on the computer. Add `-i ~/.ssh/android_dropbear` if using the key from the earlier example.

```sh
# Forward port 18080 on the computer to port 8080 on the phone
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:18080:127.0.0.1:8080 -p 2222 root@127.0.0.1

# Forward port 19000 on the phone to port 9000 on the computer
ssh -N -o ExitOnForwardFailure=yes -R 127.0.0.1:19000:127.0.0.1:9000 -p 2222 root@127.0.0.1

# Run a SOCKS proxy on the computer at port 1080 with connections originating from the phone
ssh -N -o ExitOnForwardFailure=yes -D 127.0.0.1:1080 -p 2222 root@127.0.0.1
```

`LOCAL_FORWARDING` controls `-L` and `-D`. `REMOTE_FORWARDING` controls `-R`. Remote forwards bind to the phone’s loopback interface by default. With `GATEWAY_PORTS=1`, clients can request other bind addresses and may expose services on the computer to other devices. Forwarding restrictions apply only to SSH channels. Root shell users can still run network programs.

## File transfers

```sh
sftp -P 2222 -i ~/.ssh/android_dropbear root@127.0.0.1
scp -P 2222 -i ~/.ssh/android_dropbear ./example.txt root@127.0.0.1:/sdcard/Download/
scp -O -P 2222 -i ~/.ssh/android_dropbear root@127.0.0.1:/sdcard/Download/example.txt .
```

SFTP starts in `/sdcard`. System policies still govern file access. After rebooting, you may need to unlock the phone to access shared storage. Modern SCP uses SFTP by default. Use `-O` for legacy SCP.

## Routine maintenance

```sh
"$ctl" status                         # JSON with PID, sessions, fingerprints, settings and recent logs
"$ctl" config                         # Show saved settings
"$ctl" set KEEPALIVE=60 IDLE_TIMEOUT=900 MAX_AUTH_TRIES=5
"$ctl" check                          # Validate settings and credentials, exit 0 on success
"$ctl" start                          # Repeated calls never create a second listener
"$ctl" restart                        # Disconnect all sessions and apply saved settings
"$ctl" stop                           # Stop the listener and close the module's SSH sessions
"$ctl" log                            # Most recent 8 KiB
"$ctl" log-clear
"$ctl" key-add < /path/to/client.pub
"$ctl" key-remove 'SHA256:REPLACE_WITH_FULL_FINGERPRINT'
"$ctl" passwd-clear                   # Remove the SSH password
"$ctl" host-rotate                    # Replace the host key and verify it again after restart
```

- Saved settings and host key changes take effect at the next start. In `status`, `Active` shows the settings used at startup and `Config` shows saved settings. Change authentication modes and restart locally. The module validates settings and credentials before restarting, but a busy port can still prevent startup.
- Password and authorized key changes affect future authentication. Run `stop` or `restart` to disconnect existing sessions after revocation. Detached programs may continue running.
- `LISTEN_ADDRESS` accepts IPv4, IPv6 or a hostname. `PORT` ranges from 1 to 65535. `KEEPALIVE` and `IDLE_TIMEOUT` accept 0–604800 seconds, with 0 disabling the timer. `MAX_AUTH_TRIES` accepts 1–20. Switches use 0 or 1. See [config.default](module/config.default) for all defaults.
- Authentication times out after 60 seconds. The server allows up to three unauthenticated connections per source IP and eight overall. The module provides no firewall for public networks. Logs rotate at approximately 1 MiB and retain one previous file.
- The module stores credentials and settings in `/data/adb/dropbear-ksu` (0700). Sensitive files use mode 0600. The `password.hash` file contains a DBA1 marker, a 16-byte random salt and a 32-byte Argon2id hash with 19 MiB of memory, two iterations and parallelism 1. See the [OWASP Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html). The server runs without system passwd, shadow or PAM support.
- If manual edits break the configuration, repair `/data/adb/dropbear-ksu/config` and run `check`. The parser reads key-value pairs without executing shell code. Unknown keys, duplicates and invalid values prevent startup.

## Upgrades and removal

**Upgrading from v2.0.1?** If you still use the eight-character initial password, run `/data/adb/modules/dropbear-ksu/bin/sshctl passwd` in a local root shell before upgrading. Set a password of at least 12 bytes. Starting with v2.0.2 the server rejects shorter passwords. You can also reset it locally after upgrading.

The module keeps the same ID (`dropbear-ksu`) and data directory. Upgrades preserve settings, authorized keys and the Ed25519 host key. The old `ALLOW_PORT_FORWARDING` setting maps to both directions. External binds for remote forwarding are disabled by default. The first `set` writes the new configuration format. Review the listen address because upgrades preserve previously exposed interfaces.

If you used the legacy exported key at `/sdcard/Download/dropbear-ksu-client-key`, generate a new key on your computer. Import and test the new public key, then revoke the old public key and remove the old private key from shared storage. Upgrades leave user files intact.

Uninstalling stops the service and preserves data. To remove credentials permanently, verify and delete the dedicated data directory on the phone after uninstalling. Reinstalling with that directory present reuses the existing credentials and startup settings.

## Build and test

On Linux x86_64, install Bash, a C compiler, Make, patch, curl, tar, sha256sum, file, Python 3, Go 1.25+, the OpenSSH client and the Android NDK (CI uses r28c). The first build downloads the [Dropbear source](https://github.com/mkj/dropbear/tree/e470317914be7f78791baed62b17578b1c934742) and the [Argon2 reference implementation](https://github.com/P-H-C/phc-winner-argon2/tree/20190702) and verifies their SHA-256 checksums. Go dependencies are checked against `go.sum`.

```sh
go test ./...
bash tests/manager-select.sh
bash tests/managers.sh
./build.sh host
python3 tests/integration.py
export ANDROID_NDK_HOME=/path/to/android-ndk-r28c
./build.sh
./package.sh
unzip -t dropbear-ksu-v2.0.4-arm64.zip
```

The host build is for testing only. It maps the SSH username `root` to the test process’s UID and listens on a random loopback port. The Android package uses arm64 API 23 PIE binaries. The build excludes runtime keys and does not copy upstream sources from personal workspaces.

Before releasing, test fresh installs, upgrades, startup at boot, connections while the manager is in the background, session termination on stop and removal with each manager. Verify results with `sshctl status`, `sshctl log` and actual SSH connections.
