#!/usr/bin/env bash
# cli-demo.sh - record docs/images/cli-light.gif and cli-dark.gif: overwatch init, check and serve on a made-up repo in a home folder of its own.
# Needs Go, Git and Docker, which runs VHS, the terminal recorder.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
shop="$work/you/src/shop"
mkdir -p "$work/bin" "$shop/docs/decisions"
[ -f web/static/dist/manifest.json ] || go run ./cmd/build >/dev/null
CGO_ENABLED=0 go build -ldflags "-X main.release=v$(sed -n 's/.*overwatch:\([0-9][0-9.]*\).*/\1/p' examples/compose.yaml) -X main.commit=$(command git rev-parse --short HEAD)" -o "$work/bin/overwatch" ./cmd/overwatch

cat >"$shop/README.md" <<'MD'
# Shop
Status: building
MD
cat >"$shop/ROADMAP.md" <<'MD'
# Roadmap

## Milestone 1 - Rollouts

| State       | Ref | Task                          | Depends on |
| ----------- | --- | ----------------------------- | ---------- |
| Done        | 1.1 | canary for the web deployment |            |
| Done        | 1.2 | roll back when errors rise    | 1.1        |
| In progress | 1.3 | the same for the workers      | 1.2        |

## Milestone 2 - Alerts

| State       | Ref | Task                          | Depends on |
| ----------- | --- | ----------------------------- | ---------- |
| Todo        | 2.1 | one alert for each rollout    | 1.3        |
| Todo        | 2.2 | **you**: choose who is paged  | 2.1        |
MD
cat >"$shop/docs/decisions/0001-canary-first.md" <<'MD'
# 1. Canary first

Status: accepted

Date: 2027-01-08
MD
git() { command git -C "$shop" -c user.name=example -c user.email=example@example.com -c init.defaultBranch=main "$@"; }
git init -q
git remote add origin https://github.com/you/shop.git
git add .
git commit -q -m "The plan"

record() { # the theme's name in the file and in VHS; each has a home folder of its own, because the demo writes to it
  cp -r "$work/you" "$work/$1"
  sed -e "s/cli-dark/cli-$1/" -e "s/OneHalfDark/$2/" scripts/cli.tape >"$work/$1.tape"
  docker run --rm --network none --user "$(id -u):$(id -g)" -v "$work/bin:/demo-bin:ro" -v "$work/$1:/home/you" \
    -v "$work/$1.tape:/cli.tape:ro" -v "$PWD/docs/images:/out" -w /out ghcr.io/charmbracelet/vhs:v2.0.0 /cli.tape >/dev/null
  echo "docs/images/cli-$1.gif: $(du -h "docs/images/cli-$1.gif" | cut -f1)"
}
record dark OneHalfDark &
dark=$!
record light OneHalfLight
wait "$dark"
