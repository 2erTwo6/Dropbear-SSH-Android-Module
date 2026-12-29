"""Exercise the patched server over loopback, with a temporary host-only identity."""
import json
import os
import re
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import time
from contextlib import closing

root = Path(__file__).resolve().parents[1]
host = root / "build/host"
data = host / "data"
loopback = "127.0.0.1"


def port():
    with socket.socket() as sock:
        sock.bind((loopback, 0))
        return sock.getsockname()[1]


def run(*args, stdin=None, ok=True, env=None):
    result = subprocess.run(args, input=stdin, capture_output=True, timeout=12, env=env)
    if (result.returncode == 0) != ok:
        raise AssertionError((args, result.returncode, result.stdout, result.stderr))
    return result.stdout


def ctl(*args, **kwargs):
    return run(host / "sshctl", *args, **kwargs)


def status():
    return json.loads(ctl("status"))


def connect(p, proc):
    for _ in range(80):
        if proc.poll() is not None:
            raise AssertionError(proc.stderr.read())
        try:
            return socket.create_connection((loopback, p), timeout=2)
        except ConnectionRefusedError:
            time.sleep(.05)
    raise AssertionError("missing forwarding socket")


def tunnel(client, flag, target):
    bind = port()
    arg = f"{loopback}:{bind}"
    if flag != "-D":
        arg += f":{loopback}:{target}"
    with subprocess.Popen([*client, "-N", "-oExitOnForwardFailure=yes", flag, arg,
                           "root@127.0.0.1"], stderr=subprocess.PIPE) as proc:
        try:
            with closing(connect(bind, proc)) as sock:
                if flag == "-D":
                    sock.sendall(bytes.fromhex("050100"))
                    assert sock.recv(2) == bytes.fromhex("0500")
                    sock.sendall(bytes.fromhex("05010001") + socket.inet_aton(loopback)
                                 + target.to_bytes(2, "big"))
                    assert sock.recv(10, socket.MSG_WAITALL)[1] == 0
                assert sock.recv(4, socket.MSG_WAITALL) == b"SSH-"
        finally:
            proc.terminate()


