#!/bin/sh
# Sendwell on one VPS.
#
# Runs the bundled self-host installer (site/public/install.sh) with Sendwell's
# answers: our own images, automatic HTTPS through Caddy, scheduled backups and
# no update check. Then it adds what that installer does not know about: log
# rotation for every container, the optional sidecars as compose profiles, and
# the settings they need. Safe to run again; it never regenerates a secret.
#
#   sudo deploy/sendwell/install.sh --host sendwell.example.com --email ops@example.com \
#       --prefix ghcr.io/kindwell/sendwell --tag sendwell-0cc0896c849f --sidecars ollama,rspamd
#
# See sendwell-docs/deploy.md.
set -eu

SIDECARS_ALL="ollama rspamd searxng gmaps"
OLLAMA_IMAGE_DEFAULT="ollama/ollama:0.40.18"
RSPAMD_IMAGE_DEFAULT="rspamd/rspamd:4.3"
SEARXNG_IMAGE_DEFAULT="searxng/searxng:2026.11.23-a7163d091"
GMAPS_IMAGE_DEFAULT="gosom/google-maps-scraper:v1.21.0"
VALKEY_IMAGE_DEFAULT="valkey/valkey:9.2.1-alpine"

usage() {
	cat <<'EOF'
Usage: deploy/sendwell/install.sh --host HOST --prefix PREFIX --tag TAG [options]

  --host HOST              Base hostname. Serves app.HOST, api.HOST, admin.HOST,
                           ws.HOST, track.HOST, forms.HOST, portal.HOST   (SENDWELL_HOST)
  --email ADDRESS          Contact address for the HTTPS certificates       (SENDWELL_ACME_EMAIL)
  --prefix PREFIX          Image registry and namespace from build-images.sh (SENDWELL_IMAGE_PREFIX)
  --tag TAG                Image tag from build-images.sh                    (SENDWELL_TAG)
  --tracking-domain HOST   A separate registered domain for tracking links
                           instead of track.HOST                            (SENDWELL_TRACKING_DOMAIN)
  --sidecars LIST          Comma-separated: ollama,rspamd,searxng,gmaps      (SENDWELL_SIDECARS)
  --ai-model NAME          Model the ollama sidecar pulls; required with it  (SENDWELL_AI_MODEL)
                           Measured and commercially usable: qwen3:4b-instruct, granite3.3:2b
  --dir PATH               Install directory [/opt/sendwell]                (SENDWELL_DIR)
  --backup-dir PATH        Nightly backup bundles [/var/backups/sendwell]   (SENDWELL_BACKUP_DIR)
  --backup-keep N          Bundles to keep [14]                             (SENDWELL_BACKUP_KEEP)
  --tls MODE               caddy (default) or none, for a local test only    (SENDWELL_TLS)
  --smtp-host HOST          Relay for platform mail (login codes, invites)    (SENDWELL_SMTP_HOST)
  --smtp-port PORT         [587]                                            (SENDWELL_SMTP_PORT)
  --smtp-user USER                                                          (SENDWELL_SMTP_USER)
  --smtp-from ADDRESS      Sender of platform mail                          (SENDWELL_SMTP_FROM)
                           The password is read from SENDWELL_SMTP_PASSWORD only.
  --dry-run                Print what the installer would write, change nothing
  -h, --help               This
EOF
}

say() { printf '==> %s\n' "$1"; }
die() {
	printf 'sendwell-install: %s\n' "$1" >&2
	exit 1
}

# set_env KEY VALUE writes KEY=VALUE into the .env, replacing an existing line.
set_env() {
	_f="$DIR/.env"
	if grep -q "^$1=" "$_f" 2>/dev/null; then
		_tmp="$_f.sendwell.$$"
		awk -v k="$1" -v v="$2" 'BEGIN { p = k "=" } index($0, p) == 1 { print p v; next } { print }' "$_f" >"$_tmp"
		cat "$_tmp" >"$_f"
		rm -f "$_tmp"
	else
		printf '%s=%s\n' "$1" "$2" >>"$_f"
	fi
}

# get_env KEY prints the value in the .env, or nothing.
get_env() {
	sed -n "s/^$1=//p" "$DIR/.env" 2>/dev/null | tail -n 1
}

# default_env KEY VALUE sets KEY only when the .env has no value for it, so an
# operator's own edit always wins over a re-run.
default_env() {
	[ -n "$(get_env "$1")" ] || set_env "$1" "$2"
	return 0
}

