#!/bin/sh
# Rewrites the product name in visible text from Warmbly to Sendwell.
#
#   scripts/sendwell/rebrand.sh          apply
#   scripts/sendwell/rebrand.sh --check  exit 1 when a file still needs it
#
# Re-run after every upstream merge: take upstream's side of a conflict on a
# rebranded line, then run this. Plumbing is left alone on purpose: headers
# (X-Warmbly-*), user agents, identifiers, env vars, comments, Go import paths
# and "Warmbly Cloud", which names a third-party service, not this product.
# Files whose path contains "sendwell" are ours and are never rewritten.
set -eu

main() {
	mode=apply
	if [ "${1:-}" = "--check" ]; then
		mode=check
	fi
	root=$(git rev-parse --show-toplevel)
	cd "$root"
	SENDWELL_DOCS_URL=${SENDWELL_DOCS_URL:-https://github.com/Zaman150/Sendwell/tree/main/sendwell-docs}
	export SENDWELL_DOCS_URL

	list=$(mktemp)
	{
		frontend_files | sed 's/^/frontend /'
		go_files | sed 's/^/go /'
	} > "$list"
	changed=$(perl -e "$PERL_REWRITE" "$mode" < "$list")
	rm -f "$list"

	# A longer name can shift gofmt alignment, so rewritten Go files are formatted again.
	if [ "$mode" = apply ] && [ -n "$changed" ] && command -v gofmt >/dev/null 2>&1; then
		echo "$changed" | grep "\.go$" | xargs gofmt -w
	fi

	if [ "$mode" = check ] && [ -n "$changed" ]; then
		echo "$changed"
		echo "rebrand: the files above still show Warmbly; run scripts/sendwell/rebrand.sh" >&2
		return 1
	fi
	return 0
}

frontend_files() {
	git ls-files -- \
		'web/src/*.ts' 'web/src/*.tsx' 'web/src/*.css' \
		'admin/src/*.ts' 'admin/src/*.tsx' 'admin/src/*.css' \
		'portal/src/*.ts' 'portal/src/*.tsx' 'portal/worker/*.ts' \
		'forms/src/*.ts' 'forms/src/*.tsx' \
		'web/index.html' 'admin/index.html' 'portal/index.html' 'forms/index.html' \
		'web/public/*.html' 'web/public/*.webmanifest' 'admin/public/*.webmanifest' \
		| grep -iv sendwell || true
}

go_files() {
	git ls-files -- 'internal/*.go' 'cmd/*.go' | grep -iv sendwell || true
}

# Reads "KIND PATH" lines; rewrites each file (or, in check mode, only names it) when the transform changes it.
# shellcheck disable=SC2016 # perl code, expanded by perl, not the shell
PERL_REWRITE='
my $mode = shift @ARGV;
my $docs = $ENV{SENDWELL_DOCS_URL};
sub prose {
	my ($s, $kind) = @_;
	# A user agent (Warmbly/1.0) keeps its name: any slash after it in Go, a version in TS, where a slash may end a regex.
	my $agent = $kind eq "go" ? qr{/} : qr{/\d};
	$s =~ s{https://docs\.warmbly\.com(?:/[^\s"\x27`)<>\]]*)?}{$docs}g;
	$s =~ s{(?<![\w-])Warmbly(?!\w|-|$agent|\.\w| Cloud)}{Sendwell}g;
	return $s;
}
while (my $line = <STDIN>) {
	chomp $line;
	my ($kind, $path) = split / /, $line, 2;
	open(my $in, "<", $path) or next;
	local $/; my $src = <$in>; close $in;
	next unless $src =~ /Warmbly|docs\.warmbly\.com/;
	my $out = $src;
	if ($kind eq "go") {
		$out =~ s{(//[^\n]*|/\*.*?\*/|"(?:[^"\\\n]|\\.)*"|`[^`]*`|\x27(?:[^\x27\\\n]|\\.)*\x27)}{
			my $t = $1;
			($t =~ /^["`]/) ? prose($t, $kind) : $t;
		}gse;
	} else {
		$out = join "", map {
			/^\s*(?:\/\/|\/\*|\*|\{\/\*|<!--)/ ? $_ : prose($_, $kind)
		} split /(?<=\n)/, $src;
	}
	next if $out eq $src;
	print "$path\n";
	next if $mode eq "check";
	open(my $o, ">", $path) or die "$path: $!";
	print $o $out; close $o;
}
'

main "$@"
