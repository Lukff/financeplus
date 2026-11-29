# Technical decisions: Tags and categorization

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

### Tags *(Decided; revised in M2-S11: tags only, one per tree)*

- Accounts model real things; **tags classify**, and nothing else does: there are **no
  categories, no tag groups and no exclusive groups** (removed in M2-S11, migration `00010`; the
  earlier model had an exclusive *Category* group plus custom groups).
- **Tag trees:** a tag may have a parent (`tags.parent_id`); each top-level tag is the **root** of
  a tree. Subtree queries use recursive CTEs (`WITH RECURSIVE`), which are portable SQLite SQL.
  Top-level names are unique across the ledger and child names among siblings, ignoring case
  (`tags_sibling_name` on `(COALESCE(parent_id, 0), name NOCASE)`; `tag_name_taken`).
- **One tag per tree on a split:** a split carries any number of tags, but at most one per tree
  (same root ancestor: parent and child, siblings and cousins all conflict); tags of different
  trees combine freely. Enforced in `internal/bookkeeping` on every write path that sets tags
  (`checkTagSet` / `resolveSplitTags`: entries create and edit, split editor, `ReplaceSplitTags`,
  batch edit, import commit, rules apply, the to-review `SetTags`), refused with
  **`tag_same_tree`** (params `tag_id`, `other_tag_id`, `root_tag_id`). The schema cannot see a
  tag's root, so it is **not** a constraint: denormalizing the root into `split_tags` would need
  syncing on every move, so instead the **integrity check** reports any split with two tags of one
  tree (`split_tags_same_tree`, id = the split). `split_tags` is just `(split_id, tag_id)`
  (`CASCADE` from the split, `RESTRICT` from the tag).
- **Moving a tag** (`MoveTag`, with its subtree) into another tree is refused with
  **`tag_move_conflicts`** (params `tag_id`, `parent_id`, `splits`: how many splits carry a tag of
  the moved subtree and a tag of the destination tree) until the user fixes those splits; moving
  inside its tree or to the top level never conflicts. Rules are not checked on a move: their
  evaluation drops the later tag of a tree (see *Categorization*). An import undo that restores a
  linked split's previous tags keeps the first (lowest id) of a tree if a move made two of them.
- **Which splits get tags:** the UI tags the `Income`/`Expenses` side of a transaction; transfers
  between real accounts normally carry none. Any split can be tagged in advanced mode.
- **Color slots:** every new top-level tag gets the lowest free slot of 1 to 8 among the
  top-level tags (or the one chosen); when all eight are taken, the least-used slot (lowest on
  ties), so colors repeat evenly instead of failing. Slot 0 clears a top-level tag's color.
  Children inherit their root's. A tag moved under another parent loses its own slot (it
  inherits); one moved to the top level gets a slot by the same rule.
- **Entry tags:** a simple entry's tags (`tagIds`) go on the `Income`/`Expenses` split (transfers
  take none; an edit that turns an entry into a transfer drops them). On edit, omitting `tagIds`
  keeps the current tags; sending an array replaces all (`[]` clears). Deleting a tag in use needs
  an explicit "remove from splits"; a tag with children cannot be deleted.