# drop_env_if KEY VALUE removes KEY when it still holds the value we wrote.
drop_env_if() {
	if [ "$(get_env "$1")" = "$2" ]; then
		_tmp="$DIR/.env.sendwell.$$"
		grep -v "^$1=" "$DIR/.env" >"$_tmp" || true
		cat "$_tmp" >"$DIR/.env"
		rm -f "$_tmp"
	fi
	return 0
}

has_sidecar() {
	case " $SIDECARS " in
	*" $1 "*) return 0 ;;
	esac
	return 1
}

random_hex() {
	if command -v openssl >/dev/null 2>&1; then
		openssl rand -hex 32
	else
		od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
	fi
}

compose() {
	(cd "$DIR" && docker compose "$@")
}

parse() {
	HOST=${SENDWELL_HOST:-}
	ACME_EMAIL=${SENDWELL_ACME_EMAIL:-}
	PREFIX=${SENDWELL_IMAGE_PREFIX:-}
	TAG=${SENDWELL_TAG:-}
	TRACKING=${SENDWELL_TRACKING_DOMAIN:-}
	SIDECARS=$(printf '%s' "${SENDWELL_SIDECARS:-}" | tr ',' ' ')
	AI_MODEL=${SENDWELL_AI_MODEL:-}
	DIR=${SENDWELL_DIR:-/opt/sendwell}
	BACKUP_DIR=${SENDWELL_BACKUP_DIR:-/var/backups/sendwell}
	BACKUP_KEEP=${SENDWELL_BACKUP_KEEP:-14}
	TLS=${SENDWELL_TLS:-caddy}
	SMTP_HOST=${SENDWELL_SMTP_HOST:-}
	SMTP_PORT=${SENDWELL_SMTP_PORT:-587}
	SMTP_USER=${SENDWELL_SMTP_USER:-}
	SMTP_FROM=${SENDWELL_SMTP_FROM:-}
	DRY=0
	while [ $# -gt 0 ]; do
		case "$1" in
		--host) HOST=${2:-}; shift 2 ;;
		--email) ACME_EMAIL=${2:-}; shift 2 ;;
		--prefix) PREFIX=${2:-}; shift 2 ;;
		--tag) TAG=${2:-}; shift 2 ;;
		--tracking-domain) TRACKING=${2:-}; shift 2 ;;
		--sidecars) SIDECARS=$(printf '%s' "${2:-}" | tr ',' ' '); shift 2 ;;
		--ai-model) AI_MODEL=${2:-}; shift 2 ;;
		--dir) DIR=${2:-}; shift 2 ;;
		--backup-dir) BACKUP_DIR=${2:-}; shift 2 ;;
		--backup-keep) BACKUP_KEEP=${2:-}; shift 2 ;;
		--tls) TLS=${2:-}; shift 2 ;;
		--smtp-host) SMTP_HOST=${2:-}; shift 2 ;;
		--smtp-port) SMTP_PORT=${2:-}; shift 2 ;;
		--smtp-user) SMTP_USER=${2:-}; shift 2 ;;
		--smtp-from) SMTP_FROM=${2:-}; shift 2 ;;
		--dry-run) DRY=1; shift ;;
		-h | --help) usage; exit 0 ;;
		*) usage >&2; die "unknown option: $1" ;;
		esac
	done
	[ -n "$HOST" ] || die "--host is required, e.g. --host sendwell.example.com"
	[ -n "$PREFIX" ] || die "--prefix is required: the registry you pushed build-images.sh output to"
	[ -n "$TAG" ] || die "--tag is required: the tag build-images.sh printed"
	case "$TLS" in caddy | none) ;; *) die "--tls must be caddy or none" ;; esac
	if [ "$TLS" = caddy ] && [ -z "$ACME_EMAIL" ]; then
		die "--email is required with HTTPS: the certificate authority writes there before a certificate expires"
	fi
	for s in $SIDECARS; do
		case " $SIDECARS_ALL " in *" $s "*) ;; *) die "unknown sidecar: $s (choose from: $SIDECARS_ALL)" ;; esac
	done
	if has_sidecar ollama && [ -z "$AI_MODEL" ] && [ -z "$(get_env AI_MODEL)" ]; then
		die "--ai-model is required with the ollama sidecar. Pick one whose licence allows commercial use, e.g. qwen3:4b-instruct or granite3.3:2b (both Apache-2.0), and time it with scripts/sendwell/ai-bench.sh"
	fi
	REPO=$(cd "$(dirname "$0")/../.." && pwd)
	INSTALLER="$REPO/site/public/install.sh"
	[ -f "$INSTALLER" ] || die "cannot find $INSTALLER; run this from a Sendwell checkout"
	return 0
}

