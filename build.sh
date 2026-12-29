#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$PWD
TARGET=${1:-android}
case "$TARGET" in
    android)
        TOOLCHAIN="${ANDROID_NDK_HOME:?Set ANDROID_NDK_HOME}/toolchains/llvm/prebuilt/linux-x86_64/bin"
        export CC="$TOOLCHAIN/aarch64-linux-android23-clang" AR="$TOOLCHAIN/llvm-ar"
        export RANLIB="$TOOLCHAIN/llvm-ranlib" STRIP="$TOOLCHAIN/llvm-strip"
        export GOOS=android GOARCH=arm64
        export CPPFLAGS=-DUSE_DEV_PTMX=1
        export LDFLAGS="-Wl,-z,max-page-size=16384"
        CONFIGURE=(--host=aarch64-linux-android --disable-openpty)
        OUT="$ROOT/build/out"
        DATA=/data/adb/dropbear-ksu
        BIN=/data/adb/modules/dropbear-ksu/bin
        SYSTEM_PATH=/system/bin:/system/xbin:/vendor/bin
        SHELL_PATH=/system/bin/sh
        ;;
    host)
        export CC=cc AR=ar STRIP=strip
        CONFIGURE=()
        OUT="$ROOT/build/host"
        mkdir -p "$OUT"
        cp module/config.default build/config.default
        DATA="$OUT/data"
        BIN=$OUT
        SYSTEM_PATH=/usr/bin:/bin
        SHELL_PATH=/bin/sh
        ;;
    *) echo "Usage: $0 [android|host]" >&2; exit 2 ;;
esac
WORK="$ROOT/build/src-$TARGET"
CACHE="$ROOT/build/cache"
rm -rf "$WORK"
mkdir -p "$WORK/argon2" "$OUT" "$CACHE"

unpack() {
    local archive="$CACHE/$1.tar.gz"
    if [[ ! -f $archive ]]; then
        curl --fail --location --retry 3 "https://codeload.github.com/$2" -o "$archive.tmp-$TARGET"
        mv "$archive.tmp-$TARGET" "$archive"
    fi
    echo "$3  $archive" | sha256sum --check
    tar xzf "$archive" -C "$4" --strip-components=1
}
# Dropbear 2026.92 and the reference implementation of Argon2.
unpack dropbear-e4703179 mkj/dropbear/tar.gz/e470317914be7f78791baed62b17578b1c934742 \
    af01e3ee6d711ea387bc04b23a497685c1e9209f220f0df866b2d19d61bc094e "$WORK"
unpack argon2-20190702 P-H-C/phc-winner-argon2/tar.gz/refs/tags/20190702 \
    daf972a89577f8772602bf2eb38b6a3dd3d922bf5724d45e7f9589b5e830442c "$WORK/argon2"

for patch in patches/*.patch; do
    patch --batch --fuzz=0 -d "$WORK" -p1 < "$patch"
done
(
    cd "$WORK/argon2"
    "$CC" -O2 -fPIC -DARGON2_NO_THREADS -Iinclude -Isrc -c \
        src/{argon2,core,encoding,ref,blake2/blake2b}.c
    "$AR" rcs libargon2.a ./*.o
)
cat > "$WORK/localoptions.h" <<OPTIONS
#define MODULE_HOME "$DATA"
#define MODULE_SHELL "$SHELL_PATH"
#define COMPAT_USER_SHELLS MODULE_SHELL
#define DROPBEAR_SVR_AGENTFWD 0
#define DROPBEAR_SVR_LOCALSTREAMFWD 0
#define DROPBEAR_SVR_REMOTESTREAMFWD 0
#define DROPBEAR_SVR_PASSWORD_AUTH 1
#define DROPBEAR_SVR_PUBKEY_AUTH 1
#define DROPBEAR_SFTPSERVER 1
#define SFTPSERVER_PATH "$BIN/sftp-server"
#define DO_MOTD 0
#define DEFAULT_ROOT_PATH "$BIN:$SYSTEM_PATH"
#define DEFAULT_PATH DEFAULT_ROOT_PATH
#define MAX_UNAUTH_PER_IP 3
#define MAX_UNAUTH_CLIENTS 8
#define AUTH_TIMEOUT 60
OPTIONS
(
    cd "$WORK"
    export CPPFLAGS="${CPPFLAGS:-} -I$WORK/argon2/include"
    ./configure "${CONFIGURE[@]}" --enable-bundled-libtom --disable-zlib --disable-pam \
        --disable-syslog --disable-shadow --disable-lastlog --disable-utmp --disable-utmpx \
        --disable-wtmp --disable-wtmpx --disable-pututline --disable-pututxline --disable-loginfunc
    make -j"${JOBS:-$(nproc)}" PROGRAMS="dropbear dropbearkey scp" LIBS=argon2/libargon2.a
    for program in dropbear dropbearkey scp; do
        "$STRIP" -o "$OUT/$program" "$program"
    done
)

export CGO_ENABLED=0
for package in sftp-server cmd/sshctl; do
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -buildid= -X main.dataDir=$DATA" \
        -o "$OUT/${package##*/}" "./$package"
done
echo "Built $TARGET binaries in $OUT"
