#!/bin/sh

set -eu

usage() {
  cat <<'EOF'
用法：
  ./scripts/deploy.sh [development|test|production]
  ./scripts/deploy.sh --help

示例：
  ./scripts/deploy.sh             # 读取 .env
  ./scripts/deploy.sh test        # 读取 .env.test
  ./scripts/deploy.sh production  # 读取 .env.production

可在配置文件中设置：
  DEPLOY_PM2_NAME=your-admin-api-test
  DEPLOY_HEALTH_URL=http://127.0.0.1:8080/readyz
EOF
}

if [ "$#" -eq 1 ] && [ "$1" = "--help" ]; then
  usage
  exit 0
fi

if [ "$#" -gt 1 ]; then
  usage >&2
  exit 1
fi

ENVIRONMENT=${1:-}
case "$ENVIRONMENT" in
  ""|development|test|production) ;;
  *)
    echo "不支持的环境：$ENVIRONMENT" >&2
    usage >&2
    exit 1
    ;;
esac

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROJECT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
if [ -n "$ENVIRONMENT" ]; then
  DEFAULT_ENV_FILE="$PROJECT_DIR/.env.$ENVIRONMENT"
else
  DEFAULT_ENV_FILE="$PROJECT_DIR/.env"
fi
ENV_FILE=${DEPLOY_ENV_FILE:-"$DEFAULT_ENV_FILE"}

if [ ! -f "$ENV_FILE" ]; then
  echo "配置文件不存在：$ENV_FILE" >&2
  exit 1
fi

set -a
# 配置文件由服务器管理员维护，内容必须符合 POSIX shell 的 KEY=value 语法。
. "$ENV_FILE"
set +a

case "${APP_ENV:-}" in
  development|test|production) ;;
  "")
    echo "配置错误：APP_ENV 未设置" >&2
    exit 1
    ;;
  *)
    echo "配置错误：不支持 APP_ENV=$APP_ENV" >&2
    exit 1
    ;;
esac

if [ -n "$ENVIRONMENT" ] && [ "$APP_ENV" != "$ENVIRONMENT" ]; then
  echo "配置错误：APP_ENV=$APP_ENV，应为 $ENVIRONMENT" >&2
  exit 1
fi

PM2_NAME=${DEPLOY_PM2_NAME:-"gin-admin-api-$APP_ENV"}
HEALTH_URL=${DEPLOY_HEALTH_URL:-"http://127.0.0.1:8080/readyz"}
BIN_DIR="$PROJECT_DIR/bin"
BUILD_SUFFIX=$$
API_NEXT="$BIN_DIR/api.next.$BUILD_SUFFIX"
MIGRATE_NEXT="$BIN_DIR/migrate.next.$BUILD_SUFFIX"

cleanup() {
  rm -f "$API_NEXT" "$MIGRATE_NEXT"
}
trap cleanup 0 1 2 15

cd "$PROJECT_DIR"

GIT_ROOT=$(git rev-parse --show-toplevel)
git -C "$GIT_ROOT" pull --ff-only

go mod download
go test ./...

mkdir -p "$BIN_DIR"
go build -trimpath -ldflags='-s -w' -o "$API_NEXT" ./cmd/api
go build -trimpath -ldflags='-s -w' -o "$MIGRATE_NEXT" ./cmd/migrate

"$MIGRATE_NEXT" status
"$MIGRATE_NEXT" up

mv "$API_NEXT" "$BIN_DIR/api"
mv "$MIGRATE_NEXT" "$BIN_DIR/migrate"

if pm2 describe "$PM2_NAME" >/dev/null 2>&1; then
  pm2 restart "$PM2_NAME" --update-env
else
  pm2 start "$BIN_DIR/api" \
    --name "$PM2_NAME" \
    --cwd "$PROJECT_DIR" \
    --interpreter none \
    --restart-delay 3000 \
    --time
fi

HEALTHY=0
ATTEMPT=1
while [ "$ATTEMPT" -le 20 ]; do
  if curl --fail --silent --show-error "$HEALTH_URL" >/dev/null 2>&1; then
    HEALTHY=1
    break
  fi
  sleep 1
  ATTEMPT=$((ATTEMPT + 1))
done

if [ "$HEALTHY" -ne 1 ]; then
  echo "健康检查失败：$HEALTH_URL" >&2
  pm2 logs "$PM2_NAME" --lines 50 --nostream || true
  exit 1
fi

pm2 save
printf '\n发布完成：%s（%s）\n' "$PM2_NAME" "$APP_ENV"
