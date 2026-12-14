#!/usr/bin/env bash
# Refuse to publish from a tag we did not sign.
#
# Usage: scripts/check-release-tag.sh <owner/repo> <tag> <commit-sha>
#
# The release workflow never creates a tag: a maintainer pushes a signed,
# annotated vX.Y.Z tag on a commit of main, and the workflow publishes from it.
# This checks, through the GitHub API (actions/checkout does not keep the tag
# object), that:
#   - the tag name is vMAJOR.MINOR.PATCH (optionally -prerelease);
#   - the ref points at a tag object, not straight at a commit (lightweight);
#   - GitHub verifies the tag object's signature;
#   - the tag object points at <commit-sha>, the commit that was built;
#   - that commit is on main.
# Needs GH_TOKEN with contents:read.
set -euo pipefail

if [ "$#" -ne 3 ]; then
  echo "usage: $0 <owner/repo> <tag> <commit-sha>" >&2
  exit 2
fi
repo=$1
tag=$2
sha=$3

fail() {
  echo "::error::$tag: $*" >&2
  exit 1
}

[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] ||
  fail "not a vMAJOR.MINOR.PATCH tag"

ref_type=$(gh api "repos/$repo/git/ref/tags/$tag" --jq .object.type)
ref_sha=$(gh api "repos/$repo/git/ref/tags/$tag" --jq .object.sha)
[ "$ref_type" = "tag" ] ||
  fail "is a lightweight tag (ref points at a $ref_type); push a signed annotated tag (git tag -s)"

tag_obj=$(gh api "repos/$repo/git/tags/$ref_sha")
verified=$(jq -r .verification.verified <<<"$tag_obj")
reason=$(jq -r .verification.reason <<<"$tag_obj")
target_type=$(jq -r .object.type <<<"$tag_obj")
target_sha=$(jq -r .object.sha <<<"$tag_obj")

[ "$verified" = "true" ] || fail "tag signature is not verified by GitHub (reason: $reason)"
[ "$target_type" = "commit" ] || fail "tag points at a $target_type, not a commit"
[ "$target_sha" = "$sha" ] || fail "tag points at $target_sha, but this run built $sha"

status=$(gh api "repos/$repo/compare/$sha...main" --jq .status)
case "$status" in
  identical | ahead) ;;
  *) fail "commit $sha is not on main (compare status: $status)" ;;
esac

echo "$tag: signed annotated tag (verified, $reason) on $sha, which is on main"
