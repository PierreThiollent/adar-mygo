#!/bin/sh
# Generate the tiny offline fixture from scratch. No access to the project's history,
# hooks, credentials, signing identity, remotes or real code is needed.
set -eu
dest="${1:-$PWD/public/adar-lab.bundle}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME='Adar Demo' GIT_AUTHOR_EMAIL='demo@example.com'
export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"
export GIT_AUTHOR_DATE='2026-01-10T10:00:00Z' GIT_COMMITTER_DATE='2026-01-10T10:00:00Z'
(
  cd "$tmp"
  git init -q --object-format=sha1 -b main demo
  cd demo
  record() { git add . && git commit -q -m "$1"; }
  mkdir src
  printf 'export const minNights = 1\n' > src/rules.ts
  cat > src/checkout.ts <<'EOF'
export function acceptsStay(nights: number, holiday: boolean) {
  return nights > 2
}
EOF
  record 'Add booking rules'
  git tag v1-good
  git tag old-base
  git switch -q -c pr42
  printf 'export const tax = 0.1\n' > src/tax.ts
  record 'Set tax rate'
  printf 'export const currency = "EUR"\n' > src/currency.ts
  record 'Set currency'
  git tag reviewed
  git switch -q main
  printf '# Booking demo\n' > README.md
  record 'Describe the project'
  git tag new-base
  git switch -q pr42
  git rebase -q main
  git tag rebased
  printf 'export const currency = "GBP"\n' > src/currency.ts
  record 'Correct currency'
  git tag current
  git switch -q main
  printf 'export const guests = 1\n' > src/guests.ts
  record 'Add guest count'
  git branch fix/tax
  printf 'export const minNights = 2\n' > src/rules.ts
  record 'Change minimum stay'
  printf 'export const price = 120\n' > src/price.ts
  record 'Show nightly rate'
  git tag v2-bad
  git switch -q -c holiday
  sed 's/return nights > 2/return holiday ? nights >= 3 : nights >= 1/' src/checkout.ts > new
  mv new src/checkout.ts
  record 'Set holiday minimum'
  git switch -q main
  sed 's/return nights > 2/return nights >= 2/' src/checkout.ts > new
  mv new src/checkout.ts
  record 'Accept exactly two nights'
  git tag before-cart
  git switch -q -c feat/cart
  printf 'export const cart = []\n' > src/cart.ts
  record 'Add guest cart'
  git switch -q main
  git merge --squash feat/cart >/dev/null
  record 'Ship guest cart'
  git switch -q -c review-demo
  printf 'export const debug = true\n' > src/debug.ts
  record 'Add debug flag'
  git switch -q main
  git bundle create "$tmp/adar-lab.bundle" --branches --tags HEAD
  git bundle verify "$tmp/adar-lab.bundle"
  git range-diff --no-color old-base..reviewed new-base..current
)
cp "$tmp/adar-lab.bundle" "$dest"
