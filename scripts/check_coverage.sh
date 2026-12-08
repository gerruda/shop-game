#!/usr/bin/env bash
# Usage: check_coverage.sh <profile.out> <threshold-percent> <label>
# Fails (exit 1) when the total coverage in the profile is below the threshold.
set -euo pipefail
export LC_ALL=C  # stable decimal separator for awk/printf

profile="${1:?usage: check_coverage.sh <profile> <threshold> <label>}"
threshold="${2:?threshold percent required}"
label="${3:-coverage}"

if [[ ! -f "$profile" ]]; then
  echo "coverage profile not found: $profile" >&2
  exit 1
fi

total="$(go tool cover -func="$profile" | awk '/^total:/ {gsub(/%/,"",$3); print $3}')"
if [[ -z "$total" ]]; then
  echo "could not parse total coverage from $profile" >&2
  exit 1
fi

awk -v t="$total" -v th="$threshold" -v l="$label" 'BEGIN {
  printf "%-12s coverage: %5.1f%%  (required >= %s%%)\n", l, t, th
  if (t + 0 < th + 0) {
    printf "FAIL: %s coverage %.1f%% is below %s%%\n", l, t, th
    exit 1
  }
  printf "OK: %s coverage passed\n", l
}'
