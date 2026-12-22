---
name: Release Prep
about: Prepare one concrete release candidate for publication
title: "Prepare v"
labels: ["task", "area:release"]
assignees: []
---

## Why

Why is this release being prepared now?

## Scope

Which operator-visible changes will ship?

## Done when

- [ ] version metadata updated
- [ ] changelog entry added or refreshed
- [ ] testing baseline refreshed
- [ ] prep commit pushed to `main`
- [ ] Linux Go 1.26 validation passed in GitHub Actions for that commit
- [ ] four smoke jobs and three Linux builds passed
- [ ] NAS test scope and results recorded for operator-facing changes
- [ ] release-prep notes generated with measured Go version and coverage
- [ ] annotated tag pushed from the validated commit and release workflow passed
- [ ] release attestations and all nine NAS mirror files verified
- [ ] closure evidence posted and project board reconciled
- [ ] release doctor passed after issue closure

## Notes

Link the commit, GitHub Actions runs and release. Record any superseded
attempts, checks that were omitted and the reason for each omission.