def suite(tmp):
    p = port()
    output = ctl("init")
    [initial] = re.findall(rb"^Initial SSH password: (\S{12})$", output, re.M)
    assert all(re.search(pattern, initial) for pattern in (rb"[A-Z]", rb"[a-z]", rb"[0-9]", rb"[^a-zA-Z0-9]"))
    assert not status()["Keys"] and status()["PasswordSet"]
    assert status()["Config"]["AUTH_MODE"] == "any"
    original = (data / "password.hash").read_bytes()
    assert initial not in ctl("init") and (data / "password.hash").read_bytes() == original
    assert initial not in ctl("status")
    assert all(initial not in file.read_bytes() for file in data.iterdir() if file.is_file())
    ctl("set", f"PORT={p}")
    ctl("boot")
    assert status()["PID"]
    ask = tmp / "askpass"
    ask.write_text('#!/bin/sh\nprintf "%s\\n" "$TEST_SECRET"\n')
    ask.chmod(0o700)
    env = dict(os.environ, SSH_ASKPASS_REQUIRE="force", SSH_ASKPASS=str(ask), DISPLAY=":0")
    run("ssh", "-F", "/dev/null", "-oPreferredAuthentications=password",
        "-oStrictHostKeyChecking=accept-new", f"-oUserKnownHostsFile={tmp}/known",
        "-p", str(p), "root@127.0.0.1", "true", env=dict(env, TEST_SECRET=initial.decode()))
    assert initial not in ctl("log")
    ctl("passwd", stdin=initial[:11], ok=False)
    assert (data / "password.hash").read_bytes() == original
    ctl("passwd", stdin=initial)
    assert (data / "password.hash").read_bytes() != original
    ctl("stop")
    ctl("passwd-clear")
    assert b"Initial SSH password" not in ctl("init") and not status()["PasswordSet"]
    ctl("start", ok=False)
    print("PASS  first boot with random 12-character password, repeat init and password removal")
    ctl("passwd", stdin=b"short", ok=False)
    ctl("key-add", stdin=b"garbage", ok=False)
    key = tmp / "client"
    run("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
    pub = key.with_suffix(".pub").read_bytes()
    ctl("key-add", stdin=pub)
    ctl("key-add", stdin=pub, ok=False)
    fp = status()["HostFingerprint"]
    legacy = f"PORT={p}\nALLOW_PORT_FORWARDING=1\nAUTOSTART=0\n"
    (data / "config").write_text(legacy)
    ctl("init")
    assert status()["HostFingerprint"] == fp
    assert status()["Config"]["REMOTE_FORWARDING"] == "1"
    assert status()["Config"]["AUTH_MODE"] == "key" and not status()["PasswordSet"]
    assert (data / "config").read_text() == legacy
    assert (data / "authorized_keys").read_bytes() == pub
    ctl("boot")
    assert status()["PID"] == 0
    ctl("set", "PORT=65536", ok=False)
    assert (data / "config").read_text() == legacy
    ctl("set", "AUTOSTART=1", "REMOTE_FORWARDING=0", "LOCAL_FORWARDING=0")
    password = os.urandom(16).hex()
    ctl("passwd", stdin=password.encode())
    record = (data / "password.hash").read_bytes()
    assert password.encode() not in record and len(record) == 52
    assert (data / "password.hash").stat().st_mode & 0o777 == 0o600
    assert data.stat().st_mode & 0o777 == 0o700
    client = ["-F", "/dev/null", "-oIdentitiesOnly=yes", "-oConnectTimeout=4",
              "-oNumberOfPasswordPrompts=1", "-oStrictHostKeyChecking=accept-new",
              f"-oUserKnownHostsFile={tmp}/known", f"-oPort={p}", "-i", str(key)]
    ssh = ["ssh", *client]
    addr = "root@127.0.0.1"

    def login(methods, ok=True, user=addr, secret=password):
        out = run(*ssh, "-oPreferredAuthentications=" + methods, user, "printf ok",
                  ok=ok, env=dict(env, TEST_SECRET=secret))
        if ok:
            assert out == b"ok"

    ctl("boot")
    pid = status()["PID"]
    ctl("start")
    assert pid and pid == status()["PID"]
    with (data / "dropbear.log").open("ab") as log:
        log.truncate(1 << 20)
    login("publickey")
    assert (data / "dropbear.log.1").exists()
    ctl("log-clear")
    assert not (data / "dropbear.log.1").exists()
    login("password", False)
    login("publickey", False, "shell@127.0.0.1")
    # Keep stdin open until the remote PTY has been allocated.
    with subprocess.Popen([*ssh, "-tt", addr, "test -t 0 && echo pty"],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as pty:
        assert pty.wait(timeout=5) == 0 and b"pty" in pty.stdout.read()
    for flag in [[], ["-O"]]:
        dest = tmp / ("legacy" if flag else "modern")
        run("scp", *flag, *client, key.with_suffix(".pub"), f"{addr}:{dest}")
        assert dest.read_bytes() == pub
    fetched = tmp / "sftp.out"
    run("sftp", *client, "-b", "-", addr, stdin=f"get {tmp}/modern {fetched}\n".encode())
    assert fetched.read_bytes() == pub
    # A direct channel (-W) uses the same SSH request as -L and -D.
    run(*ssh, "-W", f"{loopback}:{p}", addr, ok=False)
    run(*ssh, "-oExitOnForwardFailure=yes", "-R", f"0:{loopback}:{p}", addr, "true", ok=False)
    print("PASS  init, upgrade, public key, PTY, SCP, SFTP and disabled forwarding")
    ctl("set", "AUTH_MODE=password")
    ctl("restart")
    login("publickey", False)
    login("password", False, secret="incorrect password")
    login("password", False, "shell@127.0.0.1")
    login("password")
    (data / "password.hash").chmod(0o644)
    assert not status()["PasswordSet"]
    login("password", False)
    (data / "password.hash").chmod(0o600)
    (data / "password.hash").write_bytes(b"invalid")
    login("password", False)
    ctl("passwd", stdin=password.encode())
    assert record != (data / "password.hash").read_bytes()
    ctl("set", "AUTH_MODE=both")
    ctl("restart")
    login("password", False)
    login("publickey", False)
    login("publickey,password")
    ctl("set", "AUTH_MODE=any", "LOCAL_FORWARDING=1", "REMOTE_FORWARDING=1")
    ctl("restart")
    login("password")
    login("publickey")
    assert password not in ctl("status").decode()
    print("PASS  password, invalid credentials, combined and alternative authentication")
    for flag in ["-L", "-R", "-D"]:
        tunnel(ssh, flag, p)
    print("PASS  local, reverse and SOCKS forwarding")
    with subprocess.Popen([*ssh, "-N", addr], stderr=subprocess.PIPE) as session:
        try:
            time.sleep(.4)
            assert status()["Sessions"] >= 1 and session.poll() is None
            (data / "dropbear.pid").write_text(str(os.getpid()))
            ctl("stop")
            session.wait(timeout=4)
            assert not status()["Sessions"]
        finally:
            session.terminate()
    ctl("passwd-clear")
    ctl("key-remove", status()["Keys"][0]["Fingerprint"])
    ctl("restart", ok=False)
    ctl("host-rotate")
    assert status()["HostFingerprint"] != fp
    with socket.socket() as busy:
        busy.bind((loopback, 0))
        busy.listen()
        ctl("key-add", stdin=pub)
        ctl("set", f"PORT={busy.getsockname()[1]}")
        ctl("start", ok=False)
        assert not status()["PID"]
    print("PASS  session cleanup, stale PID, credential removal, host rotation and bind failure")


if __name__ == "__main__":
    if data.exists():
        raise SystemExit(f"Refusing to overwrite {data}")
    with tempfile.TemporaryDirectory() as tmp:
        try:
            suite(Path(tmp))
        except Exception:
            if (data / "dropbear.log").exists():
                print((data / "dropbear.log").read_text()[-1600:])
            raise
        finally:
            if data.exists():
                ctl("stop")
                shutil.rmtree(data)