run_installer() {
	set -- --yes --dir "$DIR" --host "$HOST" --tls "$TLS" --registry "$PREFIX" --version "$TAG" \
		--components full --no-update-check --backup-dir "$BACKUP_DIR" --backup-keep "$BACKUP_KEEP"
	if [ -f "$DIR/.env" ]; then
		set -- "$@" --force
	fi
	if [ "$DRY" = 1 ]; then
		set -- "$@" --dry-run
	fi
	say "Running the self-host installer (images $PREFIX/*:$TAG)"
	CADDY_EMAIL=$ACME_EMAIL sh "$INSTALLER" "$@"
}

apply_env() {
	say "Writing Sendwell settings into $DIR/.env"
	# No outbound release checks and no self-update: updates go through update.sh.
	set_env UPDATE_CHECK_ENABLED false
	# The backend refuses to boot without a sender name for platform mail; the installer writes none.
	default_env EMAIL_NAME Sendwell
	if [ -n "$TRACKING" ]; then
		set_env TRACKING_DOMAIN "$TRACKING"
	fi
	if [ -n "$SMTP_HOST" ]; then
		[ -n "$SMTP_FROM" ] || die "--smtp-from is required with --smtp-host"
		set_env MAIL_TRANSPORT smtp
		set_env EMAIL_ADDRESS "$SMTP_FROM"
		set_env SMTP_HOST "$SMTP_HOST"
		set_env SMTP_PORT "$SMTP_PORT"
		set_env SMTP_USERNAME "$SMTP_USER"
		set_env SMTP_SECURITY starttls
		if [ -n "${SENDWELL_SMTP_PASSWORD:-}" ]; then
			set_env SMTP_PASSWORD "$SENDWELL_SMTP_PASSWORD"
		fi
	fi
	profiles=""
	for s in $SIDECARS; do
		profiles="${profiles:+$profiles,}$s"
	done
	set_env COMPOSE_PROFILES "$profiles"
	if has_sidecar ollama; then
		default_env AI_BASE_URL "http://ollama:11434/v1"
		if [ -n "$AI_MODEL" ]; then
			set_env AI_MODEL "$AI_MODEL"
		fi
	else
		drop_env_if AI_BASE_URL "http://ollama:11434/v1"
	fi
	if has_sidecar rspamd; then
		default_env RSPAMD_URL "http://rspamd:11333"
	else
		drop_env_if RSPAMD_URL "http://rspamd:11333"
	fi
	if has_sidecar searxng; then
		default_env SEARCH_SEARXNG_URL "http://searxng:8080"
		default_env LEAD_FINDER_SEARXNG_URL "http://searxng:8080"
		default_env SEARXNG_SECRET "$(random_hex)"
	else
		drop_env_if SEARCH_SEARXNG_URL "http://searxng:8080"
		drop_env_if LEAD_FINDER_SEARXNG_URL "http://searxng:8080"
	fi
	if has_sidecar gmaps; then
		default_env LEAD_FINDER_GMAPS_SIDECAR_URL "http://gmaps:8080"
	else
		drop_env_if LEAD_FINDER_GMAPS_SIDECAR_URL "http://gmaps:8080"
	fi
	return 0
}