- **Archived tags** (`tags.hidden`, "Arquivar" in the UI since M7-S5) leave the pickers and stay on
  their splits, in reports and in filters. The Tags screen lists them in a collapsed "Arquivadas"
  group after the tree, each chip with its path; an archived tag that still has a live descendant
  stays in the tree, marked "Arquivada", so the descendant keeps its place. Archiving and
  unarchiving are a row action (and the tag dialog's "Arquivar" checkbox); the tag never moves, so
  unarchiving puts it back where it was. Archiving does not cascade to subtags.
- **Reports and budgets** aggregate splits on `Income`/`Expenses` accounts by tag. Within one tree
  a split counts once; totals across trees may overlap and the UI says so on those views.
- **Untagged** (what "uncategorized" used to be): a posted transaction with an `Income`/`Expenses`
  split that has **no tags at all** (`db.untaggedSplit`). It defines the to-review list, its count
  (`ReviewCount` = `UntaggedCount`, the Início card) and the register's "Sem tags" filter
  (`RegisterFilter.Untagged`), so they always agree.
- **One multi-tag field everywhere (UX, M2-S11).** Wherever tags are edited (quick entry, split
  editor, register filter, batch edit, to-review list, rule dialog, import review) the app uses the
  single `TagPicker` component, shown as chips plus an "Adicionar" opener with a search box that
  can also create tags from the typed name (see "Creating a tag inside a tree" below). With `multiple` it holds any number of
  tags, **never two of one tree**: the picker compares `rootId` (`lib/tags.ts`: `treeConflict`,
  `addToSelection`) and shows every tag of an already used tree as disabled (`aria-disabled`,
  "mesma árvore de <tag>"); choosing one anyway keeps the selection and shows the hint "Só uma
  tag por árvore: já tem “<caminho>”. Tire-a para escolher outra." (`data-testid`
  `tag-picker-notice`). To swap a tag for another of its tree the user removes the chip first (in
  batch edit: "Tirar tags" in the same edit). The backend refusals are translated as well
  (`tag_same_tree`, `tag_move_conflicts`, `batch_tag_same_tree`, `rule_tag_same_tree`,
  `review_no_tags`, `import_counterpart_with_payee_or_tags`). The single-valued use (register tag
  filter, which includes descendants) has no tree rule to apply. A picker inside a dialog stays
  open after a pick (it is multi-valued): Esc closes the list, not the dialog. The register's
  "Tags" column and the transaction details list every tag of a transaction; the "Sem tags" chip
  marks a transaction with an untagged `Income`/`Expenses` split. The to-review list adds tags with
  "Adicionar tags" plus "Salvar" (one or more per row, or for the selection); accepting a
  suggestion adds its single tag. The Tags screen is one tree (create a top-level tag, add a
  subtag, rename, recolor, move, hide, delete); there is no merge operation in the service.
- **Creating a tag inside a tree (UX, same field).** Where the picker has `allowCreate`, text that
  matches no tag offers "Criar “X”" (top-level) and "Criar dentro de uma tag…". The latter is a
  second step in the same popover: pick the parent from the tree (search by name or path, shows the
  path, any depth, a parent that already has a child with that name is disabled). Typing a path
  with `>` or `›` (`Casa > Mercado`, `casa>mercado`) offers one create line; segments that exist are
  reused (case and accent insensitive) and the missing ones are created, each inside the previous
  one (decision: create missing parents instead of refusing; the line says how many tags will be
  made). A complete path that exists, or one with an empty segment, offers no create line. The tree
  rule decides the rest: if the field already holds a tag of the target tree (parent, ancestor,
  sibling, descendant), the pick opens an explicit confirmation ("Trocar e criar" / "Voltar", Esc
  goes back, focus on the confirm button) stating that the chosen tag leaves and the new one takes
  its place; no tag is dropped silently, and a notice repeats it afterwards. Without a conflict it
  creates at once. Creation happens only on that explicit choice (never while typing), through
  `TagService.CreateTag` (`parentId`, `name`, `colorSlot: 0`); top-level tags get the automatic
  color, subtags inherit. A multi-name path is created one tag at a time; if one fails the earlier
  ones stay (they are valid tags) and the typed error is shown. The new tag is selected in the field
  that opened the picker; tags created in the import review persist if the import is cancelled.
  Pure rules in `lib/tags.ts` (`parseTypedPath`, `planPath`, `childNamed`, `creationSwap`);
  one component, so every screen behaves the same. No service or Go change.
- **Unaffected by M2-S11:** sync (whole-file snapshots), ledgers, accounts, payees, aliases,
  reconciliation and the importers' parsing do not know about tags; only the tables above, the
  rules and the import records changed.
