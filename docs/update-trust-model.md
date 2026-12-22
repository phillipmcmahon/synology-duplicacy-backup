# Update Trust Model

Use this reference when you need to understand what `duplicacy-backup update`
verifies before installing a managed release. For day-to-day update and
rollback commands, use [Operations](operations.md#upgrade-and-rollback).

The update command is designed for managed Synology installs that call the
stable command path at `/usr/local/bin/duplicacy-backup`.

At install time, `duplicacy-backup update`:

- reads release metadata from this project's GitHub Releases API
- selects the tarball for the current Linux platform
- accepts release asset URLs only from the expected GitHub release path, with
  redirects limited to GitHub-owned asset delivery hosts
- downloads the tarball and matching `.sha256` file over HTTPS
- verifies the tarball checksum before extraction
- optionally verifies the release-asset attestation before extraction
- extracts the package with path and symlink safety checks
- runs the packaged installer from the extracted package directory

Every mode checks the package checksum. The table assumes that check passed.

| Mode | `gh` missing from `PATH` | `gh` available and verification succeeds | `gh` available but authentication or verification fails |
|---|---|---|---|
| `--attestations off` (default) | Continue | Continue without calling `gh` | Continue without calling `gh` |
| `--attestations auto` | Continue with checksums only | Continue | Stop before extraction |
| `--attestations required` | Stop before extraction | Continue | Stop before extraction |

Use `required` to allow installation only after a successful attestation check.

```bash
sudo /usr/local/bin/duplicacy-backup update --attestations required --yes
```

For unattended updates, check `gh auth status` and access to
`gh release verify-asset` in the account and environment that will run the
update. A scheduled command under `sudo` can have a different `PATH` and
GitHub login from your terminal. If `gh` is found but returns an error,
both `auto` and `required` stop. See
[attestation troubleshooting](troubleshooting.md#update-attestation-fails-on-an-expected-release).

Attestation verification strengthens the normal update path, but it still
trusts GitHub as the release and attestation authority. If your threat model
includes a compromised GitHub release, compromised maintainer account, or
compromised GitHub attestation service, perform an out-of-band review before
installing.

For release publishing and verification rules, see
[Release Playbook](release-playbook.md).