# render_override prints docker-compose.override.yml: log rotation for every
# service the installer wrote, and the sidecars, each behind its own profile.
render_override() {
	cat <<'EOF'
# Sendwell additions, merged by docker compose on top of docker-compose.yml.
# Written by deploy/sendwell/install.sh on every run; change .env instead.
#
# Sidecars start only when their profile is in COMPOSE_PROFILES in .env:
#   COMPOSE_PROFILES=ollama,rspamd     then: docker compose up -d

x-logging: &logging
  driver: json-file
  options:
    max-size: "20m"
    max-file: "5"

services:
EOF
	for s in $1; do
		if [ "$s" = redis ]; then
			# Valkey (BSD-3) instead of Redis 7.4 (RSAL/SSPL). It cannot read a Redis 7.4
			# dump, so it gets its own volume; Redis held only caches and rate windows.
			cat <<EOF
  redis:
    image: \${SENDWELL_REDIS_IMAGE:-$VALKEY_IMAGE_DEFAULT}
    volumes:
      - \${SENDWELL_VALKEY_DATA:-sendwell_valkey}:/data
    logging: *logging
EOF
			continue
		fi
		printf '  %s:\n    logging: *logging\n' "$s"
	done
	cat <<EOF

  # Local AI. ollama-pull fetches \${AI_MODEL} on start; a CPU-only VPS wants a small model.
  ollama:
    image: \${SENDWELL_OLLAMA_IMAGE:-$OLLAMA_IMAGE_DEFAULT}
    profiles: ["ollama"]
    restart: unless-stopped
    environment:
      # Tool schemas alone outgrow Ollama's 4096-token default, so the assistant and MCP need more.
      OLLAMA_CONTEXT_LENGTH: \${OLLAMA_CONTEXT_LENGTH:-16384}
    volumes:
      - sendwell_ollama:/root/.ollama
    healthcheck:
      test: ["CMD", "ollama", "list"]
      interval: 30s
      timeout: 10s
      retries: 5
    logging: *logging

  ollama-pull:
    image: \${SENDWELL_OLLAMA_IMAGE:-$OLLAMA_IMAGE_DEFAULT}
    profiles: ["ollama"]
    restart: "no"
    environment:
      OLLAMA_HOST: http://ollama:11434
    entrypoint: ["ollama", "pull", "\${AI_MODEL:-}"]
    depends_on:
      ollama: { condition: service_healthy }
    logging: *logging

  # Spam scores for the public deliverability tools.
  rspamd:
    image: \${SENDWELL_RSPAMD_IMAGE:-$RSPAMD_IMAGE_DEFAULT}
    profiles: ["rspamd"]
    restart: unless-stopped
    logging: *logging

  # Web search for research and the lead finder. AGPL-3.0, run unmodified as its own container.
  searxng:
    image: \${SENDWELL_SEARXNG_IMAGE:-$SEARXNG_IMAGE_DEFAULT}
    profiles: ["searxng"]
    restart: unless-stopped
    environment:
      SEARXNG_SECRET: \${SEARXNG_SECRET:-}
    volumes:
      - ./sidecars/searxng:/etc/searxng
    logging: *logging

  # Google Maps lead source. It scrapes Google Maps, which may break Google's terms; your decision.
  gmaps:
    image: \${SENDWELL_GMAPS_IMAGE:-$GMAPS_IMAGE_DEFAULT}
    profiles: ["gmaps"]
    restart: unless-stopped
    command: ["-web", "-data-folder", "/gmapsdata"]
    volumes:
      - sendwell_gmaps:/gmapsdata
    logging: *logging

volumes:
  sendwell_ollama:
  sendwell_gmaps:
  sendwell_valkey:
EOF
}

write_sidecar_files() {
	mkdir -p "$DIR/sidecars/searxng"
	if [ ! -f "$DIR/sidecars/searxng/settings.yml" ]; then
		cp "$REPO/deploy/sendwell/searxng/settings.yml" "$DIR/sidecars/searxng/settings.yml"
	fi
	return 0
}

main() {
	parse "$@"
	command -v docker >/dev/null 2>&1 || die "docker is not installed"
	docker compose version >/dev/null 2>&1 || die "the docker compose plugin is not installed"

	run_installer
	if [ "$DRY" = 1 ]; then
		say "Dry run: the override below would be written to $DIR/docker-compose.override.yml"
		render_override "backend consumer worker web admin"
		return 0
	fi
	[ -f "$DIR/docker-compose.yml" ] || die "the installer did not write $DIR/docker-compose.yml"

	apply_env
	write_sidecar_files
	# Only the installer's own services get a logging block; naming one it did not write would fail.
	rm -f "$DIR/docker-compose.override.yml"
	services=$(compose config --services | tr '\n' ' ')
	render_override "$services" >"$DIR/docker-compose.override.yml.tmp"
	mv "$DIR/docker-compose.override.yml.tmp" "$DIR/docker-compose.override.yml"
	compose config --quiet || die "the merged compose file is not valid; see $DIR/docker-compose.override.yml"

	say "Starting with log rotation${SIDECARS:+ and sidecars: $SIDECARS}"
	compose pull --quiet --ignore-buildable 2>/dev/null || compose pull --quiet
	compose up -d --remove-orphans

	api=$(get_env API_PUBLIC_URL)
	track=$(get_env TRACKING_DOMAIN)
	cat <<EOF

Sendwell is starting in $DIR.

  Dashboard     $(get_env APP_URL)
  API           $api
  Tracking      $track

DNS: point these at this server's public IP before HTTPS can work:
  app.$HOST  api.$HOST  admin.$HOST  ws.$HOST  forms.$HOST  portal.$HOST  ${track:-track.$HOST}

Next:
  1. Check every service:     cd $DIR && docker compose ps
  2. Check the health page:   admin panel > Setup and health (port 25, tracking HTTPS, API, workers, sidecars)
  3. Prove a restore works:   $REPO/deploy/sendwell/restore-test.sh --dir $DIR
  4. Keep $DIR/keys-backup.txt somewhere off this server. Without it no backup can be restored.
EOF
	return 0
}

main "$@"