- **Service contract after M2-S11** (Wails bindings; JSON names):
  - `TagService`: `List()` returns `TagNode[]`, the top-level tags (by name) with `children`
    recursively (no groups); `TagRef` and `TagNode` lose `groupId` and gain `rootId`;
    `NewTagInput` is `{parentId, name, colorSlot}`; `CreateGroup`, `RenameGroup`,
    `SetGroupExclusive`, `DeleteGroup` are gone; `Uncategorized(limit, offset)` is
    `Untagged(limit, offset)` returning `UntaggedPage{items: UntaggedItem[], total}`;
    `SetTagColor(id, 0)` clears a color; `MoveTag` may fail with `tag_move_conflicts`.
  - `EntryInput`: `categoryTagId` + `otherTagIds` become one `tagIds` (null/omitted = leave alone
    on edit, array replaces).
  - `TransactionService`: `SplitDetail.categoryTag` + `otherTags` become `tags: TagRef[]` (by
    path); `SplitInput.categoryTagId` + `otherTagIds` become `tagIds`.
  - `RegisterService`: `RegisterEntry.categoryTag`, `categoryMultiple`, `otherTags` become
    `tags: TagRef[]` (distinct tags of all splits, by path); `uncategorized` becomes `untagged`
    on the entry and on `RegisterQuery`.
  - `BatchService`: `BatchChangesInput.category` (and `BatchCategory`) is gone, only
    `addTagIds` / `removeTagIds` (swap a tag for another of its tree by removing the old one in
    the same call); `batch_tag_exclusive` is `batch_tag_same_tree`.
  - `ReviewService`: `SetCategory(ids, tagId)` is `SetTags(ids, tagIds)`; `SetCategories` is
    `SetTagsEach(assignments)` with `ReviewAssignment{transactionId, tagIds}`; new code
    `review_no_tags` (param `transaction_id`).
  - `HomeService`: `uncategorizedCount`, `uncategorizedAccountId`, `uncategorizedInAccount`
    become `untaggedCount`, `untaggedAccountId`, `untaggedInAccount`.
  - `RuleService`: `RuleActions` is `{tagIds, payeeId}` (no `categoryTagId`);
    `RuleApplication.categoryTagId` is gone (all in `tagIds`); `RuleApplyPreview.uncategorized`
    is `untagged`; `ApplyToUncategorized` is `ApplyToUntagged`; problem `category_tag_missing` and
    code `rule_category_tag_invalid` are gone; `rule_tag_exclusive` is `rule_tag_same_tree`.
  - `ImportService`: `ImportRuleProposal.tagIds` no longer puts a category first (rule order);
    `ImportSuggestion.tagId` is the single most likely tag; `SuggestLine` returns
    `ImportLineProposals` (was `ImportLineCategories`, same fields);
    `import_counterpart_with_category` is `import_counterpart_with_payee_or_tags`.
  - `ImportHistoryService`: the undo preview's `categorized` is `retagged`, and so is the param of
    `import_undo_needs_confirmation`.
  - Error codes removed: `tag_group_not_found`, `tag_group_name_empty`, `tag_group_name_taken`,
    `tag_group_is_category`, `tag_group_conflicts`, `tag_group_not_empty`, `tag_wrong_group`,
    `tag_exclusive_violation`, `tag_not_category`, `tag_is_category`, `batch_tag_exclusive`,
    `rule_category_tag_invalid`, `rule_tag_exclusive`. Added: `tag_same_tree`,
    `tag_move_conflicts`, `batch_tag_same_tree`, `rule_tag_same_tree`, `review_no_tags`, and the
    integrity issue `split_tags_same_tree`.

## Categorization

