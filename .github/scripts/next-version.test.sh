#!/usr/bin/env bash
# Self-check for next-version.sh: bash .github/scripts/next-version.test.sh
set -euo pipefail
script="$(dirname "$0")/next-version.sh"

fail=0
check() { # <want> <last version> <commit "subject\nbody">...
  local want=$1 last=$2 got
  shift 2
  got=$(printf '%s\0' "$@" | bash "$script" "$last")
  if [[ $got != "$want" ]]; then
    echo "FAIL: want '$want', got '$got' from $last for: $*"
    fail=1
  fi
}

check "" 1.2.3 $'docs: readme\n' $'ci: tweak\n' $'chore: tidy\n'
check 1.2.4 1.2.3 $'fix: bug (#1)\n'
check 1.2.4 1.2.3 $'chore(deps): bump node (#2)\n'
check 1.3.0 1.2.3 $'fix: a\n' $'feat(ui): b\n' $'docs: c\n'
check 2.0.0 1.2.3 $'feat!: drop api\n'
check 2.0.0 1.2.3 $'refactor(db)!: new schema\n'
check 2.0.0 1.2.3 $'feat: x\n\nBREAKING CHANGE: y'
check "" 1.2.3 $'chore: x\n\n* feat: squashed commit line\nfix: not a subject'
check 1.0.0 "" $'docs: x\n' $'fix: y\n'
check "" "" $'docs: x\n'
check 1.9.10 1.9.9 'fix: no body, no newline'

# git log -z leaves no NUL after the last commit.
got=$(printf 'docs: a\n\0fix: b\n' | bash "$script" 0.1.0)
[[ $got == 0.1.1 ]] || { echo "FAIL: last commit without NUL: got '$got'"; fail=1; }

if bash "$script" v1.2.3 </dev/null 2>/dev/null; then
  echo "FAIL: accepted v1.2.3"
  fail=1
fi

((fail == 0)) && echo "next-version: all checks passed"
exit "$fail"
