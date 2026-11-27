#!/bin/sh
# Builds Sendwell's own release images and, with --push, pushes them.
#
#   deploy/sendwell/build-images.sh --prefix ghcr.io/kindwell/sendwell --push
#   deploy/sendwell/build-images.sh --prefix localhost:5001/sendwell --only backend,web --push
#
# Every image is tagged <prefix>/<service>:<tag>. The tag defaults to
# sendwell-<short commit>, plus -dirty when the tree has uncommitted changes, so
# a running instance always names the commit it came from. Run it from a clean
# checkout of the commit you want to deploy. Needs docker with buildx.
set -eu

SERVICES="backend consumer worker forms portal updater tracking realtime web admin"

usage() {
	cat <<'EOF'
Usage: deploy/sendwell/build-images.sh [options]

  --prefix PREFIX     Registry and namespace, e.g. ghcr.io/kindwell/sendwell  (SENDWELL_IMAGE_PREFIX)
  --tag TAG           Image tag; default sendwell-<short commit>              (SENDWELL_TAG)
  --platform LIST     e.g. linux/amd64 or linux/amd64,linux/arm64; default linux/amd64
  --only LIST         Comma-separated subset of: backend consumer worker forms portal updater tracking realtime web admin
  --push              Push after building (a multi-platform build needs it)
  --print             Print the tag it would use and stop
  -h, --help          This
EOF
}

die() {
	printf 'build-images: %s\n' "$1" >&2
	exit 1
}

# context_for and dockerfile_for mirror the build entries in docker-compose.yml.
context_for() {
	case "$1" in
	tracking) printf './tracking' ;;
	web) printf './web' ;;
	admin) printf './admin' ;;
	*) printf '.' ;;
	esac
}

dockerfile_for() {
	case "$1" in
	tracking) printf './tracking/Dockerfile' ;;
	web) printf './web/Dockerfile' ;;
	admin) printf './admin/Dockerfile' ;;
	*) printf 'deploy/docker/%s.Dockerfile' "$1" ;;
	esac
}

default_tag() {
	_sha=$(git rev-parse --short=12 HEAD 2>/dev/null) || die "not a git checkout; pass --tag"
	_dirty=""
	if [ -n "$(git status --porcelain 2>/dev/null)" ]; then
		_dirty="-dirty"
	fi
	printf 'sendwell-%s%s' "$_sha" "$_dirty"
}

main() {
	PREFIX=${SENDWELL_IMAGE_PREFIX:-}
	TAG=${SENDWELL_TAG:-}
	PLATFORM=linux/amd64
	ONLY=""
	PUSH=0
	PRINT=0
	while [ $# -gt 0 ]; do
		case "$1" in
		--prefix) PREFIX=${2:-}; shift 2 ;;
		--tag) TAG=${2:-}; shift 2 ;;
		--platform) PLATFORM=${2:-}; shift 2 ;;
		--only) ONLY=$(printf '%s' "${2:-}" | tr ',' ' '); shift 2 ;;
		--push) PUSH=1; shift ;;
		--print) PRINT=1; shift ;;
		-h | --help) usage; return 0 ;;
		*) usage >&2; die "unknown option: $1" ;;
		esac
	done

	cd "$(dirname "$0")/../.."
	[ -n "$TAG" ] || TAG=$(default_tag)
	if [ "$PRINT" = 1 ]; then
		printf '%s\n' "$TAG"
		return 0
	fi
	[ -n "$PREFIX" ] || die "set --prefix (or SENDWELL_IMAGE_PREFIX) to your registry, e.g. ghcr.io/kindwell/sendwell"
	case "$PLATFORM" in
	*,*) [ "$PUSH" = 1 ] || die "a multi-platform build cannot be loaded locally; add --push" ;;
	esac

	selected=${ONLY:-$SERVICES}
	for s in $selected; do
		case " $SERVICES " in
		*" $s "*) ;;
		*) die "unknown service: $s" ;;
		esac
	done

	commit=$(git rev-parse HEAD 2>/dev/null || printf 'unknown')
	built=$(date -u +%Y-%m-%dT%H:%M:%SZ)
	output="--load"
	[ "$PUSH" = 1 ] && output="--push"

	for s in $selected; do
		printf '==> %s/%s:%s (%s)\n' "$PREFIX" "$s" "$TAG" "$PLATFORM"
		docker buildx build \
			--platform "$PLATFORM" \
			--file "$(dockerfile_for "$s")" \
			--build-arg "VERSION=$TAG" \
			--build-arg "COMMIT=$commit" \
			--build-arg "BUILT_AT=$built" \
			--tag "$PREFIX/$s:$TAG" \
			"$output" \
			"$(context_for "$s")"
	done
	printf 'Built %s with tag %s\n' "$selected" "$TAG"
	printf 'Install or update with: SENDWELL_IMAGE_PREFIX=%s SENDWELL_TAG=%s\n' "$PREFIX" "$TAG"
	return 0
}

main "$@"
