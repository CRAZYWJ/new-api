#!/bin/sh
# 容器启动前，把宿主机挂载进来的额外 CA 证书导入系统信任库。
# 这样以后加/换证书只需更新宿主机目录并重启容器，不必重建镜像。
#
# 挂载目录默认是 /etc/newapi-certs，可用环境变量 EXTRA_CA_CERTS_DIR 覆盖。
# 目录里放 .crt 或 .pem 文件（一个文件一张证书，PEM 格式）。
set -eu

CERT_DIR="${EXTRA_CA_CERTS_DIR:-/etc/newapi-certs}"
DEST_DIR=/usr/local/share/ca-certificates

if [ -d "$CERT_DIR" ]; then
    loaded=0
    for cert in "$CERT_DIR"/*.crt "$CERT_DIR"/*.pem; do
        [ -f "$cert" ] || continue
        name=$(basename "$cert")
        base=${name%.crt}
        base=${base%.pem}
        cp "$cert" "$DEST_DIR/$base.crt"
        loaded=$((loaded + 1))
    done
    if [ "$loaded" -gt 0 ]; then
        update-ca-certificates >/dev/null 2>&1
        echo "new-api entrypoint: loaded $loaded extra CA certificate(s) from $CERT_DIR"
    fi
fi

exec /new-api "$@"
