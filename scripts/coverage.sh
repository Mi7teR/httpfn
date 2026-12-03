#!/usr/bin/env bash
#
# Runs every module's tests with coverage and merges the profiles into one.
# The adapters are separate modules, so a plain "go test ./..." at the root
# never reaches them. chifn has no code of its own and adds nothing.
#
# Usage: scripts/coverage.sh <merged.out>
# Prints one line per module and a total, as "<name> <percent>".
set -euo pipefail

out="${1:?usage: coverage.sh <merged.out>}"
root="$(cd "$(dirname "$0")/.." && pwd)"
modules=(. ginfn echofn fiberfn fasthttpfn)

# Percent of statements covered in a profile, computed from the profile itself
# so it needs no go.work to find the adapters' sources.
percent() {
	awk 'NR > 1 { total += $2; if ($3 > 0) covered += $2 }
		END { if (total == 0) print "0.0"; else printf "%.1f\n", covered * 100 / total }' "$1"
}

echo "mode: atomic" > "$out"
tmp="$(mktemp -d)"
for m in "${modules[@]}"; do
	name="${m/#./core}"
	(cd "$root/$m" && go test -race -covermode=atomic -coverprofile="$tmp/$name.out" ./... > /dev/null)
	echo "$name $(percent "$tmp/$name.out")"
	tail -n +2 "$tmp/$name.out" >> "$out"
done
echo "total $(percent "$out")"
