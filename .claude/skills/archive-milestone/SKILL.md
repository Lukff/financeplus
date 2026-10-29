---
name: archive-milestone
description: Archive a finished milestone of docs/backlog.md into its own file under docs/backlog/, the way M1, M2 and M3 were. Use when the user asks to archive, close out or move a milestone out of the backlog.
---

# Archive a milestone

Moves one milestone section out of `docs/backlog.md` into `docs/backlog/<ID>-<slug>.md` and leaves
a one-line pointer behind. Docs only: no code changes. Never rewrite story text, IDs or criteria.

## Steps

1. **Find the section.** In `docs/backlog.md`, the milestone runs from its `## Mx: Name` heading to
   the line before the next `## ` heading (it ends with its "definition of done"). Read how an
   existing archive looks (`docs/backlog/M3-sync.md`) and match it.
2. **Check the status.** Archive when the user says the milestone is done, or when they ask for it
   anyway. If the definition of done is not fully met (see `docs/progress-log.md` for what the user
   verified), say what is still open in the archive header and in the index line. Do not claim more
   than the progress log supports.
3. **Create `docs/backlog/<ID>-<slug>.md`** (for example `M4-cards-recurrences.md`):
   - Heading `# Mx: Name` (the old `##` becomes `#`; everything below keeps its level).
   - A blockquote header: "Milestone archived from [`backlog.md`](../backlog.md)." plus the
     status sentence (verified by the user on a date, or what is still open), and
     "Story IDs (for example `Mx-S1`) stay valid; the progress log lives in
     [`../progress-log.md`](../progress-log.md)."
   - The section body verbatim. Fix relative links to sibling docs by prefixing `../`.
4. **Edit `docs/backlog.md`:**
   - Delete the section (and the `---` that separated it, so no double rule is left).
   - Add one bullet under "Completed milestones": `- [Mx: Name](backlog/<file>): stories Mx-S1 to
     Mx-Sn. <status>.`
   - Update the intro line that says which milestones are archived and which is detailed, and
     "Last updated".
5. **Fix references.** `grep -rn "backlog.md" docs AGENTS.md README.md` for mentions such as
   "stories in `backlog.md`, *Mx*" and point them at the archive file. Leave history rows in
   `docs/progress-log.md` and the changelog tables alone (they record what was true then).
6. **Add a row to `docs/progress-log.md`:** milestone archived, to which file, and the status.
7. **Check and commit.** Count lines before and after (the archived body must equal what was
   removed), check that every relative link resolves, then commit with a single-line message such
   as `docs: archive M4 in docs/backlog/`. Follow the commit rules of `AGENTS.md` (no attribution
   trailer, no push).
