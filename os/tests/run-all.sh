#!/usr/bin/env bash
# Run every NEXIQ OS test suite and report a total.
#
# Suites marked [build-gated] in their own comments need a completed build;
# image-layout.sh takes IMG=<path to sdcard.img> to enable those assertions.
# os/tests/hardware-checklist.md is a manual procedure and is not run here.
cd "$(dirname "$0")/../.." || exit 1

total=0
failed=0
failing_suites=""

for t in os/tests/*.sh; do
	case "$t" in
		# verify-image.sh is [build-gated] and takes a board argument: it needs a
		# completed build, so it is run explicitly, not as part of the default suite.
		*/assert.sh|*/run-all.sh|*/verify-image.sh) continue ;;
	esac
	name="$(basename "$t")"
	if out=$(bash "$t" 2>&1); then
		n=$(printf '%s' "$out" | grep -c '^ok:')
		total=$((total + n))
		printf '%-28s PASS (%s)\n' "$name" "$n"
	else
		printf '%-28s FAIL\n' "$name"
		printf '%s\n' "$out" | grep '^FAIL:' | sed 's/^/    /'
		failed=$((failed + 1))
		failing_suites="${failing_suites} ${name}"
	fi
done

printf '\n%s assertions across the suites\n' "$total"
if [ "$failed" -gt 0 ]; then
	printf '%s suite(s) failing:%s\n' "$failed" "$failing_suites" >&2
	exit 1
fi
printf 'all suites passing\n'
