#!/bin/bash
# build.sh — 构建 vision-mcp Docker 镜像发布包
#
# 产物: bin/vision-mcp-image.tar.gz  (docker save | gzip)
# 部署: docker load < bin/vision-mcp-image.tar.gz
#       cp deploy/.env.example deploy/.env  # 填入 API key
#       cd deploy && docker compose up -d
#
# 本脚本不依赖 Docker Hub 网络（FROM scratch），也不依赖 apk/yum/apt，
# 仅需主机提供 CA 证书文件即可。

set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
BUILD_DIR="$DIR/build"
OUT_DIR="$DIR/bin"

echo "=== 1/6 交叉编译 linux/amd64 二进制 ==="
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go -C "$DIR" build -ldflags="-s -w" -o "$BUILD_DIR/vision-mcp" .
echo "      大小: $(ls -lh "$BUILD_DIR/vision-mcp" | awk '{print $5}')"

echo "=== 2/6 准备 rootfs 目录结构 ==="
ROOTFS="$BUILD_DIR/rootfs"
mkdir -p "$ROOTFS/bin" "$ROOTFS/etc/ssl"
cp "$BUILD_DIR/vision-mcp" "$ROOTFS/bin/vision-mcp"

echo "=== 3/6 复制 CA 证书（用于 HTTPS 上行） ==="
# macOS → /etc/ssl/cert.pem
# Linux → /etc/ssl/certs/ca-certificates.crt
if [ -f /etc/ssl/cert.pem ]; then
  cp /etc/ssl/cert.pem "$ROOTFS/etc/ssl/cert.pem"
  SSL_CERT_PATH=/etc/ssl/cert.pem
elif [ -f /etc/ssl/certs/ca-certificates.crt ]; then
  cp /etc/ssl/certs/ca-certificates.crt "$ROOTFS/etc/ssl/cert.pem"
  SSL_CERT_PATH=/etc/ssl/cert.pem
else
  echo "ERROR: 找不到 CA 证书文件（/etc/ssl/cert.pem 或 /etc/ssl/certs/ca-certificates.crt）"
  echo "       可通过 curl -sL https://curl.se/ca/cacert.pem -o /tmp/cacert.pem 手动下载"
  exit 1
fi
echo "      证书: $SSL_CERT_PATH"

echo "=== 4/6 生成构建 Dockerfile ==="
cat > "$BUILD_DIR/Dockerfile" << DOCKERFILE
FROM scratch
COPY rootfs/ /
ENV SSL_CERT_FILE=$SSL_CERT_PATH
EXPOSE 8088
ENTRYPOINT ["/bin/vision-mcp", "-c", "/config.yaml"]
DOCKERFILE

echo "=== 5/6 docker build (FROM scratch, 无需网络) ==="
docker build -t vision-mcp:latest -f "$BUILD_DIR/Dockerfile" "$BUILD_DIR" 2>&1

echo "=== 6/6 导出镜像包 ==="
mkdir -p "$OUT_DIR"
rm -f "$OUT_DIR/vision-mcp-image.tar.gz"
docker save vision-mcp:latest | gzip > "$OUT_DIR/vision-mcp-image.tar.gz"
echo "      产物: $OUT_DIR/vision-mcp-image.tar.gz"
ls -lh "$OUT_DIR/vision-mcp-image.tar.gz"
echo ""
echo "=== 完成 ==="
echo "部署: docker load < $OUT_DIR/vision-mcp-image.tar.gz"
echo "      然后执行 deploy/docker-compose up"