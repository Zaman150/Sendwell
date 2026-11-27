#!/bin/sh
# Times an Ollama model on Sendwell-shaped work (tag one reply, draft one answer).
#
#   scripts/sendwell/ai-bench.sh [model] [ollama url]
#   scripts/sendwell/ai-bench.sh qwen3:4b-instruct http://localhost:11434
#
# Run it on the machine that will host Ollama; numbers from another machine do
# not carry over. Needs only curl and awk. Pull the model first.
set -eu

field() {
	# The first numeric value of a top-level JSON field.
	printf '%s' "$1" | tr ',' '\n' | awk -F: -v k="\"$2\"" '$1==k {gsub(/[^0-9.]/,"",$2); print $2; exit}'
}

run() {
	name=$1; prompt=$2; format=$3; predict=$4
	body=$(printf '{"model":"%s","prompt":"%s",%s"stream":false,"keep_alive":"10m","options":{"temperature":0,"num_predict":%s}}' \
		"$MODEL" "$prompt" "$format" "$predict")
	start=$(date +%s)
	out=$(curl -sS -m 600 "$URL/api/generate" -d "$body")
	end=$(date +%s)
	n=$(field "$out" eval_count); d=$(field "$out" eval_duration); l=$(field "$out" load_duration)
	if [ -z "$n" ] || [ -z "$d" ]; then
		printf '%s: no answer from %s: %s\n' "$name" "$URL" "$(printf '%s' "$out" | cut -c1-200)"
		return 1
	fi
	awk -v name="$name" -v wall=$((end - start)) -v n="$n" -v d="$d" -v l="${l:-0}" \
		'BEGIN { printf "%s: %ds wall, %.1f tokens/s, %d tokens, model load %.1fs\n", name, wall, n/(d/1e9), n, l/1e9 }'
	printf '  answer: %s\n' "$(printf '%s' "$out" | sed -n 's/.*"response":"\(.*\)","done".*/\1/p' | cut -c1-300)"
	return 0
}

main() {
	MODEL=${1:-qwen3:4b-instruct}
	URL=${2:-http://localhost:11434}
	reply='Hoi, bedankt voor je mail. Klinkt interessant, maar wat kost dit per maand? We gebruiken nu Lemlist. Kunnen we volgende week even bellen? Groet, Sanne'
	tag="Classify this reply to a cold email. Answer JSON only with intent (agreed, scheduling, not_now, not_interested, wrong_person, opt_out, question), asks_for_call, mentions_pricing, mentions_competitor. Reply: $reply"
	draft="Write a friendly reply of at most 80 words in the language of this message, offering two call times next week and saying pricing starts at 49 euro per month. Message: $reply"
	printf 'Model %s at %s\n' "$MODEL" "$URL"
	run "first call (includes loading)" "$tag" '"format":"json",' 80
	run "tag a reply" "$tag" '"format":"json",' 80
	run "draft a reply" "$draft" '' 160
	return 0
}

main "$@"
