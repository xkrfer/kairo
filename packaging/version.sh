#!/usr/bin/env bash
set -euo pipefail

pattern='^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)$'

# Ignore prereleases and unrelated tags. Git's version sort puts v1.0.10
# ahead of v1.0.9 and works for both lightweight and annotated tags.
latest_tag() {
  git tag --list 'v*' --sort=-version:refname "$@" |
    awk -v re="$pattern" '$0 ~ re && !found { print; found=1 }'
}

validate_tag() {
  [[ "$1" =~ $pattern ]] || { echo 'Expected a vX.Y.Z tag' >&2; exit 1; }
}

case "${1:-}" in
  release)
    if [[ "${GITHUB_REF_TYPE:-}" == tag ]]; then
      tag=$GITHUB_REF_NAME
    else
      # A retry on an already tagged commit must not cut another release.
      tag=$(latest_tag --points-at HEAD)
      if [[ -z "$tag" ]]; then
        latest=$(latest_tag)
        latest=${latest:-v0.0.0}
        tag="${latest%.*}.$((${latest##*.} + 1))"
      fi
    fi
    validate_tag "$tag"
    if git show-ref --verify --quiet "refs/tags/$tag"; then
      [[ $(git rev-parse "refs/tags/$tag^{commit}") == "$(git rev-parse HEAD)" ]] || {
        echo "$tag already points to another commit" >&2; exit 1;
      }
    elif [[ "${GITHUB_REF_TYPE:-}" == tag ]]; then
      echo "Missing tag $tag" >&2; exit 1
    fi
    echo "$tag"
    ;;
  stamp)
    plist=$2
    tag=${KAIRO_TAG:-}
    build=1
    if git rev-parse --verify HEAD >/dev/null 2>&1; then
      build=$(git rev-list --count HEAD)
      if [[ -z "$tag" ]]; then
        tag=$(latest_tag --merged HEAD)
      fi
    fi
    tag=${tag:-v0.0.0}
    validate_tag "$tag"
    plutil -insert CFBundleShortVersionString -string "${tag#v}" "$plist"
    plutil -insert CFBundleVersion -string "$build" "$plist"
    echo "Kairo $tag (build $build)"
    ;;
  *) echo 'Usage: version.sh release | stamp <Info.plist>' >&2; exit 1 ;;
esac
