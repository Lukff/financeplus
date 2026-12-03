---
name: ui-review
description: Review a UI change for reuse and consistency before it is committed. Use before committing any change to .svelte files, CSS or design tokens, and when the user asks to review a screen.
---

# Review a UI change

The question behind every step: **what already existed that does this?** Run the steps in order on
the uncommitted change (or on the range the user names).

## Steps

1. **Guard.** Run `task check` and
   `pnpm --dir frontend exec vitest run src/lib/design-guard.test.ts`. Done when both pass without
   raising `design-guard.baseline.json`.
2. **Simplify.** Run the `simplify` skill on the change, where available.
3. **Independent review.** Dispatch one read-only subagent on a cheaper model with the brief below,
   the diff command filled in. Give it the brief only, not this conversation.
4. **Verify each finding** in the code before acting on it; the reviewer can be wrong. Done when
   every finding is fixed, or dismissed with the reason.
5. **Look.** In the mock build, see every state the change touches next to a sibling screen that
   shows the same pattern (another empty state, another card, another dialog), at 960 × 600 and
   1280 × 800. Compare position, width, spacing and alignment, not only that it works. Done when
   each touched state was seen; a state that could not be reached is reported as not seen.
6. **Make it a test.** For each real finding, decide whether a rule can catch it next time
   (`design-guard.test.ts`, a browser test, an E2E layout assertion). Add the test and see it fail
   without the fix, or say why no test fits.
7. **Report** to the user: findings fixed, findings dismissed and why, screens compared, what was
   not seen.

## Reviewer brief

> Review the UI change in `<diff command>` of this repository. Read only; change nothing.
> Sources: `frontend/src/lib/components/`, `frontend/src/screens/DevComponents.svelte`,
> `docs/design-system/README.md` and the component READMEs, `docs/decisions/frontend.md`,
> the comments of any component the diff touches or could have used.
>
> Answer each question for the whole diff, searching the code rather than relying on memory:
> 1. **Reuse:** what markup, class, style or logic added here already exists as a component, prop,
>    shared class or documented rule? Name it with `file:line` and say what it would replace.
> 2. **Root or patch:** is each fix made in the shared component, or only on this screen? Which
>    other places have the same pattern and the same problem? List them.
> 3. **Orphans:** where markup moved, was renamed or removed, did scoped styles, classes or messages
>    stay behind? A scoped rule does not reach a child component, and `svelte-check` may not report it.
> 4. **Rule:** which finding could an automated test refuse from now on, and where?
>
> Report each finding as `file:line`, what exists or is wrong, and the evidence. Say "no findings"
> for a question with none. Under 400 words.
