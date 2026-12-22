# Release mirror

GitHub Releases supplies the managed updater. The NAS holds an independent
local copy of the published files for recovery or manual installation. A
standalone candidate belongs in a private test folder. Keep it out of this
tree and leave the scheduled command in place until the release is approved.

## Destination

The default SSH host is `homestorage`. The mirror root is
`/volume1/homes/phillipmcmahon/code/duplicacy-backup`.
It holds `latest/<tag>` and `archive/<tag>`. Use `--host` and
`--remote-root` together to specify a different destination.

Use the [release playbook](release-playbook.md). The release operator needs
a local checkout with the annotated tags, Git, GitHub CLI with attestation
support, SSH and Python 3. The host needs Python 3 with the standard library,
space for the incoming release and a single filesystem for promotion. Run
the normal closure step only after the stable release has been published.

```sh
sh ./scripts/finalize-release.sh --tag vX.Y.Z --issue <release-issue-number>
```

## What gets checked

1. Match the stable release, local and remote annotated tag commit, release
   notes and exact set of seven release assets. Check the release and asset
   attestations. Verify the three Linux tarballs against their individual
   SHA-256 files and `SHA256SUMS.txt`. The historical `--skip-attestations`
   exception still checks a supplied staging folder against an independent
   download.
2. Compare the file paths, bytes and executable bits inside `Source code (zip)`
   and `Source code (tar.gz)` with the tag. These two downloads bring the
   total to nine. Save their original compressed bytes and a receipt with
   all nine digests under `$(git rev-parse --git-common-dir)/release-receipts/<tag>/`.
   Preserve this local material across release work.
3. Verify prior copies before moving them. Reject unexpected files, links,
   empty files, changed bytes, duplicate tags, insufficient space and archive
   collisions. Leave existing releases in place on a preflight failure.
4. Lock the destination and recheck the inventory. Send the nine files
   through SSH into a new private incoming directory. Re-read and hash
   the files, rename the complete directory to `latest/<tag>` and verify it
   again before moving previous releases to `archive/`.
5. Confirm the final inventory over SSH and change `receipt.json` from
   `pending` to `verified`. Finalisation also runs `verify-release.sh` and
   the board audit before printing the proposed closure comment.

## Retry a transfer

After a disconnect, keep the previous release, the local receipt and any
complete new release. Retry from the same checkout. If two complete tags
are present after promotion, the script rechecks both before archiving
the older one.

```sh
sh ./scripts/mirror-release-assets.sh --tag vX.Y.Z
sh ./scripts/verify-release.sh --tag vX.Y.Z
```

If a release predates receipts and the compressed source downloads have
changed, verification can stop even when the extracted files match.
Investigate against independent original downloads and the tag. Retain the
old copy until the discrepancy is resolved. Never create a trusted receipt
from the NAS files under investigation. Extra DSM files in a tag directory
also require review. The scripts do not delete them.
