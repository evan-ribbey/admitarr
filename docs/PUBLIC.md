[Admitarr](../README.md) / [Docs](README.md) / Project

# Before making Admitarr public

Admitarr is public. This checklist covers initial publication. For subsequent releases, follow the [release procedure](RELEASE.md).

Review the exact candidate commit. Approve source visibility, container distribution and production deployment separately. Keep checks with personal details, operational identifiers or unredacted logs private.

## Source and repository

- [x] Include the MIT license in the repository and executable. Add contributor guidance and a security policy.
- [x] Run the disposable onboarding rehearsal with simulated upstreams. Check layout, touch targets, recovery and account isolation.
- [x] Check tracked files and relative documentation links in CI. Include the MIT license, Go notices and builder CA notice in the release asset checks.
- [ ] Before the visibility change, repeat the [privacy review](#privacy-review) on the final revision and retained assets.
- [ ] Verify [repository controls](#repository-controls) are enforced. Check the private disclosure route before announcing the project.

## Privacy review

1. Use a fresh mirror of the repository. Inspect `git for-each-ref` and `git log --all --format='%h %an <%ae> %cn <%ce>'` privately. Include taggers, co-authors and commit messages. Confirm each identity is intended for publication.
2. Review the full-history Gitleaks result and any historical fixture exceptions. Inspect images, configuration examples, issues, PRs, comments, prior workflow attempts, artifacts, releases and package metadata separately. Rotate exposed credentials at their source before any cleanup. Keep raw audit output private.
3. From a clean checkout run `python3 tests/repository.py`. Check README rendering, screenshots and the first-invitation path. Confirm all examples use fictional accounts and hosts. Download the candidate into a fresh `dist/` and run `python3 scripts/check-assets.py --sealed` from the matching tag, then verify its checksums and provenance.

### Check records outside Git history

From a complete checkout of the intended release branch with the reviewed tags, run this **locally** with authenticated GitHub CLI access to the repository, Actions and pull requests. Do not upload raw API responses.

```bash
python3 scripts/publication.py OWNER/REPOSITORY
```

The [read-only check](../scripts/publication.py) reports counts for workflow identities, old commit references, possible backup artifacts and release or pull request references outside the reviewed history. It exits nonzero for findings or incomplete API access. Branch names, merged branches and bot jobs can require manual review. A clean result cannot certify logs, downloads or package contents.

A history rewrite can leave commit addresses in Actions metadata, old PR parents, release targets and uploaded Git bundles. [GitHub makes Actions history and logs visible](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility) when a repository becomes public. Review these while private. Expiring an artifact leaves run metadata in place.

If old records must remain private, keep the pilot repository and its registry package private. Publish reviewed source and tags from a clean repository, review hard-coded repository and package references, then configure protections and test distribution there. Never copy private rollback bundles or credentials to the new repository.

## Repository controls

| Area | Check |
| --- | --- |
| Default branch | Require a PR and the GitHub Actions checks `test`, `browser` and `security`. Block deletion and force pushes. A solo maintainer can use zero required approvals. |
| Release tags | Protect `v*` against updates and deletion. Limit creation to trusted releasers. Keep the private prerelease workflow able to create candidate tags. Verify enforcement before enabling stable releases. |
| Actions | Require full commit SHAs, read-only defaults and no automatic PR approvals. Review outside contributors’ workflows before running. Keep write permissions scoped to release jobs. |
| Security | Verify dependency graph, Dependabot alerts and security updates. Enable secret scanning, push protection and private vulnerability reporting when available. Test the [reporting route](../SECURITY.md#reporting-a-problem) from a non-owner account. |
| Presentation | Check the About description, topics and [social preview](assets/social-preview.png). Keep private demos and infrastructure addresses out of public links. |

A saved ruleset can be inactive on a private plan. Recheck the effective rules when visibility changes. Keep stable publication disabled while checking.

## Release gates

Keep a private record of the candidate commit, workflow run, image digest and test results. Repeat affected checks after any change.

- [ ] Require successful Verify jobs and a private candidate build from the reviewed revision. Inspect the published multi-platform digest. Check startup on native Linux amd64 and arm64 with read-only filesystems and non-root storage permissions.
- [ ] Complete the [live device pilot](PILOT.md) with disposable, non-admin users. Record actual Pocket ID, Jellyfin, Jellyfin Security, Seerr, proxy and TV versions. Check mobile Safari, Android, keyboard navigation, screen readers and all [theme settings](README.md#appearance). Test both dashboard URL layouts, allowed and denied accounts, and local key mode separately. Confirm logging redaction and upstream revocation.
- [ ] Rehearse backup, upgrade, downgrade and offline invalidation of restored invitations. Confirm the proxy limits per-client traffic. Review failure behavior under the intended workload.
- [ ] Decide whether container distribution should remain private. Public builds require an explicit version opt-in and protected version tag. See [publishing controls](RELEASE.md#publish). Review registry access, provenance, image retention and write permissions before changing those controls. Verify a clean pull from the intended audience's account.
- [ ] Update release notes, compatibility results and pre-release wording in the README and security policy. Choose a new version only after the candidate satisfies its gates. Never reuse a digest from an earlier revision to represent newer source.
