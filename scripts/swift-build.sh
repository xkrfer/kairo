#!/bin/sh

# SwiftPM's deprecated native build system is required for the standalone
# Command Line Tools SDK on this host. It emits the same deprecation notice
# once for each invocation, so remove only that known notice and preserve all
# other diagnostics and the original exit status.
output=$(mktemp)
trap 'rm -f "$output"' EXIT

if swift "$@" >"$output" 2>&1; then
    status=0
else
    status=$?
fi

sed "/warning: '--build-system native' has been deprecated and will be removed in a future release;/d" "$output"
exit "$status"