- **Rules engine** *(Decided, built in M2-S7; tags only since M2-S11)*: pure Go in
  `internal/categorize` (no database, no Wails, deterministic). A rule's action is a **list of
  tags** (at most one per tree, validated on save: `rule_tag_same_tree` with `tag_id`,
  `other_tag_id`, `root_tag_id`; a missing tag is `rule_tag_invalid`) plus an optional payee;
  there is no category field. Rules run in priority order (ties by id); disabled and broken rules
  are skipped; every condition a rule sets must hold and a rule with no condition never matches.
  The first matching rule wins and stops, unless it is a **continue** rule, which may only add
  tags (no payee; `rule_continue_not_allowed`) and lets later rules add more. A result never
  holds two tags of one tree: when a tag of a tree that already has one comes along (from a later
  rule, or later in the same rule's list), the **earlier tag wins** and the later one is dropped
  (`Result.TagIDs`, with `TagRuleIDs` naming the rule of each). Broken rules are unchanged: a
  deleted tag, payee or account makes the rule broken (`tag_missing`, `payee_missing`,
  `set_payee_missing`, `account_missing`; `category_tag_missing` no longer exists). The payee
  comes from the first rule that sets one. Text conditions fold case, accents and spaces (`internal/textfold`: "Cafe" matches
  "Café") and hold when they hold on the raw description **or** its cleaned name
  (`importers.CleanDescription`, passed into `internal/bookkeeping` as a function so the
  dependency stays one way). The payee condition sees the payee an alias or an existing name
  proposes. Direction: `in` is a positive amount from the account's perspective, `out` a
  negative one; zero has no direction.
- **Transfer rules** *(Decided, M10-S2, 29/11/2026; migration `00025`)*: a rule may set **the
  other account** (`counterpartId`) instead of tags and payee: the line becomes a transfer between
  the imported account and that one. The three never go together
  (`rule_counterpart_with_payee_or_tags`), it never continues (`rule_continue_not_allowed`), the
  account must be real, open and not a group (`rule_counterpart_invalid`) and differ from the
  account condition (`rule_counterpart_same_account`, since such a rule could never apply). Losing
  that account later (deleted, closed, turned into a group) breaks the rule
  (`counterpart_unavailable`). When a transfer rule wins, the result carries **only the account**:
  tags of earlier continue rules are dropped; on a line of that same account it is passed over and
  the next rules run. `categorize.Evaluate` applies this; `RuleBook.Evaluate` leaves transfer rules
  out (what a line gets as an income or expense: import proposals, "A revisar", "Apply to the
  untagged"), and `RuleBook.Match` runs them all (the transfer proposal). The dialog picks between
  "Classificar" and "É transferência" (the other account is labelled by the direction condition:
  "Veio de", "Foi para" or "Outra conta"), and the list reads "transferência com <conta>".
- **Rules in the import:** `Plan` evaluates the rules for every line (`PlannedLine.Rules`); a
  rule's payee replaces the alias/name proposal (source `rule`). The tags are proposals: `Commit`
  writes only the tags it receives (`WithTags`, per line), on the counterpart split, and records
  them in `import_line_tags`. The review shows them with "Regra: <names>" until edited.
  *(M2-S8)* Changing a line's payee in the review runs the rules **and** the history again for that
  line with the new payee (`ImportService.SuggestLine`, `importers.CategorizeLine`), so a payee
  condition and the payee's history follow the change; a rule's own payee action is then not
  applied (the user's choice stands), and the line's tags follow the new proposal only while the
  user has not edited them.
- **Apply to the untagged:** `PreviewApplyRules` / `ApplyRules` run the enabled rules over
  posted transactions with exactly one `Income`/`Expenses` split and no tags (transactions
  with several such splits are left to the user). Batch-edit semantics: the preview lists what
  changes; the apply re-evaluates inside one write transaction (one `change_counter` bump) and
  leaves alone anything tagged meanwhile. It only adds tags (never a second tag of a tree) and
  sets the payee only when the transaction has none. `ApplyPreview.Untagged` (was
  `Uncategorized`) is the number of untagged transactions looked at.
- **Rule preview:** `PreviewRule` counts the posted transactions (one `Income`/`Expenses` split)
  that the conditions match, whatever their tags, and lists the newest 10.
- **History suggestions** *(Decided, built in M2-S8; tags only since M2-S11)*:
  `categorize.Suggester` (pure Go, local, deterministic: no clock, no randomness, no map-order
  dependence) suggests **the single most likely tag** per line (`Suggestion.TagID`) from the first
  source that has evidence, a lower source never overruling a higher one: (1) the **first tag the
  rules give** (`rule`, always high, `RuleID` the rule of that tag); (2) the tag the payee's
  transactions carry most often in the history (`payee`; ties: the tag used most recently, by
  history order, then the lower id); (3) token similarity of the description against the history
  (`history`). History = `db.ListTagHistory`: every tag on the `Income`/`Expenses` splits of posted
  transactions, oldest first, grouped per split into `HistoryEntry{TagIDs}` (forecasts never
  count; deleted tags are ignored, and a split left without tags too). A past transaction with
  several tags (of different trees) counts once for each of its tags and **once** in the totals
  the shares are taken against, so a tag on every transaction of a payee has a 100% share even
  when some of them carry other tags; for single-tag histories this is exactly the M2-S8
  behavior. Descriptions are compared by their **cleaned name** when they have one
  (`importers.CleanDescription`, passed in as `bookkeeping.Texts`; the Pix and debit boilerplate
  would make all transfers look alike), else raw. Tokens (`categorize.Tokens`): `textfold` folding
  (case, accents, spaces), split on non letters/digits, without numbers, one-letter pieces and
  Portuguese function words. Similarity is a weighted Jaccard index with IDF weights
  `ln(1 + docs/df)` over distinct token sets; each similar past transaction adds its similarity
  to the score of each of its tags (frequency-weighted); ties: score, then supporting count, then most
  recent, then lower tag id. Tokens in more than 50 distinct descriptions **and** more than 5% of
  them do not bring candidates on their own (they still weigh), which keeps large histories fast.
  **Thresholds** (constants in `suggest.go`, each pinned by a test): evidence needs similarity
  ≥ 0.5; `high` needs at least 3 supporting transactions (`HighMinSupport`) and at least 80% of
  the evidence (`HighMinShare`; count for the payee, score for the description), and for the
  description source the 3 must be near-equal (similarity ≥ 0.8); anything else with evidence is
  `low` (one example, conflicting history, lookalikes). `importers.Plan` gives each line its
  `Suggestion` (with the payee the line ends up with, a rule's payee included); `Commit` records
  on each created line the suggestion for the payee it really got (`import_lines.suggested_*`).
  The review pre-fills `high` ones (tags marked "Sugerida") and shows `low` ones apart
  ("Sugestão" + "Usar"); ignored, the line stays untagged. Accepted suggestions are sent as
  the line's tags, so they land in `import_line_tags` and the undo does not count them as a later
  retagging. Performance: `BenchmarkPlanSuggestions` (`internal/importers`) plans a 500-line
  statement over 50 000 synthetic tagged transactions (`internal/categorize/synth`) in about
  0.27 s on the dev machine (the whole `Plan`, history read from SQLite included);
  `BenchmarkSuggest500Over50k` measures the pure part (about 0.1 s). Not a CI gate.
- **Rule from a chosen account** *(M10-S2)*: choosing the other account of a review line (picker
  or accepted history offer) shows "Sempre marcar “nome” como transferência para <conta>?" ("de
  <conta>" for money coming in). "Criar regra" opens the dialog with the same text as below, the
  line's direction, the imported account as condition and the chosen account as action. It is not
  offered on a line a rule already fills; "Agora não" or creating it stops the offer for the same
  description and direction until the review ends. Saving re-evaluates the other lines as below:
  a transfer rule fills only new lines that match no forecast, whose tags and payee are untouched
  and that the user did not mark "Não é transferência".
- **Rule from correction** *(Decided, built in M2-S8; with tags since M2-S11)*: in the review,
  choosing tags that differ from the ones the line had and from the proposed ones, or accepting a
  low suggestion,
  shows a non-blocking offer under the line ("Sempre colocar X em “nome”?", Criar regra / Agora
  não). "Criar regra" opens the rule dialog prefilled: name and "contém" text from the cleaned
  name (the raw description when there is none), the chosen tags, and the line's payee as the
  payee action when it already exists; everything stays editable and the rule is created through
  `RuleService.Create`. "Agora não" (or creating the rule) stops the offer for the same
  description (folded) until the review ends; removing tags or putting the proposal back
  offers nothing. Once the rule is saved the **other lines of the open review are evaluated
  again** with the whole rule set (`ImportService.SuggestLines`: `importers.CategorizeLines`, rules
  and history loaded once, one answer per line with the tags, the suggestion and the payee a rule
  sets). The merge is pure (`applyReevaluation` in `lib/importing.ts`) and never overwrites the
  user's work: only lines that will be created as ordinary entries (not duplicates, left out,
  linked or transfers) and are not the line the rule came from are sent; tags equal to the
  automatic proposal (none, a history suggestion, an older rule) are replaced by the new one (a
  rule's tag replaces an automatic tag of the same tree, so there is still at most one per tree);
  tags the user chose stay; an unchanged payee takes the payee a rule sets, a chosen one stays
  (decided per field); eligibility is checked again when the answer arrives. A toast says how many
  other lines changed ("Regra aplicada em N outras linhas desta importação"); with none it stays
  quiet (the "Regra criada" toast stands). In "A revisar" the rows' suggestions are live (rules and
  history on every read), so saving a rule there only reloads the list; the rule tags nothing by
  itself. Known limit: rules match the payee a line has when the rule is saved, not the payee a
  rule will give it, so a rule with a payee condition may match a line only after that payee is
  applied.
