# Dropbear SSH Server for Android

[English](README.md) | 简体中文

在已获得 root 权限的 arm64 Android 上运行 Dropbear。支持交互终端、远程命令、SFTP、两种 SCP 协议和 SSH TCP 端口转发。模块使用 `skip_mount`，不修改系统分区，也不要求关闭 SELinux。

**所有成功的登录都获得 root 权限。** 全新安装会生成独立的 12 位随机初始密码，默认允许密码或公钥登录。重启后自动监听 `127.0.0.1:2222`，关闭所有转发。覆盖升级沿用已有认证设置，不会重新生成或显示密码。

## 安装

要求 arm64、Android 6.0（API 23）或更高版本，以及支持模块的 root 管理器。使用管理器的“从本地安装”选择 `dropbear-ksu-v2.0.4-arm64.zip`，安装完成后重启。使用管理器安装包，无需刷入 recovery。

| 管理器 | 启停与配置 |
| --- | --- |
| [Magisk](https://topjohnwu.github.io/Magisk/guides.html) | 开机脚本、模块操作按钮（管理器支持时）、root 终端中的 `sshctl` |
| [KernelSU](https://kernelsu.org/guide/module.html) | 同上，另提供模块 WebUI，启停通过 `ksud module action` 执行 |
| [APatch](https://apatch.dev/apm-guide.html) | 同上，WebUI 启停通过 `apd module action` 执行 |

三种管理器共用一个包。仓库测试覆盖安装脚本模拟、Linux 本机协议测试和 Android 交叉编译。不同 ROM 的 SELinux 策略、管理器 WebUI、后台冻结和重启行为需要在目标设备上验证。

安装提示默认使用英文。WebUI 首次打开时显示英文，点击顶部的“中文”即可切换。管理器允许本地存储时，页面会记住你的选择。

## 首次连接

### 使用初始密码

全新安装时，在管理器的安装输出中找到 `Initial SSH password`。请记下这 12 个字符，区分大小写。密码由系统安全随机源生成，包含大写字母、小写字母、数字和符号。模块只保存加盐摘要。管理器可能保留安装日志，请勿分享日志或截图。

手机重启后，通过已获授权的 USB 调试连接，在电脑上执行以下命令。确认客户端提示的指纹与安装界面上的 `Host key` 一致，再输入初始密码。

```sh
adb forward tcp:2222 tcp:2222
ssh -o PreferredAuthentications=password -p 2222 root@127.0.0.1
```

**建议首次登录后立即改密，尤其是在开放局域网监听前。** 初始密码不会自动过期。忘记初始密码也可直接从手机的 root 终端重设。后续管理示例假设已进入 root shell，并设置了变量 `ctl`。

```sh
ctl=/data/adb/modules/dropbear-ksu/bin/sshctl
"$ctl" passwd
```

手动设置的密码仍要求 12–100 字节，输入两次且不回显。修改后新连接立即使用新密码。密码与 Android 锁屏密码无关。自动化可通过标准输入提供一行密码。WebUI 只显示是否设置过密码。

### 添加公钥

在电脑上执行。已有 SSH 密钥时直接使用对应的 `.pub` 文件。下面示例使用已获手机授权的 ADB，手机上的 root 管理器可能会首次询问是否授权 shell。

```sh
ssh-keygen -t ed25519 -f ~/.ssh/android_dropbear
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl key-add'" < ~/.ssh/android_dropbear.pub
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl start'"
adb shell -T "su -c '/data/adb/modules/dropbear-ksu/bin/sshctl status'"
adb forward tcp:2222 tcp:2222
ssh -o IdentitiesOnly=yes -i ~/.ssh/android_dropbear -p 2222 root@127.0.0.1
```

首次连接时，将客户端显示的 SHA256 指纹与 `status` 中的 `HostFingerprint` 核对。断开 USB 转发可用 `adb forward --remove tcp:2222`。

使用 WebUI 时，把电脑上的一行 OpenSSH **公钥**粘贴到“授权公钥”，添加后即可在默认认证模式下使用。支持 Ed25519、RSA、ECDSA 和 OpenSSH 安全密钥。每个客户端使用独立的密钥，可按指纹单独撤销。请保管好电脑上的私钥。

### 选择认证方式

WebUI 中选择认证方式后，点击**保存并重启服务**立即应用。若服务已停止，点击后会启动服务。点击**仅保存**不会中断连接，当前认证方式保持不变，直到下次启动服务。页面顶部显示运行中的认证方式。

如果希望只用公钥，请先验证公钥能登录，再从手机的 root 终端执行。重启服务会断开所有 SSH 连接。

```sh
"$ctl" set AUTH_MODE=key
"$ctl" check && "$ctl" restart
```

| AUTH_MODE | 登录条件 |
| --- | --- |
| `key` | 仅公钥，1.x 升级时保留此模式 |
| `password` | 仅密码，即使保留了授权公钥也不能使用它登录 |
| `any` | 有效公钥或密码任一即可，全新安装的默认值 |
| `both` | 同一次连接必须同时通过公钥和密码验证 |

将模式改成 `both` 前，先完成公钥导入和密码设置。切换模式时建议保留本机 root 终端作为恢复入口。

## 网络与端口映射

设置监听地址、SSH 端口和开机启动。请换成手机实际持有的 IP。指定 Wi-Fi 地址时，如果开机时地址尚未分配，需联网后手动启动。

```sh
"$ctl" set LISTEN_ADDRESS=192.168.1.50 PORT=2222 AUTOSTART=1
"$ctl" check && "$ctl" restart
```

`0.0.0.0` 会监听全部 IPv4 接口，包括可能存在的移动网络或热点接口。建议仅在可信网络开放服务。仅需 USB 时保留回环地址。客户端下例中的 `root@127.0.0.1` 使用 ADB 转发，局域网直连时替换为手机地址。

SSH 端口映射由客户端请求，随 SSH 连接结束而释放。在手机上按需授权方向，重启服务后生效。

```sh
"$ctl" set LOCAL_FORWARDING=1 REMOTE_FORWARDING=1 GATEWAY_PORTS=0
"$ctl" restart
```

电脑上按需选择一条命令。使用自定义密钥时加上 `-i ~/.ssh/android_dropbear`。

```sh
# 访问电脑 18080 端口，流量经手机转到手机本机 8080
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:18080:127.0.0.1:8080 -p 2222 root@127.0.0.1

# 访问手机 19000 端口，流量经电脑转到电脑本机 9000
ssh -N -o ExitOnForwardFailure=yes -R 127.0.0.1:19000:127.0.0.1:9000 -p 2222 root@127.0.0.1

# 在电脑 1080 端口提供 SOCKS 代理，连接由手机发出
ssh -N -o ExitOnForwardFailure=yes -D 127.0.0.1:1080 -p 2222 root@127.0.0.1
```

`LOCAL_FORWARDING` 控制 `-L` 与 `-D`，`REMOTE_FORWARDING` 控制 `-R`。反向端口默认只在手机回环地址监听。`GATEWAY_PORTS=1` 允许客户端请求其他绑定地址，可能向其他设备开放电脑上的服务。转发限制只控制 SSH 协议通道，拥有 root shell 的用户仍可自行运行网络程序。

## 文件传输

```sh
sftp -P 2222 -i ~/.ssh/android_dropbear root@127.0.0.1
scp -P 2222 -i ~/.ssh/android_dropbear ./example.txt root@127.0.0.1:/sdcard/Download/
scp -O -P 2222 -i ~/.ssh/android_dropbear root@127.0.0.1:/sdcard/Download/example.txt .
```

SFTP 起始目录为 `/sdcard`，可访问的文件仍受系统策略约束。设备重启后可能需要先解锁才能使用共享存储。现代 SCP 默认使用 SFTP，`-O` 使用传统 SCP。

## 日常维护

```sh
"$ctl" status                         # JSON，含 PID、连接数、指纹、配置和最近日志
"$ctl" config                         # 查看保存的有效配置
"$ctl" set KEEPALIVE=60 IDLE_TIMEOUT=900 MAX_AUTH_TRIES=5
"$ctl" check                          # 校验配置和凭据，成功返回 0
"$ctl" start                          # 重复执行不会启动第二个监听进程
"$ctl" restart                        # 断开所有 SSH 连接后应用新配置
"$ctl" stop                           # 停止监听并清理模块下的 SSH 连接
"$ctl" log                            # 最近 8 KiB
"$ctl" log-clear
"$ctl" key-add < /path/to/client.pub
"$ctl" key-remove 'SHA256:替换为完整指纹'
"$ctl" passwd-clear                   # 删除独立 SSH 密码
"$ctl" host-rotate                    # 替换主机密钥，重启后客户端需要重新核对
```

- 配置写入和更换主机密钥在下次启动生效。`status` 中 `Active` 是本次启动时的配置，`Config` 是已保存配置。修改认证方式或重启时请在本机操作。重启前会校验配置和凭据，端口占用仍可能使启动失败。
- 密码和授权公钥的修改会影响后续认证。撤销后如需断开已有连接，请执行 `stop` 或 `restart`。停止 SSH 连接不会回收用户自行脱离会话运行的程序。
- `LISTEN_ADDRESS` 接受 IPv4、IPv6 或主机名，`PORT` 为 1–65535。`KEEPALIVE` 和 `IDLE_TIMEOUT` 为 0–604800 秒，0 表示关闭。`MAX_AUTH_TRIES` 为 1–20。开关统一使用 0 或 1，完整默认值见 [config.default](module/config.default)。
- 每次认证限时 60 秒，未认证连接上限为每个来源 IP 3 个、全局 8 个。模块不提供公网防火墙。日志约每 1 MiB 轮转，保留上一份。
- 凭据和配置位于 `/data/adb/dropbear-ksu`（0700），敏感文件权限为 0600。密码文件 `password.hash` 包含 DBA1 标识、16 字节随机盐和 32 字节 Argon2id 摘要，参数为 19 MiB、2 次迭代、并行度 1，参考 [OWASP 密码存储指南](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)。服务无需系统的 passwd、shadow 或 PAM。
- 若手工编辑导致配置损坏，请修复 `/data/adb/dropbear-ksu/config` 并执行 `check`。配置只按键值读取，不执行 shell 代码。未知项、重复项和无效值会阻止启动。

## 升级与卸载

**从 v2.0.1 升级时**，如果还在用该版本生成的 8 位初始密码，请先在手机 root 终端执行 `/data/adb/modules/dropbear-ksu/bin/sshctl passwd` 设置至少 12 字节的密码。v2.0.2 起服务端拒绝不足 12 字节的密码。已升级的设备也可在本机用同一命令重设。

保持模块 ID `dropbear-ksu` 和原数据目录。升级保留配置、授权公钥和 Ed25519 主机密钥。旧的 `ALLOW_PORT_FORWARDING` 自动映射到两个方向，新选项默认禁用外部反向监听。第一次执行 `set` 时重新写入新版配置。之前开放的监听地址也会保留，请检查。

若曾使用旧版导出的 `/sdcard/Download/dropbear-ksu-client-key`，请在电脑生成新密钥，导入新公钥并验证可用，再撤销旧公钥并清理共享存储中的旧私钥。升级程序不会删除用户文件。

卸载时停止服务并保留数据。若要永久移除凭据，卸载后在本机核对并删除上述专用数据目录。重新安装时若目录仍在，将继续使用原有凭据和开机设置。

## 构建与验证

Linux x86_64 主机需要 Bash、C 编译器、Make、patch、curl、tar、sha256sum、file、Python 3、Go 1.25+、OpenSSH 客户端和 Android NDK（CI 使用 r28c）。首次构建会下载校验 SHA-256 的 [Dropbear 源码](https://github.com/mkj/dropbear/tree/e470317914be7f78791baed62b17578b1c934742) 和 [Argon2 参考实现](https://github.com/P-H-C/phc-winner-argon2/tree/20190702)，Go 依赖由 `go.sum` 锁定。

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

本机版仅用于测试，SSH 用户名 `root` 映射到当前测试进程的 UID，监听回环随机端口。Android 包使用 arm64 API 23 的 PIE 二进制。构建不会从个人工作区复制上游源码或打包运行时密钥。

在每种管理器上发布前，分别验证全新安装、旧版覆盖安装、开机自启、管理器切到后台后保持连接、停止时断开现有连接和卸载。用 `sshctl status`、`sshctl log` 和实际 SSH 连接确认结果。
