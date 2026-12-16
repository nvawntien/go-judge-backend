#!/usr/bin/env bash
# Use the operator's existing gh session. No deployment, tag creation or merge authority.
set -euo pipefail
umask 077
repo=nvawntien/astracode
tag=${1:?usage: prepare-production.sh vX.Y.Z acceptance.json}
proof=${2:?S2 acceptance JSON required}
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
branch="release/production"
proof=$(realpath "$proof")
dir=infra/kubernetes/gitops/production
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
remote="https://github.com/$repo.git"
repo_git() { git -c credential.helper= -c 'credential.helper=!gh auth git-credential' "$@"; }
head_of() { gh api "repos/$repo/branches/$1" --jq .commit.sha; }
base=$(head_of main)
verify_tag() {
  local rev
  rev=$(repo_git ls-remote "$remote" "refs/tags/$tag" "refs/tags/$tag^{}" | awk 'END {print $1}')
  [[ $rev =~ ^[0-9a-f]{40}$ && $rev == "$(jq -er .release.source "$proof")" ]]
}
verify_tag
test "$(gh pr list -R "$repo" --base main --state open --json headRefName --jq '[.[]|select(.headRefName|startswith("release/"))]|length')" = 0
url=$(jq -cn --arg tag "$tag" --arg acceptance "$(jq -c . "$proof")" '{tag:$tag,acceptance:$acceptance}' |
  gh workflow run promotion-eligibility.yml --repo "$repo" --ref main --json)
run=${url##*/}
[[ $run =~ ^[1-9][0-9]+$ ]] || { echo 'Cannot identify dispatched eligibility run.' >&2; exit 1; }
echo "Review $url"
gh run watch "$run" --repo "$repo" --exit-status --interval 15
gh api "repos/$repo/actions/runs/$run" | jq -e --arg base "$base" \
  '.head_sha==$base and .head_branch=="main" and .path==".github/workflows/promotion-eligibility.yml" and .run_attempt==1 and .conclusion=="success"'
gh run download "$run" -R "$repo" -n "production-$run" -D "$tmp/verified"
jq -e --arg tag "$tag" --arg base "$base" '.tag==$tag and .base==$base' "$tmp/verified/promotion.json"
repo_git clone -q --single-branch --branch main --depth 1 "$remote" "$tmp/pr"
test "$(git -C "$tmp/pr" rev-parse HEAD)" = "$base"
mkdir -p "$tmp/pr/$dir"
test ! -L "$tmp/pr/$dir"
for f in workloads.yaml notification.yaml release.json promotion.json; do
  test ! -L "$tmp/pr/$dir/$f"
  if [[ $f != promotion.json ]]; then
    test "sha256:$(sha256sum "$tmp/verified/$f" | cut -d' ' -f1)" = "$(jq -er --arg f "$f" '.desired[$f]' "$tmp/verified/promotion.json")"
  fi
  cp "$tmp/verified/$f" "$tmp/pr/$dir/$f"
done
cd "$tmp/pr"
git add -- "$dir"
git commit -qm "release: select $tag from protected eligibility $run"
candidate=$(git rev-parse HEAD)
test "$(head_of main)" = "$base"
verify_tag
if [[ -n $(repo_git ls-remote "$remote" "refs/heads/$branch") ]]; then
  repo_git fetch -q origin "$branch"
  git diff --exit-code FETCH_HEAD HEAD --stat
  candidate=$(git rev-parse FETCH_HEAD)
else
  repo_git push origin "HEAD:refs/heads/$branch"
fi
gh pr create --repo "$repo" --head "$branch" --base main --title "Release $tag" \
  --body "Protected eligibility $url. Desired state $candidate. Review all four GitOps files. Manual S1 Sync remains a separate launch decision."
