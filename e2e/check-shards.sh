#!/usr/bin/env bash
set -euo pipefail

shard=$1
index=$2
total=$3

if [ "$shard" -ne $((index + 1)) ]; then
  echo "::error::Job $((index + 1)) of $total runs shard $shard; the shards must be numbered 1 to $total in order."
  exit 1
fi

lists=$(mktemp -d)
trap 'rm -rf "$lists"' EXIT

list() {
  npx playwright test --list "$@" | sed -n '/ › /p'
}

list | sort > "$lists/whole"
: > "$lists/joined"
for n in $(seq 1 "$total"); do
  list --shard="$n/$total" > "$lists/$n"
  echo "Shard $n/$total: $(wc -l < "$lists/$n") tests."
  cat "$lists/$n" >> "$lists/joined"
done
sort "$lists/joined" -o "$lists/joined"
echo "Whole suite: $(wc -l < "$lists/whole") tests. This job runs shard $shard/$total."

if [ ! -s "$lists/$shard" ]; then
  echo "::error::Shard $shard/$total has no tests to run."
  exit 1
fi
if ! diff "$lists/whole" "$lists/joined"; then
  echo "::error::The tests listed by the $total shards are not exactly the whole suite."
  exit 1
fi
