---
name: release
description: Prepare or publish a FinancePlus release - version, pull request into main, tag, draft release and the records after it. Use when the user asks to prepare the next release or its PR, to tag, publish or record a version, or asks where a release stands.
---

# Release

The rules and their reasons are in `docs/decisions/testing.md`: *Branches and releases*, *Versions
and the build stamp*, *Releases from a tag*. This skill is the order of the steps.

**Pushes and publishing:** push `develop` or a tag, merge, or publish a release only when the user
asks for that step. Approval of one step does not cover the next.

First find where the release stands (`VERSION`, `git tag`, `gh pr list`, `gh release list`) and
start at the first step not done.

## Prepare

1. **State.** `develop` clean and in step with the remote (`git fetch`). List what ships:
   `git log vPREVIOUS..develop --format=%s | grep -E "^(feat|fix)"`. Check whether
   `internal/db/migrations` changed: it decides what the notes say about going back.
2. **Version.** SemVer, `0.x`: features raise the minor, only fixes raise the patch. Say which and why.
3. `task version:set -- X.Y.Z`, add one line "**Release X.Y.Z version** (date): what it carries." to
   `docs/backlog/technical-tasks-done.md`, commit `chore: set the version to X.Y.Z`.
4. **Verify.** `task verify` passes.
5. **Pull request** `develop` → `main`, title `Release X.Y.Z: <main changes>`. Body: *Summary* (what
   changes for the user), *Evidence* (what ran, with counts; what was tried by hand), *Merge Danger*
   (migrations, what the change touches, the items of *Open checks* still open for it). The push and
   the PR need the user's request.

Done when the PR is open and its required checks pass.

## Publish

1. **Merge** with a merge commit (never squash or rebase).
2. **Tag** the merge commit: `git fetch`, then
   `git tag -a vX.Y.Z origin/main -m "FinancePlus X.Y.Z"`, then `git push origin vX.Y.Z`.
3. **Draft.** `release.yml` creates a draft with five files (Windows zip and installer, Linux
   `tar.gz` and `.deb`, `SHA256SUMS`). Check the run passed and the files are there.
4. **Notes.** Rewrite the generated list for users, keeping the warning and requirements block:
   what is new or fixed, *Updating from <previous>* (whether the profile format changed), and the
   known limits of the previous release that still hold. Show the text to the user.
5. **Publish** the draft.
6. **Record** on `develop`, commit `docs: record the X.Y.Z release`:
   - `docs/backlog.md`: "**Published (date):**" with the release link, the tag's commit, what it
     carries, who wrote the notes and what was *not* tried (for example, downloaded executables);
     update the "Published up to" mentions.
   - `docs/project.md`: one changelog row.

Done when the release is public and both records are committed.
