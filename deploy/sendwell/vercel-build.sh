#!/bin/sh
# Vercel build for the web dashboard and the admin panel; Vercel runs it from
# the app's own directory (web/ or admin/), as set in vercel.json.
#
# The container renders config.js at start from its environment. Vercel has no
# container start, so the same entrypoint renders it here, at build time, from
# the project's environment variables (build:pages). The dashboard's content
# security policy is computed in the same step; Vercel cannot send a header
# computed during the build, so it goes into index.html as a meta tag, which
# browsers enforce the same way (frame-ancestors is the one directive a meta tag
# cannot carry, and X-Frame-Options: DENY in vercel.json covers it).
set -eu

fail() {
	printf 'vercel-build: %s\n' "$1" >&2
	exit 1
}

inject_csp() {
	policy=$(sed -e 's/frame-ancestors[^;]*;\{0,1\}//' -e 's/;[[:space:]]*$//' -e 's/[[:space:]][[:space:]]*/ /g' dist/csp-policy.txt)
	case "$policy" in
	*\"*) fail "the content security policy holds a double quote and cannot go into a meta tag" ;;
	esac
	CSP_POLICY="$policy" awk '
		!done && /<head[^>]*>/ {
			sub(/<head[^>]*>/, "&\n    <meta http-equiv=\"Content-Security-Policy\" content=\"" ENVIRON["CSP_POLICY"] "\">")
			done = 1
		}
		{ print }
		END { if (!done) exit 1 }' dist/index.html >dist/index.html.new || fail "dist/index.html has no <head> to carry the policy"
	mv dist/index.html.new dist/index.html
	return 0
}

main() {
	[ -n "${WARMBLY_API_URL:-}" ] || fail "set WARMBLY_API_URL in the Vercel project (for example https://api.example.com); without it the app has no API to talk to"
	pnpm run build:pages
	[ -f dist/config.js ] || fail "build:pages wrote no dist/config.js"
	if [ -f dist/csp-policy.txt ]; then
		inject_csp
	fi
	# Cloudflare Pages files and the policy's working files; Vercel takes its rules from vercel.json.
	rm -f dist/_headers dist/_redirects dist/csp-policy.txt dist/csp-template.txt dist/csp-origins.txt
	return 0
}

main "$@"
