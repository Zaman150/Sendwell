#!/bin/bash
# Temporary demo on one throwaway VM (a Vercel Sandbox): Postgres, Redis, NATS, backend and dashboard.
# Usage: deploy/sendwell/demo-sandbox.sh <dashboard URL> <API URL>; writes /vercel/demo-login.txt.
# Fresh random secrets, one demo account with a random password, no other credentials. Not for production.
set -euo pipefail
exec > /vercel/setup.log 2>&1
set -x
WEB=${1:?dashboard URL}
API=${2:?API URL}
SRC=$(cd "$(dirname "$0")/../.." && pwd)
export DEBIAN_FRONTEND=noninteractive

sudo apt-get update -q
sudo apt-get install -y -q postgresql redis-server openssl curl
if ! sudo apt-get install -y -q nats-server; then
  curl -fsSL https://github.com/nats-io/nats-server/releases/download/v2.10.29/nats-server-v2.10.29-linux-amd64.tar.gz | tar -xz -C /tmp
  sudo install /tmp/nats-server-v2.10.29-linux-amd64/nats-server /usr/local/bin/nats-server
fi
curl -fsSL https://go.dev/dl/go1.26.10.linux-amd64.tar.gz | sudo tar -C /usr/local -xz
export PATH=/usr/local/go/bin:$HOME/go/bin:$PATH GOTOOLCHAIN=local

PGVER=$(ls /etc/postgresql | sort -n | tail -1)
sudo pg_ctlcluster "$PGVER" main start
PGPASS=$(openssl rand -hex 16)
sudo -u postgres psql -v ON_ERROR_STOP=1 -c "create user warmbly with password '$PGPASS' superuser;"
sudo -u postgres createdb -O warmbly warmbly
redis-server --daemonize yes --save '' --appendonly no
nohup nats-server -p 4222 -js -sd /vercel/nats > /vercel/nats.log 2>&1 &

cat > /vercel/demo.env <<ENV
APP_ENV=dev
GIN_MODE=release
API_HOST=0.0.0.0:8080
API_PUBLIC_URL=$API
WEBSOCKET_URL=wss://${API#https://}/v1/realtime/socket/websocket
APP_URL=$WEB
CORS_ALLOW_ORIGINS=$WEB
AUTH_LOGIN_CODE=off
AUTH_SECRET=$(openssl rand -hex 32)
CREDENTIALS_ENCRYPTION_KEY=$(openssl rand -hex 32)
KMS_LOCAL_MASTER_KEY=$(openssl rand -base64 32)
INTERNAL_API_TOKEN=$(openssl rand -hex 24)
PORTAL_EDGE_TOKEN=$(openssl rand -hex 24)
PRIMARY_DB=postgres://warmbly:$PGPASS@localhost:5432/warmbly?sslmode=disable
REDIS=redis://localhost:6379
NATS_URL=nats://localhost:4222
EVENTBUS_PROVIDER=nats
CODEC_PROVIDER=json
KMS_PROVIDER=local
BLOB_PROVIDER=filesystem
BLOB_FS_ROOT=/vercel/blobs
BLOB_PUBLIC_BASE_URL=$API/public
TASKS_PROVIDER=local
BILLING_PROVIDER=none
CAPTCHA_PROVIDER=none
PUBSUB_ENABLED=false
ENCRYPTED_KEYS_PROVIDER=postgres
AWS_CONFIG_ENABLED=false
EMAIL_NAME=Sendwell
EMAIL_ADDRESS=noreply@sendwell.test
ENV
chmod 600 /vercel/demo.env
set -a; . /vercel/demo.env; set +a

cd "$SRC"
mkdir -p /vercel/bin /vercel/blobs
( cd web && pnpm install --frozen-lockfile && WARMBLY_API_URL=$API WARMBLY_APP_URL=$WEB sh ../deploy/sendwell/vercel-build.sh ) > /vercel/web-build.log 2>&1 &
WEBPID=$!
go build -o /vercel/bin/backend ./cmd/backend
go build -o /vercel/bin/seed ./cmd/seed
go build -o /vercel/bin/warmblyctl ./cmd/warmblyctl

nohup /vercel/bin/backend > /vercel/backend.log 2>&1 &
for i in $(seq 1 180); do curl -sf -o /dev/null http://localhost:8080/v1/auth/config && break; sleep 2; done
curl -sf -o /dev/null http://localhost:8080/v1/auth/config

SEED_RICH=true SEED_FULL=true /vercel/bin/seed > /vercel/seed.log 2>&1

# Public demo: one account, a random password, no known credentials anywhere else.
DEMO_EMAIL=demo@sendwell.test
DEMO_PASSWORD="Kindwell-$(openssl rand -hex 5)-Demo"
psql "$PRIMARY_DB" -v ON_ERROR_STOP=1 <<SQL
update users set email='$DEMO_EMAIL', first_name='Demo', last_name='User' where email='dev@warmbly.com';
update organizations set name='Kindwell Solutions' where id='22222222-0000-0000-0000-000000000001';
update users set password_hash=null where email <> '$DEMO_EMAIL';
delete from api_keys; delete from agency_api_keys; delete from partner_api_keys;
SQL
printf '%s' "$DEMO_PASSWORD" | /vercel/bin/warmblyctl user reset-password --email "$DEMO_EMAIL" --password-stdin
printf 'email=%s\npassword=%s\n' "$DEMO_EMAIL" "$DEMO_PASSWORD" > /vercel/demo-login.txt
chmod 600 /vercel/demo-login.txt

wait $WEBPID
cd "$SRC/web"
nohup npx -y serve@14.2.4 -s dist -l 3000 > /vercel/web-serve.log 2>&1 &
for i in $(seq 1 60); do curl -sf -o /dev/null http://localhost:3000/ && break; sleep 2; done
echo "DEMO READY"
