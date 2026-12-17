#!/usr/bin/env bash
# Input is a private, read-only consistency set staged by the backup operator.
# The production App has neither a recovery private key nor an S4 login.
set -euo pipefail
umask 077
source_dir=$(realpath -e "${1:?snapshot directory}")
output=$(realpath -e "${2:?private staging directory}")
recipient=${3:?pinned recovery encryption subkey fingerprint}
[[ "$recipient" =~ ^[0-9A-F]{40}$ ]]
[[ "$source_dir" != / && "$output/" != "$source_dir/"* ]]
[[ $(stat -c %a "$output") == 700 ]]
work=$(mktemp -d "$output/.sealed.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
cd "$source_dir"
parts=(postgres objects redis kafka k3s runtime release)
for part in "${parts[@]}"; do
  [[ -d "$part" && -n $(find "$part" -type f -size +0c -print -quit) ]]
done
[[ -z $(find "${parts[@]}" ! -type d ! -type f -print -quit) ]]
[[ -f postgres/backup_manifest && -f release/release.json && -f release/promotion.json ]]
[[ $(jq -er .bundle release/release.json) == "$(jq -er .bundle release/promotion.json)" ]]
[[ $(jq -er '.desired["release.json"]' release/promotion.json) == "sha256:$(sha256sum release/release.json | cut -d" " -f1)" ]]
# No symlink traversal, plaintext archive, passphrase or Azure key in arguments.
find "${parts[@]}" -type f -print0 | sort -z | xargs -0 sha256sum >"$work/SHA256SUMS"
tar --numeric-owner -cf - "${parts[@]}" -C "$work" SHA256SUMS |
  gpg --batch --no-auto-key-locate --trust-model always --recipient "$recipient!" \
      --compress-algo none --encrypt --output "$work/data.gpg"
sha256sum -c --quiet "$work/SHA256SUMS"
digest=$(sha256sum "$work/data.gpg" | cut -d' ' -f1)
ln "$work/data.gpg" "$output/$digest.gpg"
printf '%s\n' "$digest"
