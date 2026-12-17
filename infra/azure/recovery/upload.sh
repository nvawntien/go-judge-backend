#!/usr/bin/env bash
# Run only on the authorized S4 backup operator, never as part of a deployment.
set -euo pipefail
umask 077
: "${S1_SNAPSHOT:?}" "${S1_CIPHERTEXT:?}" "${S1_RECOVERY_SUBKEY:?}" "${AZURE_CONFIG_DIR:?}"
[[ $(findmnt -n -o OPTIONS --target "$S1_SNAPSHOT") =~ (^|,)ro(,|$) ]]
stamp=$(jq -er '.completed_at' "$S1_SNAPSHOT/release/consistency.json")
age=$(( $(date +%s) - $(date -u -d "$stamp" +%s) ))
(( age >= 0 && age < 3600 ))
jq -e '.slot=="s1" and .drained==true and .sealed==true' "$S1_SNAPSHOT/release/consistency.json" >/dev/null
pg_verifybackup "$S1_SNAPSHOT/postgres" >/dev/null
digest=$(bash "$(dirname "$0")/seal.sh" "$S1_SNAPSHOT" "$S1_CIPHERTEXT" "$S1_RECOVERY_SUBKEY")
[[ "$digest" =~ ^[0-9a-f]{64}$ ]]
file=$S1_CIPHERTEXT/$digest.gpg
md5=$(openssl dgst -md5 -binary "$file" | openssl base64 -A)
args=(--account-name astras4backup --container-name recovery --auth-mode login --only-show-errors --name "s1/$digest.gpg")
az storage blob upload "${args[@]}" --overwrite false --file "$file" --content-md5 "$md5" --validate-content -o none
[[ $(az storage blob show "${args[@]}" --query properties.contentSettings.contentMd5 -o tsv) == "$md5" ]]
echo "S1 encrypted backup uploaded $digest"
