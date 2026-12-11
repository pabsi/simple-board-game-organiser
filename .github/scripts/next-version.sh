#!/usr/bin/env bash
# Prints the next release version (X.Y.Z) from Conventional Commits, or nothing when no release is due.
# Usage: git log -z --format='%s%n%b' <range> | next-version.sh <last version X.Y.Z, or "" for none>
# "type!:" or a BREAKING CHANGE footer -> major; feat -> minor; fix and chore(deps) -> patch; the rest -> none.
# With no last version, any releasable commit gives 1.0.0.
set -euo pipefail

last=${1:-}
if [[ -n $last && ! $last =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "next-version: not X.Y.Z: $last" >&2
  exit 1
fi

breaking_re='^[a-z]+(\([^)]*\))?!:'
feat_re='^feat(\([^)]*\))?:'
patch_re='^(fix(\([^)]*\))?|chore\(deps\)):'

bump=0 # 0 none, 1 patch, 2 minor, 3 major
# "|| -n": git log -z puts no NUL after the last commit.
while IFS= read -r -d '' commit || [[ -n $commit ]]; do
  subject=${commit%%$'\n'*}
  body=${commit#"$subject"}
  if [[ $subject =~ $breaking_re ]] || grep -qE '^BREAKING[ -]CHANGE:' <<<"$body"; then level=3
  elif [[ $subject =~ $feat_re ]]; then level=2
  elif [[ $subject =~ $patch_re ]]; then level=1
  else level=0
  fi
  if ((level > bump)); then bump=$level; fi
done

((bump)) || exit 0
if [[ -z $last ]]; then
  echo 1.0.0
  exit 0
fi
IFS=. read -r major minor patch <<<"$last"
case $bump in
  3) echo "$((major + 1)).0.0" ;;
  2) echo "$major.$((minor + 1)).0" ;;
  1) echo "$major.$minor.$((patch + 1))" ;;
esac
