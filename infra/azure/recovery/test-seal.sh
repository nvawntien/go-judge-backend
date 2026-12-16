#!/usr/bin/env bash
set -euo pipefail
umask 077
tool=$(realpath "$(dirname "$0")/seal.sh")
dir=$(mktemp -d /dev/shm/astra-s1-test.XXXXXXXX)
export GNUPGHOME=$dir/keys
trap 'gpgconf --kill gpg-agent; rm -rf -- "$dir"' EXIT
cd "$dir"
mkdir keys input output restored
gpg --batch --passphrase '' --quick-generate-key 'Offline fixture' rsa2048 encr 1d
subkey=$(gpg --batch --with-colons --list-keys | awk -F: '/^fpr:/{print $10;exit}')
for part in postgres objects redis kafka k3s runtime release; do
  mkdir "input/$part"
  echo synthetic > "input/$part/synthetic"
done
echo fixture > input/postgres/backup_manifest
echo '{"bundle":"test"}' >input/release/release.json
jq -n --arg digest "sha256:$(sha256sum input/release/release.json|cut -d' ' -f1)" \
  '{bundle:"test",desired:{"release.json":$digest}}' >input/release/promotion.json
digest=$(bash "$tool" input output "$subkey")
gpg --batch -d "output/$digest.gpg" | tar -xf - -C restored
(cd restored && sha256sum --quiet -c SHA256SUMS)
ln -s /etc/hosts input/runtime/unsafe
if bash "$tool" input output "$subkey"; then exit 1; fi
rm input/runtime/unsafe
echo changed >>input/release/release.json
if bash "$tool" input output "$subkey"; then exit 1; fi
echo 'Encrypted fixture restored, symlink and changed selection rejected'
