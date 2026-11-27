#!/bin/sh
# Proves a backup bundle restores, without touching the live database.
#
# Starts a throwaway Postgres next to the stack, restores the newest bundle (or
# --bundle) into it with the same warmblyctl the backend ships, compares the
# restored organizations, users and mailboxes with the bundle's manifest, and
# removes the throwaway database again. Exits non-zero when anything differs.
#
#   deploy/sendwell/restore-test.sh --dir /opt/sendwell
#   deploy/sendwell/restore-test.sh --dir /opt/sendwell --bundle /var/backups/sendwell/warmbly-20261128-030000.tar.gz
set -eu

say() { printf '==> %s\n' "$1"; }
die() {
	printf 'restore-test: %s\n' "$1" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Usage: deploy/sendwell/restore-test.sh [--dir PATH] [--bundle FILE] [--backup-dir PATH]

  --dir PATH         Install directory [/opt/sendwell]
  --bundle FILE      Bundle to test; default the newest in the backup directory
  --backup-dir PATH  Where backup.sh writes bundles; default read from backup.sh
EOF
}

# manifest_count KEY reads one integer field from the bundle's manifest.json.
manifest_count() {
	printf '%s' "$MANIFEST" | tr ',' '\n' | sed -n "s/.*\"$1\": *\([0-9][0-9]*\).*/\1/p" | head -n 1
}

cleanup() {
	if [ -n "${DB_CONTAINER:-}" ]; then
		docker rm -f "$DB_CONTAINER" >/dev/null 2>&1 || true
	fi
	return 0
}

main() {
	DIR=/opt/sendwell
	BUNDLE=""
	BACKUP_DIR=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--dir) DIR=${2:-}; shift 2 ;;
		--bundle) BUNDLE=${2:-}; shift 2 ;;
		--backup-dir) BACKUP_DIR=${2:-}; shift 2 ;;
		-h | --help) usage; return 0 ;;
		*) usage >&2; die "unknown option: $1" ;;
		esac
	done
	[ -f "$DIR/docker-compose.yml" ] || die "no install in $DIR"
	if [ -z "$BUNDLE" ]; then
		if [ -z "$BACKUP_DIR" ] && [ -f "$DIR/backup.sh" ]; then
			BACKUP_DIR=$(sed -n 's/^TARGET=//p' "$DIR/backup.sh" | head -n 1)
		fi
		[ -n "$BACKUP_DIR" ] || die "no --bundle and no backup directory; pass --bundle FILE"
		# shellcheck disable=SC2012 # bundle names carry no newlines; ls -t is the simplest newest-first
		BUNDLE=$(ls -1t "$BACKUP_DIR"/*.tar.gz 2>/dev/null | head -n 1)
		[ -n "$BUNDLE" ] || die "no bundles in $BACKUP_DIR yet; run $DIR/backup.sh first"
	fi
	[ -f "$BUNDLE" ] || die "no such bundle: $BUNDLE"
	BUNDLE=$(cd "$(dirname "$BUNDLE")" && pwd)/$(basename "$BUNDLE")

	MANIFEST=$(tar -xzOf "$BUNDLE" manifest.json) || die "$BUNDLE has no manifest.json; is it a warmblyctl bundle?"
	want_orgs=$(manifest_count organizations)
	want_users=$(manifest_count users)
	want_mailboxes=$(manifest_count mailboxes)
	say "Bundle $BUNDLE holds $want_orgs organizations, $want_users users, $want_mailboxes mailboxes"

	cd "$DIR"
	backend_id=$(docker compose ps -q backend)
	[ -n "$backend_id" ] || die "the backend is not running; start the stack first"
	network=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$backend_id" | awk '{print $1}')
	pg_image=$(docker compose config --images 2>/dev/null | grep '^postgres:' | head -n 1)
	[ -n "$pg_image" ] || pg_image="postgres:16-alpine"

	DB_CONTAINER="sendwell-restore-test-$$"
	trap cleanup EXIT INT TERM
	password=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
	say "Starting a throwaway $pg_image on $network"
	docker run -d --name "$DB_CONTAINER" --network "$network" \
		-e POSTGRES_USER=restoretest -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=restoretest \
		"$pg_image" postgres -c max_locks_per_transaction=256 >/dev/null
	i=0
	until docker exec "$DB_CONTAINER" pg_isready -U restoretest -d restoretest >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || die "the throwaway database did not start"
		sleep 1
	done
	sleep 2

	dsn="postgres://restoretest:$password@$DB_CONTAINER:5432/restoretest?sslmode=disable"
	say "Restoring into it with the backend's warmblyctl"
	docker compose run --rm --no-deps -T \
		--entrypoint warmblyctl \
		-v "$BUNDLE:/restore/bundle.tar.gz:ro" \
		-e PRIMARY_DB="$dsn" -e PRIMARY_DB_DIRECT="$dsn" \
		backend restore --file /restore/bundle.tar.gz --yes --no-blobs

	count() {
		docker exec "$DB_CONTAINER" psql -U restoretest -d restoretest -tAc "$1" | tr -d '[:space:]'
	}
	got_orgs=$(count "SELECT COUNT(*) FROM organizations")
	got_users=$(count "SELECT COUNT(*) FROM users")
	got_mailboxes=$(count "SELECT COUNT(*) FROM email_accounts")
	version=$(count "SELECT version FROM schema_migrations")
	say "Restored $got_orgs organizations, $got_users users, $got_mailboxes mailboxes (schema $version)"

	if [ "$got_orgs" != "$want_orgs" ] || [ "$got_users" != "$want_users" ] || [ "$got_mailboxes" != "$want_mailboxes" ]; then
		printf 'restore-test: FAILED, the restored counts differ from the manifest\n' >&2
		printf '%s restore-test FAILED %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$BUNDLE" >>"$DIR/restore-test.log"
		exit 1
	fi
	printf '%s restore-test passed %s (%s orgs, %s users, %s mailboxes, schema %s)\n' \
		"$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$BUNDLE" "$got_orgs" "$got_users" "$got_mailboxes" "$version" >>"$DIR/restore-test.log"
	say "Restore test passed. The throwaway database is removed; the live one was not touched."
	return 0
}

main "$@"
