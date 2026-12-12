#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || ! $1 =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
    printf 'Использование: %s v0.1.0\n' "$0" >&2
    exit 1
fi
version=$1

cd -- "$(dirname -- "$0")/.."
if [[ $(git branch --show-current) != main || -n $(git status --porcelain) ]]; then
    printf 'Для релиза нужна ветка main с чистым рабочим деревом.\n' >&2
    exit 1
fi

git fetch origin main --tags
commit=$(git rev-parse HEAD)
if [[ $commit != $(git rev-parse FETCH_HEAD) ]]; then
    printf 'Локальная ветка main должна совпадать с main на origin.\n' >&2
    exit 1
fi

tag_ref="refs/tags/$version"
if git show-ref --verify --quiet "$tag_ref" && [[ $(git rev-parse "$tag_ref^{commit}") != "$commit" ]]; then
    printf 'Тег %s уже указывает на другой коммит.\n' "$version" >&2
    exit 1
fi

repo=$(gh repo view "$(git remote get-url origin)" --json nameWithOwner --jq .nameWithOwner)
make test
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 GOFLAGS=-tags=timetzdata make build
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GOFLAGS=-tags=timetzdata make build
awk '{ sub(/\r$/, ""); printf "%s\r\n", $0 }' scripts/tg-photos-deleter.bat > binaries/tg-photos-deleter.bat

archive="binaries/tg-photos-deleter-${version}.tar.gz"
tar -czf "$archive" -C "$PWD/binaries" \
    tg-photos-deleter tg-photos-deleter.exe tg-photos-deleter.bat \
    -C "$PWD" README.md .env.example

if ! git show-ref --verify --quiet "$tag_ref"; then
    git tag -a "$version" -m "Release $version" "$commit"
fi
git push origin "$tag_ref"
gh release create "$version" "$archive" --repo "$repo" --verify-tag --generate-notes
