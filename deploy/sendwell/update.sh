#!/bin/sh
# Sendwell's update procedure, in three steps that stop on the first failure.
#
#   On your build machine, in a clean checkout of main:
#     deploy/sendwell/update.sh merge              fetch upstream, merge it on a branch, run every check
#     deploy/sendwell/update.sh check              the same checks, after resolving a conflict by hand
#     (review the branch, merge it into main, push)
#     deploy/sendwell/update.sh build --prefix ghcr.io/kindwell/sendwell
#
#   On the VPS:
#     deploy/sendwell/update.sh deploy --tag sendwell-<commit> [--dir /opt/sendwell]
#
# deploy takes a backup first, switches the image tag, pulls, restarts and waits
# for the backend. Rolling back is the same command with the previous tag, but
# migrations only go forward: restore the pre-update backup if the new release
# changed the schema and must be undone. See sendwell-docs/deploy.md.
set -eu

say() { printf '==> %s\n' "$1"; }
die() {
	printf 'update: %s\n' "$1" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Usage:
  deploy/sendwell/update.sh merge  [--ref upstream/main] [--skip-checks]
  deploy/sendwell/update.sh check
  deploy/sendwell/update.sh build  --prefix PREFIX [--tag TAG] [--platform linux/amd64]
  deploy/sendwell/update.sh deploy --tag TAG [--dir /opt/sendwell]
EOF
}

repo_root() {
	git rev-parse --show-toplevel 2>/dev/null || die "run this inside the Sendwell checkout"
}

run_checks() {
	say "Rebrand check"
	scripts/sendwell/rebrand.sh --check
	say "Go: format, migrations, lint, tests"
	[ -z "$(gofmt -l cmd internal)" ] || die "gofmt would change files; run make fmt"
	make check-migrations
	if command -v golangci-lint >/dev/null 2>&1; then
		golangci-lint run ./...
	else
		printf 'update: golangci-lint not installed, skipping lint (CI still runs it)\n' >&2
	fi
	go test ./...
	for tree in web admin; do
		say "$tree: typecheck, lint, tests"
		(cd "$tree" && pnpm install --frozen-lockfile >/dev/null && pnpm typecheck && pnpm lint && pnpm exec vitest run)
	done
	return 0
}

cmd_merge() {
	ref=upstream/main
	skip=0
	while [ $# -gt 0 ]; do
		case "$1" in
		--ref) ref=${2:-}; shift 2 ;;
		--skip-checks) skip=1; shift ;;
		*) usage >&2; die "unknown option: $1" ;;
		esac
	done
	cd "$(repo_root)"
	[ -z "$(git status --porcelain)" ] || die "the working tree has uncommitted changes; commit or stash them first"
	git remote get-url upstream >/dev/null 2>&1 || die "no 'upstream' remote; add it: git remote add upstream https://github.com/warmbly/warmbly.git"
	say "Fetching upstream"
	git fetch upstream
	upstream_sha=$(git rev-parse --short=12 "$ref")
	branch="merge/upstream-$(date -u +%Y-%m-%d)-$upstream_sha"
	git switch -c "$branch"
	say "Merging $ref ($upstream_sha) on $branch"
	if ! git merge --no-ff --no-edit -m "feat: merge upstream warmbly/warmbly $upstream_sha into Sendwell" "$ref"; then
		cat >&2 <<EOF
update: the merge stopped on conflicts. Resolve them on $branch as in
sendwell-docs/upstream-merges.md (take upstream's side of rebranded lines, then
run scripts/sendwell/rebrand.sh), commit, then run every check with:
  deploy/sendwell/update.sh check
EOF
		exit 1
	fi
	scripts/sendwell/rebrand.sh
	if [ -n "$(git status --porcelain)" ]; then
		git add -A
		git commit -q -m "feat: reapply the Sendwell rebrand after merging upstream $upstream_sha"
	fi
	if [ "$skip" = 0 ]; then
		run_checks
	fi
	say "Merged and checked on $branch. Review it, merge it into main, then run: deploy/sendwell/update.sh build"
	return 0
}

cmd_build() {
	cd "$(repo_root)"
	[ -z "$(git status --porcelain)" ] || die "build from a clean checkout, so the tag names exactly what is deployed"
	deploy/sendwell/build-images.sh --push "$@"
}

cmd_deploy() {
	tag=""
	dir=/opt/sendwell
	while [ $# -gt 0 ]; do
		case "$1" in
		--tag) tag=${2:-}; shift 2 ;;
		--dir) dir=${2:-}; shift 2 ;;
		*) usage >&2; die "unknown option: $1" ;;
		esac
	done
	[ -n "$tag" ] || die "--tag is required: the tag update.sh build printed"
	[ -f "$dir/.env" ] || die "no install in $dir"
	cd "$dir"
	previous=$(sed -n 's/^WARMBLY_TAG=//p' .env | tail -n 1)
	[ "$previous" != "$tag" ] || die "$tag is already deployed"

	say "Backing up before the update"
	if [ -x ./backup.sh ]; then
		./backup.sh
	else
		docker compose exec -T backend warmblyctl backup --out "/data/blobs/pre-update-$previous.tar.gz" --force
		printf 'update: no backup.sh; the bundle is in the blob volume as pre-update-%s.tar.gz\n' "$previous" >&2
	fi

	say "Switching $previous -> $tag"
	tmp=".env.update.$$"
	awk -v v="$tag" '/^WARMBLY_TAG=/ { print "WARMBLY_TAG=" v; next } { print }' .env >"$tmp"
	cat "$tmp" >.env
	rm -f "$tmp"
	if ! docker compose pull --quiet; then
		awk -v v="$previous" '/^WARMBLY_TAG=/ { print "WARMBLY_TAG=" v; next } { print }' .env >"$tmp"
		cat "$tmp" >.env
		rm -f "$tmp"
		die "pulling $tag failed, so nothing was restarted and WARMBLY_TAG is back on $previous"
	fi
	docker compose up -d --remove-orphans

	say "Waiting for the backend"
	i=0
	until [ "$(docker inspect -f '{{.State.Health.Status}}' "$(docker compose ps -q backend)" 2>/dev/null)" = healthy ]; do
		i=$((i + 1))
		if [ "$i" -ge 90 ]; then
			docker compose logs --tail 50 backend >&2 || true
			die "the backend is not healthy after 3 minutes. Roll back with: deploy/sendwell/update.sh deploy --tag $previous --dir $dir (restore the backup above if the new release migrated the schema)"
		fi
		sleep 2
	done
	docker compose ps
	say "Deployed $tag. Check the admin panel's Setup and health page, then send yourself a test campaign."
	return 0
}

main() {
	sub=${1:-}
	[ $# -gt 0 ] && shift
	case "$sub" in
	merge) cmd_merge "$@" ;;
	check) cd "$(repo_root)" && run_checks ;;
	build) cmd_build "$@" ;;
	deploy) cmd_deploy "$@" ;;
	-h | --help | "") usage ;;
	*) usage >&2; die "unknown step: $sub" ;;
	esac
}

main "$@"
