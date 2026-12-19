#!/bin/sh
# Generate local configuration for a NEW checkout. Never overwrite existing files.
set -eu
umask 077
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
# Frontend branding can be initialized before backend configuration. Preserve it.
for file in .env gin-admin-api/.env; do
  if [ -e "$file" ] || [ -L "$file" ]; then
    printf '%s already exists; no configuration changed. See README environment-upgrade instructions.\n' "$file" >&2
    exit 1
  fi
done
command -v openssl >/dev/null 2>&1 || { echo 'OpenSSL is required.' >&2; exit 1; }
admin=$(openssl rand -hex 32)
member=$(openssl rand -hex 32)
mysql=$(openssl rand -hex 24)
mysql_root=$(openssl rand -hex 24)
redis=$(openssl rand -hex 32)
stage=$(mktemp -d "${TMPDIR:-/tmp}/gin-admin-env.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
sed -e "s/^ADMIN_JWT_SECRET=.*/ADMIN_JWT_SECRET=$admin/" \
    -e "s/^MEMBER_JWT_SECRET=.*/MEMBER_JWT_SECRET=$member/" \
    -e "s/^COMPOSE_MYSQL_PASSWORD=.*/COMPOSE_MYSQL_PASSWORD=$mysql/" \
    -e "s/^COMPOSE_MYSQL_ROOT_PASSWORD=.*/COMPOSE_MYSQL_ROOT_PASSWORD=$mysql_root/" \
    -e "s/^COMPOSE_REDIS_PASSWORD=.*/COMPOSE_REDIS_PASSWORD=$redis/" \
    .env.example > "$stage/root"
sed -e "s/^ADMIN_JWT_SECRET=.*/ADMIN_JWT_SECRET=$admin/" \
    -e "s/^MEMBER_JWT_SECRET=.*/MEMBER_JWT_SECRET=$member/" \
    -e "s/__GENERATE_MYSQL_PASSWORD__/$mysql/g" \
    -e "s/^REDIS_PASSWORD=.*/REDIS_PASSWORD=$redis/" \
    gin-admin-api/.env.example > "$stage/backend"
# Validate replacements without printing credential values.
grep -q "^ADMIN_JWT_SECRET=$admin$" "$stage/root"
grep -q "^MEMBER_JWT_SECRET=$member$" "$stage/root"
grep -q "^COMPOSE_MYSQL_PASSWORD=$mysql$" "$stage/root"
grep -q "^COMPOSE_MYSQL_ROOT_PASSWORD=$mysql_root$" "$stage/root"
grep -q "^COMPOSE_REDIS_PASSWORD=$redis$" "$stage/root"
grep -q "^ADMIN_JWT_SECRET=$admin$" "$stage/backend"
grep -q "^MEMBER_JWT_SECRET=$member$" "$stage/backend"
grep -q ":$mysql@tcp(" "$stage/backend"
grep -q "^REDIS_PASSWORD=$redis$" "$stage/backend"
# Noclobber also protects against concurrent initialization.
set -C
cat "$stage/root" > .env
cat "$stage/backend" > gin-admin-api/.env
for frontend in react-admin-web vue-admin-web; do
  if [ ! -e "$frontend/.env" ] && [ ! -L "$frontend/.env" ]; then
    cat "$frontend/.env.example" > "$frontend/.env"
  fi
done
printf 'Created local backend credentials and any missing frontend .env files. Keep them private.\n'
