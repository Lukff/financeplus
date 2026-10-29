# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 and M2 are done and archived in [`backlog/`](backlog/) (one file per milestone). M3 and M4 are detailed with acceptance criteria.
> M5 is an outline, to be detailed when its milestone starts.
> Last updated: 28/10/2026

---

## Completed milestones

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. Only the Linux build check of M1-S1 is open.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.

---

## M3: Sync

**Goal:** move one ledger safely between two machines through a folder that a cloud client keeps
in sync, with two actions the user triggers, **Receber** (folder → this computer) and **Enviar**
(this computer → folder), never losing a change or overwriting one silently.

**Model (decided by the user, 24/10/2026; mechanics in `technical-decisions.md`, *Sync*).**
Execution is always local: the ledger database stays in the data folder and the app works on it.
Sync copies the whole ledger between that database and **one encrypted file** in the ledger's sync
folder. Nothing is automatic or silent: no session lock, no manifest, no merge, no background or
on-open sync. The only prompt the app raises by itself is the ask-on-close dialog (M3-S8).

**Builds on:** the registry `ledgers.json` and the session holder (M1-S3); `Session.Snapshot` and
`backups/<ledger_id>/` with a window of 30 per kind (`before-undo`, M2-S5); `db.Backup`
(`VACUUM INTO`); `db.Inspect` (read-only identity and schema version, `schema_too_new`,
`not_a_ledger`); `meta.change_counter`, bumped once by every bookkeeping write;
`bookkeeping.CheckIntegrity`; the open password hash in `meta` (M1-S13), which travels inside the
ledger; `config.DataDir()`; the injected native dialog of `FileService` (M2-S4). Not there yet and
added by these stories: `filippo.io/age` and `zalando/go-keyring` in `go.mod`, a folder picker, a
way to read `change_counter` from the session and from a file, `Manager.StoreBackup`, and backups
of the kinds below.

**Dependency order:** S1 → S2 → S3 → S4 → S5 → S7 → S8, with S6 independent.
- **S1 first:** every other story reads the per-ledger settings and the state it computes. The state
  needs only file hashes, so S1 is tested with plain bytes in the folder before any encryption exists.
- **S2 before S3:** a receive needs a real encrypted file to receive, and S2 brings the encryption
  and a minimal type-the-passphrase dialog (a send cannot encrypt without one).
- **S4 after S2 and S3:** its two choices are a send and a receive with a backup and a hash check
  added.
- **S5 after S2** (it extends the S2 dialog); placed after S4 so the "changed on the other computer"
  path can be tested through a real receive.
- **S7 after S3 and S5:** adding a ledger here is a receive into a new file, with the full
  passphrase dialog.
- **S8 after S2 and S4:** "Enviar" in the close dialog is the normal send, which can end in the
  both-changed choice.
- **S6 independent:** S2 to S4 write their backups through the existing `Session.Snapshot` and a new
  `Manager.StoreBackup`, so they do not wait for it. S6 adds the list, restore, `before-restore`,
  `before-migration` and one retention rule; its `before-migration` part closes a gap that exists
  today and can ship at any point.

### M3 shared rules (apply to every story)

**Words in the UI (PT-BR, Paraglide, keys `sync_*`):** "livro", "pasta de sincronização",
"frase-senha", "cópia de segurança", "Receber", "Enviar", "Manter a minha", "Usar a da pasta",
"Perguntar ao fechar". Never "banco de dados", "snapshot", "hash", "manifesto", "lock", "sync",
"push", "pull", "migração", "esquema", nor any accounting term ("débito", "crédito", "lançamento",
"partida"). Every failure message says what happened, whether anything changed on this computer
(usually "Nada foi alterado neste computador") and what to do next. Examples:
`sync_remote_incomplete`: "O arquivo na pasta ainda não chegou inteiro. O programa da nuvem
provavelmente ainda está sincronizando. Tente de novo em alguns minutos. Nada foi alterado neste
computador." `sync_schema_too_new`: "A versão na pasta foi salva por um FinancePlus mais novo.
Atualize o app neste computador para receber." `sync_remote_changed`: "A pasta tem uma versão
deste livro que este computador ainda não recebeu. Receba primeiro."

**Typed errors (stable codes, params; the Go core returns no text):** `sync_not_configured`,
`sync_folder_unavailable`, `sync_folder_not_writable`, `sync_folder_inside_data`,
`sync_folder_used_by_ledger` (`ledger_name`), `sync_folder_other_ledger`,
`sync_folder_several_ledgers`, `sync_remote_missing`, `sync_remote_changed`,
`sync_remote_changed_again`, `sync_local_changes`, `sync_both_changed`, `sync_remote_incomplete`,
`sync_passphrase_wrong`, `sync_passphrase_too_short` / `sync_passphrase_too_long` (`min`, `max`),
`sync_schema_too_new` (`found`, `supported`), `sync_ledger_mismatch`, `sync_remote_corrupt`
(`count` when it comes from the integrity check), `sync_replace_failed`, `sync_ledger_already_here`
(`ledger_name`), `keyring_unavailable`, `backup_other_ledger`, `backup_unreadable`. Each has a
PT-BR message and an `errors.ts` translation; the passphrase never appears in params or logs.

**Per-machine sync state** (per ledger, in that ledger's `ledgers.json` entry, never in the ledger
database, so a snapshot never carries one machine's state to another): `folder`, `askOnClose`
(default `true`), `syncedRemoteHash` (SHA-256 of the whole encrypted file as this machine last sent
or received it; empty when never synced here), `syncedChangeCounter` (the `meta.change_counter` of
the snapshot that was sent or received, not the counter after later writes), `lastSyncAt` (display
only). No machine name or ID. A registry without the block (or rebuilt by scanning) means sync is
off for that ledger.

**The folder file:** `<ledger_id>.fpl.age` (the ledger's UUID, so the file identifies its ledger
without the passphrase and shows nothing readable, not even the ledger name). A ledger's folder
holds exactly one such file; other files (a cloud client's conflicted copies, notes, partial
uploads of the app) are ignored. A `*.fpl.age` named for another UUID marks the folder as another
ledger's.

**Detection:** remote changed ⇔ the SHA-256 of the folder file now differs from
`syncedRemoteHash`; local changed ⇔ the ledger's current `meta.change_counter` differs from
`syncedChangeCounter`. The local database file is never hashed (its bytes change on open and
checkpoint) and age encryption is randomized, so equal content never means equal files. Timestamps
never decide; the folder file's modified time is shown for information only.

| Local changed | Folder file | State (chip text) | Receber | Enviar |
|---|---|---|---|---|
| no | same hash | `in_sync` "Sincronizado" | nothing to do | nothing to do (writes nothing) |
| yes | same hash | `local_changes` "Alterações não enviadas" | refused `sync_local_changes` | sends |
| no | different hash | `remote_changed` "Versão diferente na pasta" | receives (backup first) | refused `sync_remote_changed` |
| yes | different hash | `both_changed` "Mudou nos dois lados" | opens the choice (S4) | opens the choice (S4) |
| never synced here | none | `not_sent` "Ainda não enviado" | refused `sync_remote_missing` | first send |
| never synced here | this ledger's file | `both_changed` | opens the choice | opens the choice |
| synced before | none | `remote_missing` "Cópia não encontrada na pasta" | refused `sync_remote_missing` | sends after a confirmation |
| any | another ledger's file | `folder_other_ledger` "Pasta de outro livro" | refused `sync_folder_other_ledger` | refused `sync_folder_other_ledger` |
| any | folder missing or unreadable | `folder_unavailable` "Pasta indisponível" | refused `sync_folder_unavailable` | refused `sync_folder_unavailable` |
| (sync off) | — | `off` "Sincronização desligada" | — | — |

Found only when receiving (the state stays as it was, the stored hash is **not** updated, nothing
local changes): incomplete or tampered file (`sync_remote_incomplete`: the authenticated decryption
fails, which is how a half-synced file shows up), wrong passphrase (`sync_passphrase_wrong`), file
from a newer app (`sync_schema_too_new`), a file whose ledger inside is another one
(`sync_ledger_mismatch`), a file that decrypts but is not a sound ledger (`sync_remote_corrupt`).

**Invariants:** plaintext ledger bytes never go into the sync folder (snapshots and decrypted copies
live in `<dataDir>/tmp/`, removed on success, on failure and, for leftovers of a crash, on the next
start); the database never lives inside a sync folder and a sync folder is never inside the data
folder; the folder file is only ever replaced by renaming a fully written temporary file in the same
folder; nothing local is replaced before the received copy has been decrypted, inspected, migrated
if older and integrity-checked in `<dataDir>/tmp/`; a local backup is written before every replace,
a failure after it puts it back, and no stale `-wal`/`-shm` survives a replace; the stored hash and
counter change only after a completed send or receive; a ledger's folder is never another ledger's
folder on this machine; the passphrase is never logged, never in an error's params, never in
`ledgers.json`, the database or the sync folder.

**Two-machine Go test harness** (used by S1 to S8): `internal/sync` tests build two machines as two
temp data folders (each with its own `ledgers.Manager`, registry and injected clock) and give each
its own temp view of the sync folder, plus a "cloud" helper that propagates files from one view to
the other on demand and can hold a file back, deliver it truncated (zero bytes, header only, cut in
the payload), flip bytes, delete it, or add a conflicted copy next to it. Keyring through
`keyring.MockInit()` / `MockInitWithError`; the age scrypt work factor lowered in tests. Every test
that writes ends with the integrity check on both machines and a scan proving no file in either
folder view starts with the SQLite header (`SQLite format 3\0`) and `<dataDir>/tmp/` is empty.

---

### M3-S1: Sync settings per ledger and status

**As** the user, **I want** to turn sync on for one livro, point it to a folder and always see
whether this computer and the folder are in step, **so that** I know when to send or receive.

**Acceptance criteria**
- [x] `ledgers.json` entries gain an optional `sync` block with the per-machine state above; a
      registry without it loads unchanged and round-trips; `Disable` removes the block and never
      touches the folder's files. Tests.
- [x] `internal/sync` (no Wails imports): `FileName(ledgerID)` returns `<ledger_id>.fpl.age`;
      `ValidateFolder` refuses, with typed codes: missing or unreadable (`sync_folder_unavailable`),
      not writable (a probe file is created and removed: `sync_folder_not_writable`), inside the
      data folder or containing it (`sync_folder_inside_data`), equal to or nested with another
      ledger's folder on this machine (`sync_folder_used_by_ledger`), holding another ledger's file
      (`sync_folder_other_ledger`). A folder holding this ledger's file is accepted (state
      `both_changed` until the user chooses). Table-driven tests for every case.
- [x] A way to read the current `meta.change_counter` of the open ledger (`Session.ChangeCounter`),
      used only for the state.
- [x] `sync.Status` needs no passphrase and decrypts nothing: it streams the folder file through
      SHA-256 and returns the state of the table, the folder file's modified time, the number of
      local changes since the last sync (`change_counter - syncedChangeCounter`, when synced here)
      and `lastSyncAt`. Tests for every row on two machines (the folder files written as plain bytes
      by the harness; detection does not depend on their content), including a conflicted copy next
      to the file (ignored) and a changed modified time with the same bytes (still `in_sync`).
- [x] `services.SyncService` registered in `main.go`: `Settings`, `Configure(folder)`, `Disable`,
      `SetAskOnClose(bool)`, `Status`; `FileService.PickFolder(title)` with the dialog function
      injected from `main.go` (services keep no Wails import).
- [x] Screen "Sincronização" (`#/sincronizacao`) for the open livro: off by default; choose the
      folder; a short explanation (the folder is kept in sync by your cloud program, the livro itself
      stays on this computer, the copy in the folder is protected by a frase-senha, nothing happens
      until you press Receber or Enviar); the state, the last sync and the folder file's modified
      time ("Arquivo na pasta modificado em …", information only); "Perguntar ao fechar" (on);
      disable with a confirmation saying the folder's file stays where it is.
- [x] The state chip is always visible for a synced livro in the ledger header / sidebar, uses
      existing badge variants only, opens the screen, and is refreshed on open, after every sync
      action, after every write (through the account refresh that nearly every write already
      does) and on window focus and route change.
- [x] Mock bindings `frontend/src/mocks/sync.ts` (in-memory folder with a test hook to set the
      remote and local state) mirror the validation codes; PT-BR messages and `errors.ts`
      translations for every code; Vitest for the state-to-chip helper.
- [x] Playwright on mock bindings (bundled Chromium): configure, each refusal message, the chip in
      every state, disable.

**Out of scope:** sending and receiving (S2, S3), the passphrase (S2, S5), watching the folder in the
background (the state is read on the events above).

**Dependencies:** M1-S3, M2-S4.

---

### M3-S2: Send (Enviar), with encryption

**As** the user, **I want** to send the current state of my livro to its sync folder, encrypted,
**so that** my other computer can receive it and the cloud provider sees nothing readable.

**Acceptance criteria**
- [x] `filippo.io/age` added to `go.mod` at a pinned version, recorded in `technical-decisions.md`;
      passphrase (scrypt) recipient and identity only; no crypto of our own.
- [x] `sync.Send` refuses before writing anything: `sync_not_configured`,
      `sync_folder_unavailable`, `sync_folder_other_ledger`, `sync_remote_changed` (folder file hash
      differs from `syncedRemoteHash`), `sync_both_changed`, `sync_remote_missing` unless the user
      confirmed (state `remote_missing`). In `in_sync` it returns `in_sync` and writes nothing.
- [x] Steps, in order: `VACUUM INTO` snapshot to `<dataDir>/tmp/` with the ledger left open; read
      the snapshot's own `change_counter`; encrypt it, streaming, to
      `<folder>/<file>.<random>.partial` while hashing the ciphertext; flush and close; **re-hash the
      folder file right before the rename** and refuse with `sync_remote_changed` if it no longer
      matches; rename over `<file>`; remove the plaintext snapshot; store `syncedRemoteHash` (hash of
      the file written), `syncedChangeCounter` (the snapshot's counter) and `lastSyncAt`.
- [x] Any failure removes this send's `.partial` and the plaintext snapshot and leaves the folder
      file and the stored state as they were. `.partial` files left by a crash are removed by the
      next send when their modified time is more than one hour old (cleanup only, never a state
      decision); younger ones are left alone.
- [x] Minimal passphrase dialog (S5 completes it): asked on every send. First send of the livro to
      this folder: typed twice, 8 to 256 characters, with the loss statement "Sem a frase-senha, a
      cópia na pasta não pode ser aberta por ninguém, nem por você. O livro neste computador
      continua acessível." Later sends: typed once and checked against the current folder file's
      header before anything is written (`sync_passphrase_wrong`); with no folder file
      (`remote_missing`) it is typed twice as on the first send. The service receives it per
      call and keeps nothing.
- [x] `SyncService.Send(passphrase, confirmMissing)`; "Enviar" on the sync screen (busy state,
      other sync actions disabled while it runs); toast "Livro enviado para a pasta"; translated
      failures.
- [x] Go tests on two machines: first send into an empty folder (one file with the right name; it
      decrypts to the same accounts, transactions and `change_counter`); second send after a change;
      send with nothing changed writes nothing (same bytes); refused when the other machine sent
      after this one's last sync, with nothing written; the folder file changed between the first
      check and the rename (hook) → refused, folder holds the other machine's file; **interrupted
      send** (fault injected after the `.partial` is written and before the rename; and a crash
      leaving a `.partial`) → the previous folder file is intact and the other machine still
      receives it; old `.partial` cleaned, young one kept; folder removed mid-send → error, state
      unchanged; wrong passphrase on a later send → nothing written; a write landing after the
      snapshot leaves the state `local_changes` (the stored counter is the snapshot's);
      `remote_missing` sends only with the confirmation; the passphrase absent from the log file and
      `ledgers.json`.
- [x] Mock bindings and Playwright: first send with the double entry and the mismatch message, the
      chip turning "Sincronizado", the `sync_remote_changed` refusal, the missing-file confirmation.

**Out of scope:** receiving (S3), remembering or changing the passphrase (S5), sending on close (S8).

**Dependencies:** M3-S1.

---

### M3-S3: Receive (Receber), verified, backup first

**As** the user, **I want** to replace my local livro with the version in the folder only after it
has been checked, **so that** I continue where I stopped on the other computer and a bad or
half-synced file never reaches my data.

**Acceptance criteria**
- [x] `sync.Receive` returns `in_sync` (nothing to do) or `received`, or refuses with
      `sync_not_configured`, `sync_folder_unavailable`, `sync_folder_other_ledger`,
      `sync_remote_missing`, `sync_local_changes`, `sync_both_changed` (until S4 routes it to the
      choice).
- [x] Verification on a local copy, before anything is replaced: copy the folder file to
      `<dataDir>/tmp/` while hashing it (what is verified is exactly what was hashed); decrypt the
      copy into `<dataDir>/tmp/`; an unparsable header, a failed payload authentication or an
      unexpected end of file → `sync_remote_incomplete`; no matching passphrase →
      `sync_passphrase_wrong`; `db.Inspect` → `sync_schema_too_new` (`found`, `supported`) or, for
      `not_a_ledger`, `sync_remote_corrupt`; a `ledger_id` other than the open ledger's →
      `sync_ledger_mismatch`; an older schema is migrated on the temp copy; integrity issues →
      `sync_remote_corrupt` (`count`). Any refusal leaves the local ledger and the stored hash and
      counter untouched and removes the temp files.
- [x] Replace: `Session.Snapshot("before-pull")`; close the session; no `-wal`/`-shm` of the old file
      left; rename the verified copy over `ledgers/<ledger_id>.db`; reopen without asking the open
      password again in this session; a failure after the backup puts it back
      (`sync_replace_failed`). Then store the copy's hash, the received `change_counter` and
      `lastSyncAt`.
- [x] If the received ledger's open password hash differs from the current one (set, changed or
      removed on the other computer), a notice says it applies from the next time the livro is
      opened.
- [x] After a receive the state is `in_sync`, the services read the new database through the session
      holder, and the frontend reloads the current screen (`ledgerState.reload()`; no Wails event, see technical-decisions).
- [x] "Receber" on the sync screen; toast "Livro recebido da pasta. A versão anterior deste
      computador foi guardada como cópia de segurança."; "Tentar de novo" on
      `sync_remote_incomplete`.
- [x] Go tests on two machines: A sends, B receives (same accounts, transactions, tags, payees and
      `change_counter`; B's `before-pull` backup exists; B is `in_sync`); nothing to receive; only
      local changed → refused; both changed → refused, nothing touched; **half-synced or truncated
      file** (zero bytes, header only, cut in the payload, one flipped byte) → `sync_remote_incomplete`
      with the stored hash unchanged, then the full file arrives and the receive succeeds; wrong
      passphrase; **schema newer than the app** (fixture with a higher version) refused before
      replacing; older schema migrated; **another ledger's file** renamed to this ledger's name →
      `sync_ledger_mismatch`; a valid age file that is not SQLite → `sync_remote_corrupt`; failure
      injected at the rename restores the local file; a stale `-wal` before the replace leaves only
      the received data; B's clock two days behind changes nothing (hash, not time); folder
      unreachable → refused; different open password → notice flag set.
- [x] Mock bindings and Playwright: remote changed → receive → data on screen changes and the toast
      shows; incomplete → message, retry succeeds after the mock completes; wrong passphrase; schema
      too new; open password notice.

**Out of scope:** the both-changed choice (S4), receiving automatically (never: M3 has no automatic
sync).

**Dependencies:** M3-S2.

---

### M3-S4: State and the both-changed choice

**As** the user, when the livro changed here and in the folder since the last sync, **I want** to
choose which version stays, with the other one kept as a copy, **so that** nothing is merged or lost
silently.

**Acceptance criteria**
- [x] In `both_changed`, "Enviar" and "Receber" open the choice screen (`#/sincronizacao/escolher`)
      instead of failing. It shows only what is cheap and certain: when the folder file was last
      modified, and how many changes were saved on this computer since the last sync
      (`change_counter - syncedChangeCounter`) or "Este computador ainda não sincronizou este livro
      com esta pasta" when never synced here. No transaction-level comparison. Text: "O FinancePlus
      não junta as duas versões."
- [x] `sync.Choice` returns that information plus the folder file hash it was computed from; both
      choices take that hash and refuse with `sync_remote_changed_again` (back to the screen with
      fresh information) if the folder file changed meanwhile.
- [x] "Manter a minha": confirmation naming the version set aside; the folder's current file is
      copied byte for byte to `backups/<ledger_id>/<stamp>-discarded-remote.fpl.age`
      (`Manager.StoreBackup`, no decryption needed, so it works even for a file that does not
      decrypt); then the S2 send runs against the hash from the screen.
- [x] "Usar a da pasta": confirmation naming the version set aside; `Session.Snapshot("discarded-local")`
      (instead of `before-pull`), then the S3 receive with all its checks; a failed check leaves both
      sides untouched.
- [x] "Cancelar" is always possible: nothing changes, the chip stays "Mudou nos dois lados", and the
      livro keeps working on this computer.
- [x] Both confirmations say where the set-aside version is kept ("fica guardada nas cópias de
      segurança deste livro"). Keyboard reachable; works on narrow windows.
- [x] Go tests on two machines: both change → the information is right (count and modified time);
      keep mine → the `discarded-remote` file equals the previous folder file's bytes, the folder now
      decrypts to A's data, A is `in_sync`, B then sees `remote_changed`; use the folder's → the
      `discarded-local` backup holds A's previous data, local equals the folder's, `in_sync`; the
      folder file changes between screen and choice → both choices refused, nothing changed;
      **never synced here with this ledger's file** → `both_changed` and each choice works; a folder
      file that never decrypts can still be replaced by "Manter a minha" and is kept as a backup.
- [x] Mock bindings and Playwright: both choices with their confirmations, cancel, the race message.

**Out of scope:** merging, picking transactions from either side, a diff of the two versions.

**Dependencies:** M3-S2, M3-S3.

---

### M3-S5: Passphrase (remember, change, loss warning)

**As** the user, **I want** to choose whether this computer remembers the livro's frase-senha and to
change it, **so that** syncing is convenient without the frase-senha ever being stored in the open.

**Acceptance criteria**
- [x] `zalando/go-keyring` added to `go.mod` at a pinned version, recorded in
      `technical-decisions.md`. `internal/config` keyring wrapper (service `FinancePlus`, account
      `sync:<ledger_id>`): remember, recall, forget; one entry per ledger per machine; nothing stored
      anywhere else.
- [x] The passphrase dialog gains "Lembrar neste computador" (off by default), stored only after the
      passphrase worked (a send or a receive succeeded with it). A remembered passphrase is used
      without asking.
- [x] A remembered passphrase that fails with `sync_passphrase_wrong` makes the dialog ask again with
      "A frase-senha pode ter sido trocada no outro computador. Digite a frase-senha atual."; the
      entry is replaced only after a successful decryption with the new one.
- [x] Keyring unavailable (`keyring_unavailable`): the option is disabled with "Este computador não
      oferece um cofre de senhas; a frase-senha será pedida a cada vez." Sync still works.
- [x] "Trocar a frase-senha" on the sync screen: the current one (checked against the folder file),
      the new one twice (8 to 256 characters), then a send with the new one as part of the same flow
      (even with no local change), so nothing has to hold the new passphrase until later. Allowed in
      `in_sync` and `local_changes`; in other states refused with that state's code. The remembered
      entry follows only after the send succeeds. The other computer finds out on its next receive
      (previous criterion).
- [x] The loss statement is shown on the first send, in the change dialog and on the sync screen.
- [x] "Esquecer neste computador"; disabling sync and deleting the livro clear the entry.
- [x] Go tests with `keyring.MockInit()` and `MockInitWithError`: remember / recall / forget; two
      ledgers never share or overwrite an entry; unavailable keyring; change on A, B with the old
      remembered one gets `sync_passphrase_wrong` and its entry is kept, with the new one receives and
      the entry is replaced; a change refused in `remote_changed`; the passphrase absent from the log,
      `ledgers.json`, the database and the sync folder.
- [x] Mock bindings and Playwright: remember then send without a dialog, changed on the other
      computer, keyring unavailable text, change flow, forget.

**Out of scope:** recovering a lost frase-senha (impossible by design), key files.

**Dependencies:** M3-S2 (and M3-S3 for the changed-elsewhere path).

---

### M3-S6: Local backups and restore

**As** the user, **I want** to see the automatic copies of my livro on this computer and go back to
one, **so that** a wrong receive, choice or import can always be undone.

**Acceptance criteria**
- [x] Backup kinds, each with its own window of the newest **30**: `before-undo` (exists),
      `before-pull`, `discarded-local`, `discarded-remote` (`.fpl.age`, the folder file as it was),
      `before-restore`, `before-migration`. Pruning counts `.db` and `.fpl.age` files of a kind
      together. A deleted ledger's final backup is never pruned. Backups never live in a sync folder.
- [x] `before-migration`: when `db.Inspect` reports a schema older than the app, `Session.Open`
      writes a `VACUUM INTO` copy from a connection that does not migrate, before `db.Open` migrates
      (today it migrates without one).
- [x] The open livro's backups are listed newest first with the kind label, time (from the name)
      and size; for `.db`, a read-only `db.Inspect` adds the schema version, transaction count and
      latest transaction date; an unreadable file is listed as "não pôde ser lida" and cannot be
      restored (`backup_unreadable`).
- [x] Restore: refuses another ledger's file (`backup_other_ledger`), a newer schema
      (`schema_too_new`) and a non-ledger (`not_a_ledger`); a `.fpl.age` backup asks for the
      frase-senha and is decrypted into `<dataDir>/tmp/`; otherwise writes `before-restore`, migrates
      and checks the copy in `<dataDir>/tmp/`, replaces as in S3, and sets `change_counter` to the
      previous local value + 1 (so sync sees a local change); the pre-restore file is put back on any
      failure; the backup file itself is never changed. A different open password gets the S3 notice.
- [x] Configurações > "Cópias de segurança deste livro" with PT-BR labels ("Antes de desfazer uma
      importação", "Antes de receber da pasta", "Versão deste computador deixada de lado", "Versão
      da pasta deixada de lado", "Antes de restaurar", "Antes de atualizar o livro"), restore with a
      confirmation naming the date and saying the current state is kept as a copy first.
- [x] Go tests: windows per kind independent, mixed extensions pruned together; `before-migration`
      only for an older schema; restore round trip (balances back); `.fpl.age` restore with the
      right and a wrong passphrase; refusals; failure injection puts the file back; after a restore
      on a synced ledger the state is `local_changes` (or `both_changed` if the folder changed).
- [x] Mock bindings and Playwright: list, restore with confirmation, refusal message.

**Out of scope:** deleting or exporting backups from the app, backups while the app is closed, daily
backups.

**Dependencies:** M2-S5. Labels for kinds written by M3-S3 and M3-S4 show once those exist.

---

### M3-S7: Add an existing ledger from a sync folder

**As** the user on a second computer, **I want** to add a livro that already lives in a sync folder,
**so that** I can work on it here without recreating anything.

**Acceptance criteria**
- [x] Ledger picker: "Adicionar de uma pasta de sincronização" → folder dialog → the folder must hold
      exactly one `<uuid>.fpl.age` (none: `sync_remote_missing`; several: `sync_folder_several_ledgers`)
      and pass the S1 folder rules → a UUID already registered here is refused
      (`sync_ledger_already_here`) with an offer to open that livro → passphrase (S5 dialog,
      "Lembrar neste computador" available) → the S3 verification into `<dataDir>/tmp/` (the
      `ledger_id` inside must equal the file name's) → moved to `ledgers/<ledger_id>.db` with the
      **same `ledger_id`** → registry entry with the sync block (folder, hash, received counter) →
      state `in_sync` → open (the open password asked if it has one).
- [x] A name already used by another livro here gets " (2)" (names stay unique ignoring case).
- [x] Nothing is left behind on failure (no ledger file, no registry entry, `<dataDir>/tmp/` empty).
- [x] Go tests: A creates and sends, B adds (same ID and data, `in_sync`), then B changes and sends
      and A receives; adding twice refused; wrong passphrase; truncated file; newer schema; file
      name and inner `ledger_id` differ; several ledgers' files; name clash.
- [x] Mock bindings and Playwright: add, wrong passphrase, already here.

**Dependencies:** M3-S3, M3-S5.

---

### M3-S8: Ask on close

**As** the user, **I want** the app to ask whether to send my changes when I close the livro,
switch to another or quit, **so that** I do not leave the other computer behind by forgetting to
send.

**Acceptance criteria**
- [x] `sync.ShouldAskOnClose` is a pure decision (table-driven tests): ask only when sync is
      configured for the livro, "Perguntar ao fechar" is on and local changed
      (`change_counter != syncedChangeCounter`, so `local_changes`, `both_changed`, and a livro never
      sent here); never when sync is off, the folder is not configured or nothing changed. A folder
      problem does not suppress the question; it shows up as the send's error.
- [x] Triggers: closing the livro, switching to another and quitting the app. Quitting: the Wails
      shell (`main.go`, thin) hands the window-close request to the frontend, which closes the
      window once the user has decided; a send in progress finishes before the app exits.
- [x] Dialog "Enviar as alterações deste livro para a pasta antes de fechar?" with "Enviar",
      "Fechar sem enviar" and "Cancelar". Never silent; "Cancelar" leaves everything open.
- [x] "Enviar" runs the normal S2 send: the passphrase dialog when not remembered, the S4 choice
      screen in `both_changed` (cancelling there cancels the close). If the send fails, the window
      stays open with the plain-language error and offers "Fechar mesmo assim" and "Cancelar".
- [x] Opening a synced livro only shows its state; nothing is received or sent automatically.
- [x] "Perguntar ao fechar" (S1 setting, on by default) turns the dialog off for that livro on this
      computer.
- [x] Go tests: the decision table; a two-machine cycle through the services (A changes, close with
      send; B receives, changes, close with send; A receives) ends with both `in_sync`.
- [x] Mock bindings and Playwright: close and switch with and without changes, cancel, send that
      fails then "Fechar mesmo assim", quit simulated through the mock close event, setting off.

**Out of scope:** sending automatically, in the background or on a timer; receiving on open.

**Dependencies:** M3-S2, M3-S4 (and M3-S5 for the remembered passphrase path).

---

### M3 definition of done

The user moves one real livro between two computers through their cloud folder at least once in each
direction (Enviar on one, Receber on the other), adds it on the second computer with S7, forces one
"Mudou nos dois lados" and resolves it by choice, sees the ask-on-close dialog after a change, and
restores one backup, with no change lost and nothing readable leaving the machine (the folder holds
only the encrypted file). Checked by the user locally in the real Wails window on both computers; the
automated coverage is the two-machine Go tests (normal send and receive, both changed, never-synced
cases, half-synced or truncated file, wrong passphrase, schema newer than the app, another ledger's
file, interrupted send, folder unreachable, refusal to send over a changed folder) and Playwright on
mock bindings.

## M4: Cards + recurrences

**Goal:** the next months' card statements and bills are visible ahead of time, and a real
statement line replaces its forecast instead of duplicating it.

**Decided by the user (24/10/2026):** each installment is its own transaction in the statement
cycle it is billed in (spending is recognized per installment, as the bank bills; the whole-purchase
liability alternative is dropped). Everything below that is not marked "user" is the builder's
call, written down so it can be reviewed before work starts.

**Builds on:** `accounts.closing_day` / `due_day` and `subtype = credit_card` (schema v1, no UI yet);
`transactions.status = 'forecast'`, nullable `splits.amount` with `amount_estimated`, and the
triggers that require an amount to post (schema v1, no producer yet); `ImportCardInvoice` (closing,
next closing, due date and total from the Mercado Pago invoice); the M2 transfer-pair link for card
payments; the review pipeline `importers.Plan` / `Commit`; `PostEntry` and `PostTransaction`; the
integrity check. Not there yet and added by these stories: tables `card_statements`,
`installment_plans`, `scheduled_transactions` and `holidays` (migrations after `00010`), the columns
`transactions.schedule_id` and `installment_plan_id`, `internal/cards`, `internal/schedule`, and the
`finances-core` scheduler test catalog (the sibling folder `../finances-core` is the source).

**Dependency order:** two tracks that meet in S7.
- **Cards track:** S1 → S2 → S3.
- **Recurrence track:** S4 → S5 → S6 → S8.
- **S7** needs S3 and S6 (the two producers of forecasts) and lands last; **S8** needs S6 only.
- **Start:** S4 (pure Go, no schema) and S1 can run in parallel.

### M4 shared rules (apply to every story)

**Words in the UI (PT-BR, Paraglide, keys `cards_*`, `schedule_*`):** "cartão", "fatura" (aberta,
fechada, paga), "fecha dia", "vence dia", "Registrar pagamento", "parcela" ("3 de 10"), "Parcelar",
"Previsto", "Agendado", "Repetir", "valor estimado", "valor a definir", "dia útil", "feriado".
Never "forecast", "split", "liability", "statement", "cron", "rrule", nor any accounting term
outside the advanced splits section. Every failure says what happened, whether anything changed and
what to do next.

**Typed errors (stable codes, params):** `card_not_a_card`, `card_cycle_missing` (card has no
closing or due day), `statement_not_found`, `statement_payment_account_invalid`, `statement_payment_not_a_payment`,
`statement_payment_linked_already`, `statement_payment_not_linked`,
`installment_count_invalid` (`min`, `max`), `installment_amount_invalid`,
`installment_plan_not_found`, `installment_plan_invalid_selection`, `installment_discount_invalid`, `installment_plan_invalid_selection`, `installment_plan_has_posted` (realized installments cannot be
rewritten), `rule_invalid` (`field`), `rule_unsupported_combination` (every N days with a month
restriction), `schedule_not_found`, `schedule_has_no_splits`, `forecast_not_found`,
`forecast_not_forecast`, `holiday_duplicate`, `holiday_date_invalid`. Each has a PT-BR message and
an `errors.ts` entry.

**Forecast entries never count** in balances, the register's running balance, realized figures,
the integrity balance check, reconciliation, the Home summary or the to-review list. They show in
the register and statement views only as "Previsto" rows (muted, never selectable for batch edit)
and in projections. A forecast becomes posted only through S6 ("Marcar como realizado") and S7 (a
match on import), each inside one DB transaction through `internal/bookkeeping`, bumping
`change_counter` once.

**Forecast horizon (my call):** occurrences are materialized for the next **12 months** from today
and topped up when a ledger opens and after any change to a template. Past forecasts that were never
realized stay as "Atrasado" until the user realizes, skips or deletes them; they are never dropped
silently.

**One producer per transaction:** a transaction has at most one of `schedule_id` and
`installment_plan_id`.

---

### M4-S1: Card settings and statements by cycle

**As** the user, **I want** to say when my card closes and is due and see its faturas, **so that** I
know what the open fatura holds and what is coming.

**Acceptance criteria**
- [x] Card account creation and edit ask "Fecha dia" and "Vence dia" (1 to 31; 29 to 31 mean the
      last day in shorter months). The card-form gap noted in M1-S5 closes here. A card without
      them still works but shows `card_cycle_missing` where a fatura is needed.
- [x] `internal/cards`: pure cycle math. For a card and a date, the statement it belongs to:
      period = (previous closing, closing]; a purchase on the closing day goes in that fatura
      (my call, checked against the Nubank OFX and Mercado Pago invoice fixtures and revised if
      they disagree). The due date is the first due day after the closing. Table-driven tests:
      days 29, 30 and 31 in February and 30-day months, leap year, year change, due day before the
      closing day (due next month), purchase on the closing day and on the first day, invalid
      settings.
- [x] Statement membership is **derived from the transaction date**, not stored (the sketch's
      `transactions.statement_id` is dropped; `technical-decisions.md` is updated). `card_statements`
      holds only what cannot be derived: the **actual** closing and due dates when an imported
      invoice states them (they win over the computed ones and shift the neighboring periods) and
      the payment link (S2). Rows are created lazily.
- [x] Statement states: **aberta** (closing in the future), **fechada** (closed, not fully paid) and
      **paga** (S2). Total = sum of posted card splits in the period (purchases minus refunds;
      payments are not part of it). Open and future faturas also show the "Previsto" figure (the
      forecast rows, separate from the total).
- [x] Card screen: the card's register header gets a "Faturas" button that opens `#/contas/<id>?aba=faturas`
      (a screen of its own with a back button, instead of a tab strip over the register): the open
      fatura first with total, closing and due dates and days left, then the future ones (previews,
      up to 12 months) and the closed ones, newest first; opening a fatura lists its transactions
      with the register's columns, "Previsto" rows marked.
- [x] Home shows, per card with settings, the open fatura total and due date.
- [x] An imported card invoice (M2-S13) that states closing and due dates records them in
      `card_statements`; when they differ from the computed ones, the fatura says so ("O banco
      fechou esta fatura dia X"); no transaction is moved by it.
- [x] Go tests: cycle math table, derived membership, total excluding payments and forecasts, actual
      dates overriding computed ones, ledger isolation. Mock bindings and Playwright: set a card's
      days, the Faturas tab with open, future and closed faturas, a card without settings.

**Out of scope:** paying the fatura (S2), installments (S3), several cards sharing one limit,
moving a transaction to another fatura by hand, statement export.

**Dependencies:** M1-S4, M2-S13 (for the actual dates).

---

### M4-S2: Statement payment as a linked transfer

**As** the user, **I want** to pay a fatura from a bank account and see it as paid, **so that** the
card's debt and my bank balance both move in one step and I know which faturas are settled.

**Acceptance criteria**
- [x] "Registrar pagamento" on a closed (or open) fatura: from account (asset, default the last used for
      this card), date (default the due date, or today when past), amount (default the fatura's
      remaining total, editable for partial or rounded payments). It posts a transfer *Saiu de* the
      bank account *Foi para* the card, with no tags, linked in `card_statements`
      (`payment_transaction_id`, one row per link so several payments can attach to one fatura).
- [x] A fatura is **paga** when its linked payments cover its total; less leaves it "paga em parte"
      with the remainder shown; more is allowed (credit on the card) with a notice.
- [x] **Existing card payments link, not duplicate:** a transfer into the card account (from M2's
      "link as transfer" or typed by hand) can be attached to a fatura from its screen; the fatura
      suggests transfers into the card dated between its closing and 45 days after its due date.
      Nothing links silently.
- [x] Unlink removes only the link; the transfer stays. Deleting a linked transfer clears the link
      through the normal delete path.
- [x] The payment shows in the card's register as usual and never counts in any fatura's total.
- [x] Go tests: pay in full, partial, over, two payments, unlink, delete of a linked transfer,
      payment never in totals, invariants (two splits sum to zero, `change_counter` once). Mock
      bindings and Playwright: pay in full, partial, link an existing transfer, unlink.

**Out of scope:** paying from several accounts in one operation, scheduling the payment (S6 can
schedule a recurring transfer), interest and late fees (ordinary expenses the user records).

**Dependencies:** M4-S1.

---

### M4-S3: Installment purchases with forecast installments

**As** the user, **I want** to register a purchase in N installments and see each remaining
installment in its future fatura, **so that** I know my commitments months ahead.

**Acceptance criteria**
- [x] Model (user decision): one transaction per installment, dated in its fatura's cycle: *Despesa*
      debit (the purchase's tags and payee) and the card credit, `installment_plan_id` set. The
      first installment is **posted** when its date is today or past, the others are **forecast**.
      `installment_plans`: card, purchase date, count, total, payee, tags, description. The
      installments sum to the total; the rounding remainder goes to the **first** one (R$ 100,00 in
      3 = 33,34 + 33,33 + 33,33).
- [x] Form: the card purchase gets "Parcelar" (2 to 48) with the table of installments (date and
      amount) shown before saving; the amount is entered as the **total** or **por parcela** (a
      switch, since statements show the latter). One installment per fatura, dates from S1; a card
      without cycle settings is refused with `card_cycle_missing`.
- [x] Installment marker parsing in the importers' shared code (not per source): "Parcela 3 de 10",
      "3/10", "PARC 03/10" give (`n`, `count`) on the line; the marker leaves the cleaned payee name
      as today and the raw description is untouched. Table-driven tests with the real formats of
      the Nubank OFX and Mercado Pago fixtures.
- [x] **Installments stay related** through `installment_plan_id` (each transaction knows its plan
      and its number `n`; the plan knows its installments), visible everywhere a row appears: the
      register and fatura rows carry the "3 de 10" badge, whose click opens the plan; the details
      panel gets a "Parcelas desta compra" section listing every installment (number, date, fatura,
      amount, realizada or prevista) with each one opening its own details; the register filter gets
      "Compra parcelada" (pick a plan) to see only its installments.
- [x] **Group existing transactions into a plan** ("Agrupar como parcelas", from a selection of 2 or
      more card transactions, for example installments already imported before any plan existed):
      confirms the order, count and total, assigns `installment_plan_id` and `n`, and offers to
      create the remaining installments as forecasts. Refused (`installment_plan_invalid_selection`)
      for forecast rows, different cards or transactions already in a plan. "Tirar da compra
      parcelada" detaches one transaction without deleting it (plan total and count are recomputed
      over what is left, shown for confirmation).
- [x] Plan screen from a row: "Parcela 3 de 10" badge, the remaining installments with their fatura,
      amount paid so far and left. Editing future installments (amount, tags, payee) applies to one
      or to "esta e as próximas"; changing the count or total regenerates only the forecast
      installments (`installment_plan_has_posted` blocks touching realized ones).
- [x] **Antecipar parcelas** (user decision 24/10/2026, modeled on how Nubank bills it, see
      `technical-decisions.md`): action on the plan, pick the remaining installments (any of them,
      the form suggests the last ones), the date of the anticipation and the **discount** the bank
      gave (0 allowed). Each chosen installment becomes **posted at its full value, dated the
      anticipation day**, so it leaves the future faturas and lands in the fatura of that date (its
      `n` and the "3 de 10" badge stay). The discount is **its own transaction**, a credit on the
      card against *Despesa* with the plan's tags and payee, same date, linked to the plan
      (`installment_plan_id`, flagged as the plan's discount; it has no `n`). The plan shows
      "Desconto obtido" (sum of its discounts) and "Antecipada em <data>" on the installments.
      Irreversible like the bank's: undoing is the ordinary delete of those transactions, which
      puts nothing back (the user can regenerate forecasts with the plan edit). Several
      anticipations of one plan are allowed. Refused (`installment_plan_invalid_selection`) for
      installments already posted.
- [x] "Cancelar parcelas restantes": deletes the remaining forecast installments, keeps the realized
      ones and marks the plan ended. A refund of a realized installment is an ordinary refund.
- [x] S1 previews include the forecast installments; the register shows them as "Previsto" with the
      "3 de 10" badge, in a block of its own above the list (they never enter the running balance). Forecast dates are recomputed when the card's closing or due day changes.
- [x] Go tests: anticipation (full values moved to the date's fatura, discount linked, zero discount, two anticipations, posted ones refused), total split with remainder, dates across a year change and short months, first
      posted or forecast by date, regenerate, cancel, edit this and following, integrity (each
      plan's installments sum to its total), no forecast in balances. Mock bindings and Playwright:
      create (total and per installment), see previews, open the plan from a badge and the details panel, group imported installments, detach one, edit the following, cancel, anticipate two of four installments with a discount (installments leave the future faturas, discount shown in the plan).

**Out of scope:** matching the imported installment to its forecast (S7), prepaying a whole
fatura, interest-bearing installments (the user records the extra cost as an expense), plans
across two cards.

**Dependencies:** M4-S1.

---

### M4-S4: Recurrence rules engine in Go

**As** the developer, **I want** a recurrence engine with the proven semantics of `finances-core`,
**so that** scheduled transactions generate the right dates before any UI exists.

**Acceptance criteria**
- [x] **Tests first:** the full `finances-core` scheduler catalog is ported to table-driven Go tests
      before the implementation (every day, lists of days, negative days, weekdays, nth and last
      weekday, month lists, intervals with a reference date, duplicates, nonexistent days skipped);
      the port is checked against the source folder.
- [x] `internal/schedule`: typed `Rule` (day part: any, list including negatives, every N days,
      weekdays, weekdays with occurrence `-4..4`; month part: any, list, every N months anchored to a
      reference date), validation (`rule_invalid`, `rule_unsupported_combination`), `Next(after)` and
      `Between(from, to)` over nominal dates, an end condition (until a date or N occurrences), JSON
      (de)serialization validated by the types, and the textual `dia mês` format for tests and logs.
- [x] Pure: no database, no clock (callers pass dates), no Wails; deterministic; sanity check on
      speed (12 years of daily dates in under 50 ms).
- [x] Cases beyond the catalog: `29` in February across leap and common years, `-1` in every month,
      "last Friday" in a month with five Fridays, an interval anchored in the future, end after N
      across a year change.

**Out of scope:** holidays and business days (S5), storage and UI (S6).

**Dependencies:** none.

---

### M4-S5: Holiday calendar and business-day adjustment *(holidays removed in T5, 27/10/2026: weekend-only adjustment; the checked items below describe what was built then)*

**As** the user, **I want** bills and salary to move to a business day when they fall on a weekend
or holiday, **so that** forecasts land on the real date.

**Acceptance criteria**
- [x] `internal/schedule/holidays`: Brazilian national holidays computed in Go for any year (fixed
      dates; Easter-based: Carnival Monday and Tuesday, Good Friday, Corpus Christi; Consciência
      Negra from 2024, my call). Easter by the standard computus, tested against known dates for
      2020 to 2035.
- [x] Carnival is a **setting** (default: not a holiday for business days, my call; the user can turn
      it on), stored in `meta` so it travels with the livro.
- [x] `holidays` table and screen (Configurações > "Feriados"): user holidays with date, name, "todo
      ano" or one year; duplicates refused (`holiday_duplicate`); the list shows national and user
      holidays of a chosen year, the national ones read-only.
- [x] `Adjust(nominal, mode, calendar)` with `none` | `previous` | `next` ("manter a data", "dia útil
      anterior", "próximo dia útil"); Saturdays and Sundays are never business days; it returns the
      nominal date together with the adjusted one so the next occurrence still comes from the rule.
- [x] Go tests: computus table, each national holiday, Carnival setting both ways, adjust across a
      month and a year boundary (Dec 31 to the next business day in January), a holiday on Friday
      followed by the weekend (a chain of non-business days), user holidays yearly and one-off.

**Out of scope:** state and city calendars shipped with the app (the user adds them), half-day
holidays, per-bank calendars.

**Dependencies:** M4-S4.

---

### M4-S6: Scheduled transactions and forecast generation

**As** the user, **I want** to register what repeats (rent, salary, subscriptions, bills) and see
those entries forecast ahead, **so that** my coming weeks and months are visible.

**Acceptance criteria**
- [x] `scheduled_transactions`: name, template (description, payee, parts with accounts and tags, as
      in a normal entry), rule (S4 JSON), business-day mode (S5), start date, end condition, amount
      state per part (**fixed**, **estimated** or **a definir**), paused flag.
- [x] Form "Novo agendamento" with the same from → to model as the entry forms plus "Repetir":
      guided options (todo mês no dia…, a cada N dias/semanas/meses, nos dias da semana…, o N-ésimo
      dia da semana do mês, no último dia do mês, em certos meses, a cada N meses) built into a
      `Rule`, with a **preview of the next 6 dates** (adjusted ones marked) before saving; end:
      nunca, em uma data, depois de N vezes. No cron text or JSON in the UI.
- [x] Generation materializes forecast transactions for the horizon (shared rules), idempotent per
      (schedule, nominal date), regenerated when the template or rule changes (only forecasts not
      yet realized are rewritten; realized ones are never touched), topped up when the ledger opens.
      Pausing stops generation and, after a confirmation, removes the future unrealized forecasts;
      resuming regenerates.
- [x] Unknown amounts: a forecast with no amount shows "valor a definir" with the average of the last 3
      realized occurrences next to it (`ScheduleEstimate`, 0 when none, shown as such); the projections that
      use it are M5-S7; an
      estimated one shows "~R$ X". Realizing requires the real amount (the posted trigger).
- [x] Actions on a forecast row (register, Agendados, fatura previews): **Marcar como realizado**
      (date and amount prefilled, posts it), **Pular esta** (kept as skipped so regeneration does not
      bring it back), **Mudar só esta** (date, amount, tags; other occurrences unchanged),
      **Excluir esta**. Realized ones keep `schedule_id` for the history.
- [x] "Agendados" screen (sidebar, `#/agendados`): name, rule in words ("todo dia 5, próximo dia
      útil"), next date, amount state, paused; the **upcoming 30 days** list with overdue items
      marked "Atrasado" and the actions above. Home shows the next 5 due items and the overdue count.
- [x] Edit asks "só as próximas" (default) or "também as já previstas"; deleting a schedule removes
      its unrealized forecasts and keeps realized transactions (`schedule_id` set to NULL); a
      posted transaction is never deleted by it.
- [x] Go tests: idempotent generation, regeneration after an edit, realized ones untouched, pause and
      resume, a skip surviving regeneration, adjusted dates, unknown-amount projection, forecasts out
      of every balance and report. Mock bindings and Playwright: create (monthly on day 5, next
      business day), date preview, realize with another amount, skip, edit, pause, overdue.

**Out of scope:** matching imported lines (S7), detection (S8), reminders or notifications,
cash-flow charts (M5-S7).

**Dependencies:** M4-S4, M4-S5, M1-S5.

---

### M4-S7: Matching imported lines to forecasts and installments

**As** the user, **I want** an imported line to replace its forecast instead of duplicating it,
**so that** my statements and bills line up with what I planned.

**Acceptance criteria**
- [x] In `importers.Plan`, a new line (not a duplicate) is matched against the **forecasts of the
      same account** by: same direction; date inside a window (default ±7 days from the forecast
      date) for schedule forecasts; amount equal, or inside a tolerance (default 10%) for
      estimated ones, any for "a definir"; payee equal (also through the alias-resolved payee).
      **Installment forecasts match by the parsed marker (S3), with no date window**: same card, same
      count, same `n`, same payee and the same amount, because an anticipated installment arrives
      months before its forecast date. Defaults are my call.
- [x] Result: a `match_forecast` status with the best candidate and a confidence (`high`: payee,
      amount and date agree; `low`: otherwise); with several equal candidates the review lists them.
      **Never silent:** the review shows "Parece ser: <nome>, <data>, R$ X" with "Usar a previsão"
      (the default for `high`) and "Criar nova"; nothing merges before the user confirms the review.
- [x] Commit: "Usar a previsão" **promotes** the forecast to `posted` (date, amount and description
      from the line; tags and payee from the line, or kept from the forecast when the line has
      none), records the import line link as for a created line and keeps `schedule_id` /
      `installment_plan_id`; the line counts as `created`. Two lines never promote the same forecast.
- [x] Undo of a batch (M2-S5) **demotes** a promoted forecast back to forecast with its original
      date, amount and state if it was not edited afterwards; otherwise the existing "edited
      afterwards" refusal applies. The undo preview counts them.
- [x] **Anticipation on import** (format in `technical-decisions.md`, fixture
      `nubank-card-anticipation.ofx`): a matched installment dated far from its forecast is still
      promoted; the promoted transaction takes the line's date, so it moves out of the future fatura
      and into the current one, and the review labels it "Antecipada" when the gap to the forecast
      date is over 7 days. A line "Desconto Antecipação <loja>" (credit, no marker; recognized by
      the text and the credit sign) is proposed as the plan's **discount** (S3): counterpart
      *Despesa* with the plan's tags and payee, never as income. The plan is suggested by the
      merchant name (the name may be truncated: prefix comparison on the cleaned names) and the
      same-day anticipated installments; with several candidate plans (same merchant, same day)
      the review lists them to choose, never guessing. Without any candidate it stays an ordinary
      credit the user can assign. The discount is linked to the plan on commit and counts in
      "Desconto obtido".
- [x] Unmatched **overdue** forecasts are listed in the review summary and marked "Atrasado"; the
      import never deletes them.
- [x] An installment line with no forecast (the plan was never registered) offers "Criar
      parcelamento" from the marker: the remaining N − n installments as forecasts (S3), the current
      one posted.
- [x] Go tests: matching table (window and tolerance edges, direction, payee through alias,
      installment marker, two candidates), the anticipation fixture (installments promoted months
      before their forecast date, discounts proposed per plan, two same-merchant plans left to
      the user, truncated merchant name, no discount candidate), promote, never twice, undo and demote, refusal when
      edited afterwards, overdue list, a two-month cycle (a schedule realized by import, the next one
      still forecast). Mock bindings and Playwright: match accepted, match refused, choose among two,
      create parcelamento from a marker, anticipation with discount linked to a plan, undo.

**Out of scope:** accepting matches without a review, computing or checking the bank's discount, learning matching weights, matches across
accounts.

**Dependencies:** M4-S3, M4-S6, M2-S3 to M2-S5.

---

### M4-S8: Recurrence detection from history

**As** the user, **I want** the app to notice what repeats in my history and offer to schedule it,
**so that** I do not have to type every subscription and bill by hand.

**Acceptance criteria**
- [x] `internal/schedule` detection (pure, over posted transactions): group by payee (or the
      normalized description when there is none) and direction; at least **3** occurrences;
      intervals classified weekly, monthly or yearly with a tolerance of a few days (default ±4; the
      monthly pattern accepts a stable day of the month or a stable weekday); amounts **stable**
      (within 3%) or **variable** (suggested as estimated, with the average); ignore groups already
      covered by an active schedule and groups the user dismissed.
- [x] Each suggestion carries a confidence, the inferred `Rule`, the next expected date, the amount
      (fixed or estimated) and the past occurrences it covers. Table-driven tests with synthetic
      series: stable subscription, variable electricity bill, salary on varying business days, yearly
      fee, a payee with erratic purchases (no suggestion), two charges per month, a series that ended.
- [x] "Sugestões" tab on the Agendados screen: "Criar agendamento" opens the S6 form prefilled and
      editable (on save the covered past transactions get `schedule_id`; no amount changes) and
      "Ignorar" (remembered per ledger, reversible in the same tab).
- [x] Detection runs on demand ("Procurar repetições") and after an import a toast says how many
      suggestions there are when that number grew (with a link to the tab); the tab label carries the count; it never creates anything by itself.
- [x] Go tests: the series above, dismissal persistence, linking past occurrences, a suggestion gone
      after its schedule exists. Mock bindings and Playwright: find, create from a suggestion, ignore.

**Out of scope:** learning from dismissals, treating transfers between own accounts as bills,
suggestions across payees.

**Dependencies:** M4-S6 (M4-S7 not required).

---

### M4 definition of done

On the user's real livro: a card has its closing and due days and shows the open fatura and the next
months' previews; a purchase in installments appears in each future fatura; a fatura is paid and
shows as paga; at least five real recurring items (rent, salary, a subscription, a variable bill, a
transfer) are scheduled and appear as forecasts with business-day adjustment; importing the next
real statements promotes the matching forecasts and installments without duplicates and the undo
restores them; detection suggests at least one real recurring item. Checked by the user in the real
Wails window. Automated coverage: the cycle and recurrence table tests, the ported `finances-core`
catalog, the generation and matching Go tests, and Playwright on mock bindings.

**Status (28/10/2026):** every story S1 to S8 is built, and the user went through all of them in the
real Wails window on a **test livro** ("Teste M4") with the synthetic fixtures (details in the progress
log). The definition of done above is **not met as written**: it asks for the user's real livro, five
real recurring items and the next real statements, none of which has been tried. Holidays were taken
out (T5) and the open follow-ups are T3, T4, T6 and T7 (layout abstractions, one-month default for
Previstos, showing the schedule of a transaction, stale installment descriptions).

## M5: Budgets + dashboards (outline)

- **M5-S1:** LayerChart setup (Svelte 5 compatible) and shared chart components.
- **M5-S2:** Monthly budgets by tag (optional account filter), copy/repeat.
- **M5-S3:** Budget vs. realized view (current month and history).
- **M5-S4:** Spending by tag tree (chosen trees) with drill-down.
- **M5-S5:** Spending by tag across trees, with overlap notice.
- **M5-S6:** Net worth over time.
- **M5-S7:** Projected cash flow (scheduled, statements, installments).
- **M5-S8:** Home dashboard with selected charts and budget status.
- **M5-S9:** Combined tag + account filters shared across reports.

---

## Technical tasks (not tied to a milestone)

- **T1: Strengthen the validation pipeline** (requested 24/10/2026; to be detailed with acceptance
  criteria before it starts). Today the checks are `go vet`, `go test`, the Vitest suite, the
  frontend type check and Playwright (`task test`, `task check`, `task e2e`). To add, all runnable
  locally with one task and repeatable in CI later:
  - **Static analysis (Go):** `staticcheck` or `golangci-lint` with a pinned, small rule set
    (errcheck, ineffassign, unused, gosimple, `sqlclosecheck`/`rowserrcheck` for the hand-written
    SQL), `gofmt`/`goimports` check, and `go mod tidy`/`verify` drift check.
  - **Static analysis (frontend):** ESLint with the Svelte 5 plugin (the runes-only rule of
    `AGENTS.md` enforced, no legacy `export let`, `$:` or stores for local state) and Prettier check;
    flag hardcoded UI strings outside Paraglide and unused i18n keys.
  - **Complexity and size:** cyclomatic and cognitive complexity limits (`gocyclo`/`gocognit` or
    the linter's equivalents; thresholds set from today's code so the gate starts green and only
    ratchets down), duplicate-code detection (`dupl`/`jscpd`) and a file-length warning.
  - **Security:** `govulncheck` (Go dependencies), `npm audit` for the frontend (production deps),
    `gosec` for the Go code (SQL built by string concatenation, weak crypto, file permissions),
    secret scanning (`gitleaks`) and a guard that no real statement, ledger database, snapshot or
    backup is staged (the privacy rule in `AGENTS.md`: `*.db`, `*.age`, `local/`, real `*.ofx`).
  - **Project invariants as checks:** a test or script that fails when a migration already applied
    is edited (hash of the shipped migration files), when a `ledger_id` column or a global
    `*sql.DB` appears, when a service returns user-facing text instead of `{code, params}`, or when
    a `Co-Authored-By`/attribution line is in a commit message.
  - **Tests as a gate:** race detector (`go test -race`) on the packages that use goroutines,
    coverage report per package with a floor that only goes up, and Playwright on the bundled
    Chromium only (never a branded browser, see `AGENTS.md`).
  - **Wiring:** one `task verify` that runs everything in a sensible order and stops at the first
    failure, a pre-commit hook for the fast subset (format, vet, lint, unit tests) and, once the
    repository has a remote runner, the same task in CI. Decide which checks block a commit and
    which only report. Record the chosen tools and versions in `technical-decisions.md` (new
    dependencies need justification there).
  - **Out of scope:** changing application behavior; fixing every finding at once (findings are
    triaged: fix, suppress with a written reason, or lower the rule).

- **T2: Code quality notes (review 26/10/2026; later revision, not a milestone).** Snapshot of
  a general evaluation. The Go core, typed errors, int64 money, session-scoped DB, Svelte 5
  runes, Paraglide, design tokens and integrity-heavy tests already match `AGENTS.md`. These
  notes are the debt to revisit; they do not change product scope. T1 is the gate; this is
  structure and evidence. Do not start a rewrite of screens or mocks in the middle of M4.

  **Judgement to keep:** trust the Go tests (especially `CheckIntegrity` after writes and the
  two-machine sync harness) more than Playwright as proof that the product is correct. E2E
  green means UI plus the in-memory mock ledger, not UI plus SQLite, goose and age.

  **Ranked for later (highest leverage first):**
  1. **Mock ↔ Go drift.** Playwright always uses `frontend/src/mocks/` (`accounts.ts`,
     `imports.ts`, plus sync/rules/tags), a second domain implementation of a few thousand
     lines. No contract test compares mock answers to the Go services. Highest risk when Go
     validation or importers change. Options when it hurts: thinner fakes, or a few Go-backed
     contract tests; not a full mock rewrite during M4.
  2. **`change_counter` on every mutating path.** `bookkeeping.inTx` is the canonical bump +
     commit. Ledger rename and open-password still `BeginTx` / `BumpChangeCounter` by hand
     (`internal/ledgers/ledgers.go`, `password_ops.go`). Sync "local changed" depends on every
     write bumping once. Later: one helper for ledger-meta writes, and a check that new write
     paths cannot skip the bump (fits T1's project-invariant checks).
  3. **Import pipeline size.** `internal/importers/pipeline.go` concentrates plan, commit,
     categorize and suggestions. Highest-churn, highest-regression file; split only when a
     story already touches it.
  4. **No lint/CI beyond `go vet`, Vitest, `task check` and Playwright.** Recorded as T1;
     start with a small pinned linter set, not every tool in that list at once.
  5. **Oversized screens.** `ImportFlow.svelte` and `Register.svelte` mix fetching, windowing,
     batch UX and dialogs. Extract when an M4 story already edits them; no dedicated
     "split the screens" story until then.
  6. **Wails v3 alpha native surface.** Folder dialogs, window-close interception, OS keyring
     and half-synced cloud files are the untested-in-automation layer (already noted on M3).
     A Wails upgrade stays its own task.

  **Also noted, lower priority:** `internal/db` SQL is exercised from bookkeeping/importer
  tests more than in isolation; card reads (`internal/cards`), writes (`bookkeeping`) and SQL
  (`db/card_*`) are three places to touch; a few screens call `Intl.NumberFormat` instead of
  `formatCount()`; isolated design nits (`#fff` on a tag swatch, `MoneyInput` placeholder
  `"0,00"`). PT-BR product words in Go comments are not a user-facing leak.

  **Out of scope for this note:** changing application behavior, inventing a new milestone,
  or blocking M4-S3 / M4-S5.

- **T3: Review the layout abstractions (noted 27/10/2026; later revision, not a milestone).**
  Layout mistakes of one kind keep reaching the user's screen. Seen so far: the empty state of
  Agendados, Sugestões and Faturas not centered in its white card (found while validating M4 in
  the real window), because each screen has to remember `fp-card center` and defines its own
  `.center` rule (`Accounts.svelte`, `Home.svelte`, `Payees.svelte` and now three more). The
  review should look at why the screens can get this wrong at all, not at fixing the next case:
  - **Shared building blocks:** whether `EmptyState` should carry its own card and centering
    (so a screen cannot place it badly), and which other patterns are repeated per screen with a
    local copy of the same CSS (`.center`, `.block`, `.screen`, headers with an action button,
    list cards, section titles). Prefer one component or design-system class per pattern.
  - **Where the rules live:** which of these belong in the vendored design system
    (`frontend/src/lib/design/`, changed only on purpose and recorded in `technical-decisions.md`)
    and which in app components in `frontend/src/lib/components/`.
  - **A check that catches it:** a visual pass at the common widths for every screen's empty,
    loaded and error states (Playwright screenshots or a layout assertion such as "the empty
    state is horizontally centered in its container"), so a new screen cannot ship the same
    slip. Fits T1 as a gate.
  - **Second case, the register (found 27/10/2026):** with 12 forecasts open the list of real
    entries had zero height, so the entry was missing even at the end of the scroll. The screen
    is as tall as the window and the list took "whatever is left" (`flex: 1; min-height: 0`),
    which is nothing when the blocks above grow. Fixed with a minimum height for the list and a
    maximum for the forecasts, but the pattern is the point: a fixed-height screen with a
    "the rest" child, repeated wherever a list sits under growing content (`Register`, and check
    `Statements`, `Agendados`, the import review). The review should give such screens one shared
    layout rule (a list that always keeps a minimum, blocks above that scroll or collapse) and a
    test that opens the biggest realistic content and asserts the main list is in view.
  - **Out of scope:** redesigning screens, changing behavior, or doing this in the middle of M4;
    fix the reported case when it appears (done for the cases above).

- **T4: Previstos of the register show one month by default (requested 27/10/2026; detailed
  28/10/2026, not started).** Today the register's Previstos section (`Register.svelte`, the
  `upcoming` list) shows every forecast the 12-month horizon generated (12 rows for one monthly
  schedule), open by default only when there are three or fewer. Wanted: the default view covers
  the **next month** only, and the user widens it from the section itself. The horizon of forecast
  generation (12 months, `ScheduleHorizonMonths`) does not change; this is only what the screen
  shows. The collapse toggle and the list's minimum height stay.

  **Decisions (proposed, confirm before starting):**
  - **Period:** "Próximo mês" (default), "3 meses", "6 meses", "Tudo". "Próximo mês" means forecasts
    dated up to `today + 1 month` (a rolling window, not the calendar month, so on the 30th the
    screen is not empty); "N meses" is the same rule with N. Always counted from today, never from
    the last visible forecast. A forecast already past due and still open (late) always shows,
    whatever the period, so nothing overdue hides.
  - **Where the choice lives:** a small `Select` in the section header, next to the count. Kept for
    the session in memory only (a module-level value shared by all registers, like the other view
    choices that are not data), not saved in `localStorage` and not per account; closing the app
    returns to "Próximo mês". The collapse choice (`upcomingChoice`) stays per screen as today.
  - **Count in the title:** "Previstos (3 de 12)" when the period hides some, "Previstos (12)" when
    it shows all, so nothing looks missing. Next to the selector, no extra explanation text.
  - **Default open state:** open when the visible list has three or fewer rows (was: the whole
    list), so the common case (one month of a few schedules) opens by itself.
  - **Filters:** as today the section is hidden while a filter is active (`!filtered`); unchanged.
  - **Other lists:** Agendados "coming" and Home keep their own windows; this story does not touch
    them (if the user wants the same rule there it is a separate request).

  **Acceptance criteria:**
  - [ ] With a monthly schedule over 12 months the register opens showing one forecast (plus any
    overdue) and the title says "3 de 12" style counts correctly.
  - [ ] Choosing 3 months, 6 months or Tudo widens the list at once, without reloading the
    real entries; the count follows.
  - [ ] An overdue open forecast shows under every period.
  - [ ] The choice survives navigating to another account and back during the session and is gone
    after a restart.
  - [ ] Nothing in generation, matching or balances changes (forecasts still never count in
    balances).
  - [ ] Filtering is client-side over the list the screen already loads (no new binding), unless the
    list is large enough to justify a `RegisterService` parameter; decide when starting.
  - [ ] Vitest for the window rule (`lib/` helper with today as a parameter: month-end days, 31 →
    shorter month, overdue, empty), a Playwright spec on mock bindings (default one month, widen,
    count text), PT-BR messages through Paraglide, and the `docs/` rows (this file, the register
    section of `technical-decisions.md` if it describes the list).
  - **Out of scope:** changing `ScheduleHorizonMonths`, per-account memory, Agendados and Home.

- **T5: Schedules adjust for weekends only; drop the holidays feature (decided and done
  27/10/2026).** After validating M4 in the real window the user did not like the holidays feature
  (the Configurações card, the custom holiday list, the Carnival switch). A short survey of GnuCash,
  Actual Budget, Firefly III and ZeroSum showed that they offer only a weekend rule (keep, previous
  weekday, next weekday) and none of them handles holidays (regional, needs yearly upkeep). Decision:
  **option B**, keep the weekend adjustment with its three choices ("manter a data", "ir para o dia
  útil anterior", "ir para o próximo dia útil") counting Saturday and Sunday only, and remove
  everything about holidays. Scope for whoever picks it up:
  - **Core:** `internal/schedule/holidays` becomes a weekend-only business-day check (or the
    package goes and `internal/schedule` keeps the check); `bookkeeping/holidays.go`,
    `bookkeeping/schedules.go` (the calendar passed to occurrence generation and previews),
    `db/holidays.go`. The adjustment names stored in `scheduled_transactions` (`none`, `previous`,
    `next`) do not change, so no schedule needs migrating.
  - **Data:** a new migration drops the holiday tables and settings created by `00014_holidays.sql`
    (never edit an applied migration). Forecasts already generated with a holiday-aware date are
    regenerated by the existing "when the template changes" path; check that a holiday date a user
    had added no longer moves anything and that nothing realized is touched.
  - **Services and bindings:** remove `HolidayService` (`services/holidays.go`, registration in
    `main.go`) and the holiday arguments of `ScheduleService`.
  - **Frontend:** remove `HolidaySettings.svelte` and its place in `Settings.svelte` (the screen goes
    back to Tema, Sincronização, Cópias de segurança), `lib/holidays.ts` and its tests, the mock
    (`mocks/holidays.ts` and the hooks in `accounts.ts`, `schedules.ts`, `services.ts`), the
    `holidays_*` and `holiday_*` messages and the holiday error codes in `errors.ts`; the weekend
    wording of the schedule form's adjustment can stay ("Quando cair em fim de semana ou feriado"
    becomes "...em fim de semana").
  - **Tests and docs:** drop `e2e/holidays.spec.ts` and the holiday cases of the Go and Vitest
    suites; keep a weekend adjustment test in each layer (previous, next, none, a month that starts
    on a weekend, the Carnival and holiday cases gone). Update `project.md`, `technical-decisions.md`
    (the holidays section and a changelog row, the S5 story marked as superseded here) and this file.
  - **Out of scope:** any other schedule behavior; adding holidays back as an optional extra later
    (it can return as an idea if a real need appears).

- **T6: Show which schedule a transaction belongs to (requested 27/10/2026; detailed 28/10/2026,
  not started).** A transaction knows its schedule (`transactions.schedule_id`, set when a schedule
  realizes a forecast, when a suggestion is turned into a schedule and links the old charges, and
  when an import promotes a forecast), and `RegisterService` already returns `scheduleId` on every
  row, but no screen shows it: only the Previstos list uses it, for its actions. So "Criar
  agendamento" from a suggestion says it links the past charges to the schedule and the user cannot
  see that link anywhere. Wanted: a mark on the register row (for example a small "Agendado" badge
  with the schedule's name, like the installment badge) and the same information in the transaction
  details, opening the schedule when clicked. To decide when detailing: the badge text, whether a
  click goes to the schedule in Agendados or opens its edit dialog, whether the register can be
  filtered by schedule, and what shows when the schedule was deleted (the link is removed, the
  transaction stays). Found while validating M4-S8 in the real window.

  **Decisions (proposed, confirm before starting):**
  - **Badge:** on posted rows of the register, a link-style badge `fp-badge fp-badge--accent`
    with a calendar-repeat Lucide icon and the schedule's **name** (truncated with the full name in
    `title`/aria), placed after the description like the installment badge. A row that is both
    scheduled and an installment shows both. Forecast rows in Previstos already have their actions
    and keep them; they do not get the badge (it would repeat what the section says).
  - **Click:** goes to Agendados with that schedule's edit dialog open (route parameter, like the
    plan filter `initialPlanId`), because the badge's question is "what rule created this?". The
    click does not open the transaction details.
  - **Details panel:** a read-only line "Agendamento: <name>" with the same link, in the panel
    header next to the date and status; nothing editable (the link is set by the schedule, not by
    hand).
  - **Name source:** `RegisterService` returns `scheduleName` beside `scheduleId` (one `LEFT JOIN`
    on `scheduled_transactions` in the register and statement queries that already
    `COALESCE(t.schedule_id, 0)`); the frontend never makes a call per row.
  - **Deleted schedule:** the link is already cleared (`schedule_id` goes `NULL`, the transaction
    stays), so the badge simply does not show; no "deleted schedule" placeholder. Confirm in a test
    that deleting a schedule leaves its posted transactions and drops the badge.
  - **Filter by schedule:** yes, small: Agendados rows get a "Ver lançamentos" action that opens
    the register of the schedule's account with `?agendamento=<id>`, shown as a removable chip like
    the plan and payee filters. No filter control inside the register's filter bar for now.
  - **Statements (cards):** the fatura view already has `scheduleId` on rows; it shows the same
    badge so a card charge made by a schedule looks the same everywhere.

  **Acceptance criteria:**
  - [ ] A transaction realized from a schedule, one linked by "Criar agendamento" from a suggestion
    (old charges) and one promoted by an import all show the badge with the schedule's name.
  - [ ] The badge opens Agendados on that schedule's edit dialog; Esc/closing returns to a sane
    state; keyboard operable with an accessible name.
  - [ ] The details panel shows the schedule line and link.
  - [ ] `?agendamento=<id>` filters the register, shows a chip, is cleared with the other filters
    and combines with them.
  - [ ] Deleting a schedule leaves its transactions and removes the badge (Go test for the join and
    the cleared link).
  - [ ] Mock bindings return `scheduleName`; Go test for the new field; Playwright spec for badge,
    click-through and filter; PT-BR messages; `docs/` rows (this file, the register contract in
    `technical-decisions.md`).
  - **Out of scope:** changing a transaction's schedule by hand, unlinking from the badge, a
    schedule history page.

- **T7: Renumbering the installments of a plan leaves their descriptions stale (found 28/10/2026;
  detailed 28/10/2026, not started).** Installment transactions are named "<name> - Parcela n/N" when a plan
  writes them, but a later change to the plan only updates `installment_no` and `count`: taking an
  installment out of a purchase ("Tirar da compra") renumbers the rest by date, and resizing changes
  N, while the description keeps the old text. Seen in the user's ledger: a plan of 2 installments
  whose remaining one is number 2 but is still called "Cadeira - Parcela 3/3". It misleads the
  reader and the next statement (which says "Parcela 2/2") seems not to match what the register
  says; matching itself uses the plan's number and count, so it still works. Wanted: every change
  that renumbers or resizes a plan also rewrites the marker of the descriptions it generated
  ("Parcela n/N"), for the forecast and the posted installments alike, and only when the description
  still has that generated form (a name the user edited is left alone). To decide when detailing:
  what to do with an imported installment whose description is the bank's text (it is kept as the
  bank wrote it), whether "Mudar quantidade ou total" counts, and a Go test per operation (detach,
  resize, group, cancel the rest) plus the mock port.

  **Decisions (proposed, confirm before starting):**
  - **One helper, one rule.** `planWriter.post` builds `"<plan.description> - Parcela n/N"`
    (`internal/bookkeeping/installments.go`). Add the inverse in the same place:
    `refreshInstallmentDescriptions(ctx, tx, plan)` reloads the plan's installments (forecast and
    posted) and, for each, rewrites the description **only if it equals the generated form for the
    number and count it had before the change** (`"<plan.description> - Parcela <old no>/<old
    count>"`); then writes the new form. Any other text (a name the user edited, the bank's own
    text of an imported installment, a description that carries a different base name) is left
    untouched. Because the comparison is against the old values, the helper takes the old
    `(no, count)` pairs captured before the renumbering, not a regex over the new text.
  - **Operations that call it** (each already runs in one DB transaction and bumps
    `change_counter` once, so the rewrite joins that same transaction): `DetachInstallment`
    ("Tirar da compra", renumbers the rest by date), `ResizeInstallmentPlan` ("Mudar quantidade ou
    total": yes, N changes, so it counts), `CancelRemainingInstallments` (the plan's count shrinks
    to what is left), `GroupAsInstallments` (when lines join an existing plan or are numbered by
    date), `EditInstallments` and `AnticipateInstallments` (check each: call the helper only if
    it changes numbers or the count).
  - **Imported installments:** an installment promoted from a statement keeps the bank's text as
    its description (it no longer matches the generated form, so the rule above leaves it alone).
    The badge in the register already shows the plan's `n/N` from the columns, so the marker
    never disagrees with the badge; only the text can differ from the number, and that is the
    bank's wording, kept on purpose.
  - **Payee and base name:** the plan's `description` is the base; if the plan itself is renamed
    elsewhere, that is a different operation (not in scope).
  - **Existing data:** a one-off repair for ledgers already carrying stale descriptions (the user's
    "Cadeira - Parcela 3/3" case) is not a migration; it is fixed by hand with the details panel,
    or by a "Corrigir descrições" action on the plan dialog only if the user asks. Do not add a
    migration that rewrites descriptions.
  - **Matching is unaffected:** it uses `installment_no` and `count`, not the text. A Go test pins
    that matching still works after a rewrite.

  **Acceptance criteria:**
  - [ ] After detaching installment 2 of 3, the former 3 is numbered 2 and its description says
    "Parcela 2/2" (also when it is still a forecast); the detached one leaves the plan and keeps
    its own text (it is no longer a plan installment).
  - [ ] Resizing a plan (count and/or total) rewrites "n/N" of every generated description, for
    forecast and posted installments alike; new installments created by the resize use the new N.
  - [ ] Cancelling the remaining installments and grouping lines into a plan leave every
    description consistent with the plan's numbers.
  - [ ] A description the user edited, and an imported installment with the bank's text, are never
    rewritten; a test per case.
  - [ ] One Go test per operation (detach, resize, group, cancel the rest, edit, anticipate) that
    also runs `CheckIntegrity` and asserts `change_counter` rose by exactly one.
  - [ ] The mock port (`frontend/src/mocks/installments.ts`) applies the same rule, with a
    Vitest case; one Playwright check on "Tirar da compra" showing the register text updated.
  - [ ] `docs/` rows: this file, and the installments section of `technical-decisions.md` (the
    description is generated, rewritten only while it still has the generated form).
  - **Out of scope:** rewriting the bank's text, a data migration, renaming a plan.

- **T8: Update the README (requested 28/10/2026; to be detailed before it starts).** `README.md`
  (25 lines) still describes the project as it was at M1-S1: it only lists dev, build, test, vet
  and check, says "the first build generates the bindings", and points to the dev page
  `#/dev/componentes`. It says nothing about what the app does today (multiple ledgers, import,
  tags, sync, cards and recurrences), the e2e task, the privacy rules or the layout of the repo.
  Wanted: a README that a person opening the repository for the first time can use to understand
  and run the project. Scope for whoever picks it up:
  - **What it is:** a short description and the current feature list, taken from `docs/project.md`
    and the milestones actually done (M1 to M4 built; M5 outline), not from plans.
  - **Run it:** requirements and versions (Go, Node, Task, Wails v3 CLI, Playwright's bundled
    Chromium with `npx playwright install chromium`), and the commands of `AGENTS.md` and the
    `Taskfile.yml` as they are today (`task e2e`, `task design:tokens`, `wails3 build`), checked by
    running them, not copied.
  - **Where things are:** a short map of the repo (`internal/`, `services/`, `frontend/`, `docs/`,
    `testdata/`) and links to `AGENTS.md`, `docs/project.md`, `docs/technical-decisions.md`,
    `docs/backlog.md` and the design system.
  - **Privacy and data:** that real statements and ledger databases never go in the repo, where
    local samples live (`local/`), and that the app keeps its data outside any sync folder.
  - **Language:** English, like the rest of the documentation; the app itself is PT-BR.
  - **To decide when detailing:** whether to add screenshots (they must use synthetic data only),
    a license line (the repository may open later, see Ideas), and a status badge section once T1
    brings a CI.
  - **Keep it current:** the README is not a source of truth; it points to `docs/`. It only needs
    a change when the commands or requirements change.
  - **Out of scope:** application behavior, rewriting `docs/`, a contribution guide.

---

## Ideas (not committed)

- One-time import of history from GnuCash.
- Envelope / zero-based budgets with rollover.
- Multi-currency UI.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).
- A rule or alias action that proposes the other account for recurring transfers between the
  user's own accounts in the import review (follow-up of M2-S10).
- Adjust the opening balance from the import review's balance warning: when the statement balance
  and the account balance differ, offer to set the opening balance so they match (follow-up of
  M2-S14; the dialog and `AccountService.SetOpeningBalance` already exist).
- Evaluate a warning when the user records a transfer (and possibly any entry) dated before the
  opening balance of one of the accounts involved: today nothing is said, and the entry counts only
  from its own date, so it can look inconsistent next to the account's balance. To decide: whether
  it is a blocking error or a dismissible warning, which flows it covers (quick entry, edit, import
  review, batch edit), and whether it offers to move the opening balance earlier (follow-up of
  M2-S14).
- Create accounts without leaving the import: from the target-account picker before the review
  (when no account of the right kind exists, or none fits) and from the own-account transfer picker
  on a review line (M2-S10). To decide: reuse the guided account-creation dialog with the kind
  preselected from the file (bank or card) and, if the source gives one, the external account
  identifier remembered for the new account; where the new account lands in the tree; and how the
  review keeps its state while the dialog is open (follow-up of M2-S4 and M2-S10).

---

## Progress log

| Date | Change | Notes |
|------|--------|-------|
| 20/10/2026 | Backlog created: M1 detailed (11 stories), M2 to M5 outlined. | |
| 20/10/2026 | Multiple ledgers: added M1-S3 (ledgers) and M1-S13 (open password), renumbered M1 stories, adjusted M1-S2 and M3 outline. | |
| 21/10/2026 | Design system adopted: M1-S1 now wires tokens, theme, sidebar, shortcuts and base components; M1-S5 uses the QuickEntry dialog; M1-S7 assigns tag color slots. | |
| 21/10/2026 | `AGENTS.md` created; removed from Ideas. | |
| 21/10/2026 | M1-S1 done except the Linux build check: Wails v3 + Svelte 5 shell, Pomar tokens/theme, sidebar with rail and Ctrl+B, shortcut registry (`?`, Ctrl+1…7), base components, Paraglide, slog to a file, Taskfile. | Components are exercised in a dev-only page at `#/dev/componentes`. |
| 21/10/2026 | M1-S2 done: schema v1 with constraints and triggers, `db.Open`/`Create`/`Inspect`, `bookkeeping.PostTransaction`, `CheckIntegrity`, typed errors (`internal/errs`) mapped to `{code, params}`. | The example error (`InspectLedgerFile` → schema_too_new / not_a_ledger) is shown through the dev page `#/dev/componentes`. Verified by unit tests and by reading the Wails runtime source; not yet exercised in a live Wails window. |
| 21/10/2026 | M1-S3 done: ledger registry (`ledgers.json`, rebuilt by scanning), create/rename/delete with a final `VACUUM INTO` backup, session holder (one open ledger), picker, switch ledger, open ledger name in the sidebar. | Isolation proven by `TestSwitchingLedgersShowsNoDataFromThePreviousOne`. The picker was exercised in a browser against mock bindings (`VITE_MOCK_BINDINGS=1`), not yet in a live Wails window. |
| 21/10/2026 | M1-S4 done: account tree with natural-sign balances, guided creation (kind → suggested type/subtype/place, groups created on demand), opening balance against `Equity` (created on demand), rename/move/hide/placeholder/close/delete with the core's rules, roots fixed, advanced mode. | Core and services covered by Go tests; the screen was exercised in a browser against mock bindings (per-ledger in-memory port of the rules), not in a live Wails window. `Select` is a native `<select>` and `MoneyInput` has no direction toggle yet (see technical-decisions). |
| 21/10/2026 | M1-S5 done: `bookkeeping.PostEntry` (Gastei/Recebi/Transferi as debit To, credit From), `EntryService`, QuickEntry dialog (N, G, R, T, Enter, Ctrl+Enter, Esc with discard prompt), sidebar button and Home buttons, first Playwright test suite. | "Quick entry from an account's register (account prefilled)" is ready (`quickEntry.show({ fromId, toId })`) and gets its button when the register exists in M1-S6. The suite runs against mock bindings in the installed Edge on Windows (`PW_CHANNEL` for others). |
| 21/10/2026 | M1-S6 done: account register screen (`#/contas/<id>`, linked from the account name on Contas) with date, time, description, counterpart, amount in natural sign and running balance, newest first; filters for text, date range and amount range; windowed rendering over `RegisterService.List` pages of 100; edit through the QuickEntry dialog in edit mode; delete with confirmation; empty states. Also closes the S5 leftover: "Novo lançamento" in the register prefills its account. | Single-split-pair lines only (`splitCount == 2` and Gastei/Recebi/Transferi accounts) open the form; others show a disabled edit button until the details panel (M1-S8). Verified against mock bindings with Vitest and Playwright (including 10,000 entries), not in a live Wails window. |
| 21/10/2026 | M1-S7 backend: tag groups/tags CRUD, color slots, exclusivity, entry tags, register category column and tag/uncategorized filters, `TagService`. | No S7 criterion ticked yet: they close with the frontend. The S7 criterion "Register shows the category tag" tracks the register column (S6's note defers it to S7). |
| 21/10/2026 | M1-S7 done (frontend): Tags screen (groups with an exclusive switch, tag tree per group, create/rename/move/hide/color/delete, usage counts, delete in use offers "remover de N lançamentos", refused exclusivity shows `tag_group_conflicts`), `TagChip` and `TagPicker` (tree, accent-insensitive search, create on the fly, exclusive groups replace instead of stacking), Category and "Outras tags" fields in the QuickEntry dialog (edit always sends both fields; Transferi has none), register category column with `Sem categoria` flag, tag filter with descendants and "Só sem categoria", register links with `?tag=<id>` / `?sem-categoria=1` for the Home summary (M1-S12). | The design system vendors CSS only, so `TagChip`/`TagPicker` are own components over `fp-chip*`/`fp-popover`/`fp-option`. Mock bindings mirror `TagService`, entry tags, the descendant filter, exclusivity and the uncategorized rules. Verified with Vitest and Playwright against mocks, not in a live Wails window. The picker creates top-level tags only (subtags come from the Tags screen). |
| 21/10/2026 | M1-S8 done (frontend, on top of the backend of c522cfe): details panel (dialog) opened from a register row (click, Enter or the new "ver detalhes" button) listing every part with account, debit/credit badge, amount, memo, category and other tags, reconcile state and the estimated flag; advanced editor in the same panel (header, add/remove parts, account, debit/credit toggle, amount, memo, category and other tags only on Income/Expenses accounts), live "falta R$ X de débito/crédito para fechar" indicator, "Usar o que falta" per part, save disabled while unbalanced, with fewer than two parts or with an empty account or amount, confirmation before discarding and before changing reconciled parts (retry with `confirmReconciled`); "Dividir este gasto" shortcut prefilled from a simple expense; lines with more than two parts (or not editable with the simple form) open the panel from the edit button, simple lines keep the QuickEntry edit. Mock `TransactionService` with full-replace semantics and the core's error codes; errors translated. | Debit/credit wording appears only in the parts section. The panel has no way to create a transaction from scratch (`TransactionService.Create` is mocked but unused until a later story) and forecast entries are read-only. Reconciled state is only exercised through a mock-only test hook (there is no reconcile screen yet). `TagPicker` now keeps its list open on scrolls that do not move the opener. Verified with Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S10 done (done before M1-S9, whose batch edit needs payees): payee CRUD in `internal/bookkeeping` (names trimmed, inner spaces collapsed and unique ignoring case and accents; rename; delete only when unused, `payee_in_use`; merge A into B re-pointing every transaction in one DB transaction), usage counts, accent-insensitive search/autocomplete, `PayeeService`, optional `payeeId`/`payeeName` (create on the fly, reuse by name) on `EntryInput` and `TransactionInput`, payee on register lines and in the details, register `payeeId` filter. Frontend: `PayeeField` combobox (QuickEntry "Mais detalhes", details editor, register filter), Payees screen (`#/favorecidos`, sidebar item, rename, merge with a confirmation that shows the counts, delete unused / explanation when in use), payee next to the description in the register. | Matching is done in Go (`internal/textfold`), no migration: SQLite folds only ASCII. The register text filter now ignores accents too (candidates filtered in Go, page loaded by id). The Payee field sits under "Mais detalhes" so the Tab order stays quanto, o que, de onde, para onde, quando. A new name is created when the entry is saved, not while typing. Verified with Go tests, Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S9 done: `bookkeeping.BatchUpdate`/`BatchDelete` (all or nothing in one DB transaction, `change_counter` bumped once, ids de-duplicated, up to 50,000 per call) with optional category set/clear on the Income/Expenses splits, tags added/removed, counterpart account (simple two-split transactions only, same kind of account), date, description and payee (reused or created by name); `SummarizeSelection` and `SelectRegister` (all ids and the natural total of a register filter, for "select all filtered" over the windowed list); `BatchService` and `RegisterService.SelectAll`. Frontend: checkbox column, click/ctrl-cmd-click/shift-click range, Space, Shift+arrows, Ctrl+A, Esc and Delete in the register; selection bar (count, live total, select all N, edit, delete, clear) using the design system `fp-batchbar`; batch edit dialog with a preview of the changes and refusals that name the offending rows (with "Tirar da seleção"); batch delete confirmation with count and total. | Refusal policy (documented in `batch.go`): the whole batch is refused and nothing is written, with the error carrying `transaction_ids` (up to 50) and `count`; nothing is silently skipped. Counterpart changes keep the kind of the other account (expense to expense, income to income, real to real) so tags stay valid; tags go on every Income/Expenses split and transfers refuse category and new tags; adding a tag to an exclusive group that already has another tag on the split is refused. Reconciled splits: moving one, or deleting a transaction that has one, needs `confirmReconciled`; edits of text, date, payee and tags never do. The selection total is summed locally when every selected row is loaded, otherwise `BatchService.Summary` answers (sign: the register Amount column, natural for the account); selection is cleared when filters or the account change and after applying. The register grid got minimum column widths. Verified with Go tests (including rollback and 10,000 rows), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S11 done: `bookkeeping.ReconcileStart` / `ReconcileFinish` / `SetCleared`, `ReconcileService` (`Start`, `Finish`, `SetCleared`). Start lists the account's posted, not reconciled splits dated up to the statement date (cleared ones come pre-marked), the reconciled balance so far and the difference with the cleared ones marked; Finish revalidates the marked splits, requires difference zero (`reconcile_difference`, params `difference`, `statement_balance`, `reconciled_balance`, `marked_total`) and sets them to `reconciled` with `reconcile_date` = statement date in one DB transaction (`change_counter` once); unmarked cleared splits stay cleared. `RegisterService` rows carry `reconcileState`/`reconcileDate` and the query a `reconcile` filter (none / cleared / reconciled); `RegisterService.Update` (new `confirmReconciled` on `EntryInput`) and `Delete(id, confirmReconciled)` now refuse reconciled splits with `reconciled_split` unless confirmed (a confirmed change sends the changed split back to not reconciled). Frontend: state column (click or the C key toggles Compensado; a Conciliado line asks before going back), "Conciliar" dialog on asset and liability registers (statement date and balance with a negative checkbox, checklist, live marked total and difference, Concluir only at zero, success toast), state filter, confirmation prompts when editing (QuickEntry) or deleting (single) a reconciled line; mocks mirror the rules and the mock-only `__mockReconcile` hook is gone (specs reconcile through the real dialog). | Sessions are stateless: nothing is stored between Start and Finish, the client keeps the marked split ids and the backend revalidates everything on Finish (a stale or tampered list fails with `reconcile_invalid_split` and writes nothing). Amounts and the statement balance use the account's natural sign (a card's debt is positive), so the same arithmetic serves assets and liabilities. A register line's state aggregates the account's splits in the transaction (all reconciled, all none, otherwise cleared). The cleared toggle on a reconciled line is the only way to un-reconcile, and needs confirmation. Cleared is a mark on the register only; the reconcile dialog does not write marks until Concluir. Verified with Go tests (difference arithmetic for assets and cards, atomic finish, refusal, integrity), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S12 done: `bookkeeping.Home(ctx, q, today)` + `db.ListHomeBalances` / `RawTotalByType` / `RawTotalByTypeBetween` / `TopUncategorizedAccount` and `HomeService.Summary()`: balance per real account (asset/liability, non-placeholder; hidden or closed ones only when they hold a balance) in natural signs with group subtotals, net worth = assets minus liabilities (totals come from SQL over all accounts of the type, independent of what is listed), month-to-date income/expenses/result from the first of the month through `today` (machine-local date, a parameter for tests), posted only, and the overall uncategorized count (S7 query) with the real account holding the most of them. Frontend: Home with net worth card, "Neste mês" card (Recebi / Gastei / Sobrou-Faltou with `fp-delta`), "O que eu tenho" / "O que eu devo" lists linking to each register, "Sem categoria" card, the quick entry buttons, and an empty state pointing to Contas; reloads on `quickEntry.saved`. | The uncategorized link opens the register of the account with the most uncategorized entries (`/contas/<id>?sem-categoria=1`) instead of a new cross-account screen: simplest way to satisfy "link to them"; the card says how many are in that account, so entries in other accounts are reached from their own registers (a cross-account list can be added later on top of `TagService.Uncategorized`). Month to date ignores posted entries dated after today. Verified with Go tests (fixed `today`, forecast excluded, liabilities and net worth, month and leap-year boundaries, visibility rules, empty ledger, integrity), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S13 done: optional ledger open password as an **app lock** (the file is not encrypted; no recovery). Backend: Argon2id hash in `meta.open_password_hash` (PHC string with parameters), `Session.Open(ctx, id, password)` refuses a locked ledger with the single code `ledger_password_invalid` after a 500 ms pause, `SetPassword` / `ChangePassword` / `RemovePassword` (current password required to change or remove, minimum 6 characters, writes bump `change_counter`), `Manager.List` / `LedgerSummary.locked` read through a short-lived read-only open and never stored in the registry. Frontend: key button per ledger in the picker (set dialog, or change / remove for a locked one), lock icon on locked ledgers, unlock dialog (show/hide, Enter, generic error, focus returns to the emptied field), clear lock and no-recovery statements, translated error codes, mocks mirroring the rules. | Verified with Go tests (hash format and parameters, malformed hashes, set/change/remove, wrong and missing passwords, injected delay, ledgers never mixing, registry rebuild keeping the lock state, no plaintext in the database file, snapshot or logs), Vitest and Playwright (bundled Chromium, one worker) against mocks, not in a live Wails window. No attempt counter: the fixed pause is the only back-off. The password dialogs live in the picker; the open ledger has no password menu in the sidebar (switch to the picker first). The only M1 criterion still open is the Linux build check of M1-S1. |
| 21/10/2026 | M1-S14 done (added to M1 on request): theme setting in Configurações (Claro / Escuro / Sistema). Pure helpers `parsePreference` / `resolveTheme` in `lib/theme.ts`, state and `initTheme` in `lib/theme.svelte.ts` (preference kept in `localStorage` like the sidebar form, machine-local, falls back to Sistema; "Sistema" keeps following the OS live), `screens/Settings.svelte` with the design system segmented control. Vitest and `e2e/settings.spec.ts` (bundled Chromium, one worker). Not checked in a live Wails window. |
| 21/10/2026 | M1-S15 done (added to M1 on request): general responsiveness audit with a throwaway script on bundled Chromium (about 50 screens and dialog states at 10 sizes between 360x800 and 1600x800 plus 1024x500, 640x400 and 800x500, light and dark at 640 and 1024, sidebar full and rail). Found and fixed: dialog buttons pushed off-screen on short windows (quick entry save, split editor, new account, batch edit, reconcile) with a sticky action bar in `Dialog.svelte`; sidebar buttons squashed to 20 px on short windows (nav now scrolls) and a full sidebar that never narrowed (now 208 to 236 px, shortcut hints hidden below 900 px); register clipped Saldo and the row actions at the 960 px minimum window (columns now follow the screen width with container queries: drop Hora, Outra conta, then Saldo, whose value moves to the amount tooltip), filter bar rebuilt as a grid, list keeps a 540 px minimum height and the page scrolls instead of squeezing it, full text in tooltips for cut descriptions, payees and counterparts; Início figures spilling out of the card with R$ 1.234.567,89 (flex wrap); Tags tree rows clipped by long tag names, group header wrapping and 380 px grids forcing sideways scroll; Contas toolbar overflowing at 640 px; ledger picker rows overlapping at 360 px; fixed-column dialog forms stacking below 640 px. `e2e/responsive.spec.ts` added. Left on purpose: below about 480 px the content area is under 300 px (the real minimum window is 960x600, so 360 and 480 are stand-ins), where long names in Contas still wrap per word and Tags still scrolls 14 px; a field focused by Tab can sit under the sticky dialog buttons (a `scroll-padding` fix closed the payee popup in e2e, so it was reverted); the register filter bar still takes up to three rows at 960 px. Not checked in a live Wails window. | Playwright runs only on bundled Chromium, one worker. |
| 21/10/2026 | M1-S7 follow-up (requested): fixed "Outras tags" not offering to create a tag in a ledger without custom tag groups (the picker had no group to create in; it now creates a group named "Outras tags" on first use), then merged the separate Category and "Outras tags" fields into **one Tags field** in the quick entry (create and edit), the split editor and batch edit ("Adicionar tags"; "Tirar tags" and "Tirar a categoria" stay separate because the backend treats clearing the category as its own change). `TagPicker` gained `groupHeads`, `fallbackGroupName` and closes after a pick from an exclusive group; `splitTagIds` splits the combined selection back into `categoryTagId` + `otherTagIds`, so no backend or schema change. | One shared behaviour across the app, as asked. Register tag filter keeps its own selector (it filters, it does not edit). Verified with Vitest (154) and Playwright (53, `e2e/tags-edit.spec.ts` new) against mocks, not in a live Wails window. |
| 22/10/2026 | **M2 re-scoped to OFX only and fully detailed (S1 to S9).** Source-specific importers (Nubank CSV, Mercado Pago, Santander) dropped from M2 and reopened only if real files need them; import flow split into pipeline (S3) and screen (S4); suggestions and rule-from-correction merged (S8); installment parsing moved to M4-S3. Anonymized Nubank account and card fixtures added in `testdata/importers/ofx/`; format findings recorded in `technical-decisions.md`. M1-S15 live-window check ticked (confirmed by the user). | Docs only; nothing implemented yet. M1-S1 still lacks the Linux build check. |
| 22/10/2026 | **M2-S1 import foundations done.** New `internal/importers` (`Importer` interface, registry with ordered `List` and `Detect`, `StatementLine`, `StatementInfo`, `Statement`, `NormalizeDescription`, `Fingerprint`, `Fingerprints` with the in-file occurrence index; fingerprint value pinned in a test). Migration `00003_import.sql`: `import_batches`, `import_lines` and `transactions.import_batch_id` (it did not exist yet, added here with `ON DELETE RESTRICT`). `internal/db/imports.go`: insert/list/get/find functions; writes take a `db.Tx` (a `*sql.Tx` only), so nothing is written outside a DB transaction by construction. Integrity check gained `orphan_import_batch` and `orphan_import_line`. | Verified: `go vet ./...` and `go test ./...` pass, including registry, fingerprint, constraints, rollback, integrity corruption cases and migration of a version-2 ledger with data. Not verified: no importer implementation yet (S2), so the registry is only exercised with stubs; no frontend touched. |
| 22/10/2026 | **M2-S2 OFX parser done.** `internal/importers/ofx` (stdlib tolerant scanner, registers `ofx`; `ofxgo` and `x/text` dropped, recorded in technical-decisions). Detect by first bytes with confidence; encodings, SGML/XML, bank and card statements, dates, centavos, verbatim memo, repeated FITIDs kept, vendor blocks ignored, six typed error codes with `tag`/`line`/`value`. `StatementInfo` gained `BankID`, `BranchID`, `AccountType`. | Verified: `go vet ./...` and `go test ./...` pass; table-driven tests on both Nubank samples (22 lines/total 647.40; 43 lines/total -1,483.90, 38 distinct FITIDs, balances, periods, first/last) plus synthetic cases (XML 2.x, cp1252 and latin1 bytes, CRLF, BOM, unclosed tags, no DTSTART, invalid amount/date, FITID repeats, UTF-16, multiple statements). Not verified: real exports from other banks (Mercado Pago, Santander); the importer is registered by import of the package, but nothing imports it yet (S3/S4 wire it in); no frontend. |
| 22/10/2026 | **M2-S3 import pipeline done (Go side).** `importers.Plan` / `Commit` (`internal/importers/pipeline.go`): statuses `new`, `duplicate`, `possible_duplicate`, `transfer_pair`; exact duplicates against the account's `created` import lines, by (`FITID`, date, amount) counted per occurrence in the file, or by fingerprint without a `FITID`; possible duplicates against posted transactions of the account not created by an import into it (same amount, ±3 days, closest first, each claimed once; forecasts ignored), skipped by default; transfer pairs by `FITID` and opposite amount in another account, linkable (the earlier transaction's Income/Expenses split moves to the target account, tags dropped). `Commit` re-plans inside one write transaction (`bookkeeping.WriteImport`, with `PostImported` and `LinkTransfer`), records every line with its outcome, sets `import_batch_id`, remembers the external account ID, and returns the balance check. Migration `00004` (`import_account_refs`, index on `import_lines.external_id`). `services.ImportService` (`Read`, `Plan`, `Commit`, file as bytes; blank import of the `ofx` package) registered in `main.go`. | Verified: `go vet ./...` and `go test ./...` pass; table-driven tests cover sample import and idempotent re-import, occurrence index with and without repeated `FITID`s, the overlapping-period golden test on both samples, possible duplicates (±3/4 days, sign, forecast, force in), transfer pairs (linked and not, and a payment already turned into a transfer), wrong-kind/closed/placeholder/non-real/missing targets, atomic rollback on a failing line, invalid decisions and stale plans; integrity check at the end of every test. Not done: frontend mock bindings and PT-BR messages for the `import_*` codes (moved to S4); not run in the app window. |
| 22/10/2026 | **M2-S4 import flow and review screen done.** Importar screen with tabs Importar / Histórico / Regras (the last two placeholders; the tab lives in `?aba=` so the toast can link to it; the flow stays mounted across tabs). Flow in `ImportFlow.svelte`: drop or native dialog (new `services.FileService.PickStatement`, the dialog itself injected from `main.go` so `services/` has no Wails import; the webview's HTML5 drop gives the bytes, `EnableFileDrop` stays off) → `ImportService.Read` → target account (suggested from the remembered ID, right-kind accounts first, other kinds behind a confirmation) → `Plan` → review (summary with counts per status as filters, in/out totals of what will be created, period, balance check as information, same-file note; table newest first with include checkbox, status badges `Nova` / `Duplicada` / `Possível duplicada` / `Pagamento já importado`, duplicates locked, "Vincular como transferência" on transfer pairs, row selection with total and register keyboard behavior, narrow layout as small cards via a container query) → `Commit` → register filtered to the batch (`RegisterQuery.ImportBatchID`, `?importacao=`), toast with a link to the history. `errors.ts` translates all `import_*`, `importer_*`, `ofx_*` and `file_*` codes (PT-BR messages; params such as tag, line and value shown). Mock bindings: `ImportService` (OFX reader plus the S3 rules, in `mocks/imports.ts`) and `FileService` (reads `window.__mockPickedFile`). Pure helpers in `lib/importing.ts`. Wails bindings are generated, not committed (`frontend/bindings/` is git-ignored): `task check` runs `wails3 generate bindings`. | Verified: `task check`, `task test` (167 Vitest tests, new ones for `importing.ts`, the import errors and the batch register link), `task e2e` (63 Playwright tests on bundled Chromium, 10 new in `import.spec.ts`: account sample, same file again (all duplicates, locked), card sample with the payment linked as a transfer and not linked, possible duplicate forced in, row selection and bulk actions, cancel, native-dialog path, unreadable and broken files with the offending tag and value, no account of the right kind, 960x600 / 640 / 1024 / 1440 without sideways overflow), `go vet ./...`, `go test ./...` (new `files_test.go` and a register-by-batch check), and the screen checked visually in the browser on the mock bindings at 960x600, 1440x800 and 640x800. Not verified: the native file dialog and the real WebView2 drag and drop inside the Wails window (only the mock hook and synthetic drop events), and the screen against the real Go service in a running app. Not done by design: undo and history (S5), payees from the description (S6), rules (S7). |
| 22/10/2026 | **M2-S5 import history and undo done.** Migration `00005_import_undo.sql`: `import_batches.undone_at`, `import_line_links` (moved split and its previous account) and `import_line_link_tags` (its previous tags), written by `importers.Commit` when a line is linked (`ImportWriter.LinkTransfer` now returns the pre-link state). `bookkeeping.PreviewUndo` / `CheckUndo` / `UndoImport` (`internal/bookkeeping/import_undo.go`): one write transaction that deletes the batch's transactions, reverts its transfer links (account and tags back, reconcile state reset), clears the lines' transaction links, marks the batch undone and bumps `change_counter` once, with the integrity check before commit; refusals `import_batch_not_found`, `import_batch_already_undone`, `import_undo_linked_later`, `import_undo_reconciled`, `import_undo_needs_confirmation` (counts edited / categorized / transferred / link_changed), `import_undo_integrity`. Dedup queries, transfer-pair lookup, manual candidates and the same-file note ignore undone batches; new integrity issue `undone_import_transaction`. `ledgers.Session.Snapshot(kind)` (VACUUM INTO into the backups folder, rolling window of 30 per kind). `ImportService.History` / `Batch` / `UndoPreview` / `Undo` (refusals checked, then snapshot, then undo). Frontend: Histórico tab (`ImportHistory.svelte`: list, batch detail with line outcomes and register links) and `ImportUndoDialog.svelte` (what is deleted and reverted, blocked reasons with a link to the later import, changed-entries list with an "Entendi" checkbox, the payees/tags/rules note); mock bindings mirror the rules; `errors.ts` translates the new codes; the import toast opens the new batch. | Verified: `go vet ./...`, `go test -count=1 ./...` (new `internal/importers/undo_test.go`: balances and counter restored, once only, missing batch, re-import after undo, reconciled refusal with no write, warnings and confirmation, link revert with and without a recorded link, later-link refusal, changed and reconciled links; `services/import_history_test.go` with the snapshot file and no snapshot on refusal; `ledgers/snapshot_test.go` rolling window; integrity case), `task check`, `task test` (Vitest 172), `task e2e` (69 Playwright tests, 6 new in `import-history.spec.ts`; the import e2e helpers moved to `e2e/helpers.ts`), and the tab looked at in the browser on mock bindings (list, batch, dialog, undone state at 800x600). Not verified: undo against the real Go service in a running Wails window, and restoring from the snapshot (restore is M3-S7). "Edited" is a field comparison with the line, so when S6/S7 set payees or categories during the import the comparison must account for them. |
| 22/10/2026 | **M2-S6 payees from the raw description done.** Migration `00006_payee_aliases.sql` (`payee_aliases`, `import_lines.assigned_payee_id`). `internal/importers`: `CleanDescription` (data table of regexes, masked document only), `ResolveAlias` (deterministic overlap order), a payee proposal on every `PlannedLine`, `PayeeChoices` / `WithPayees` for `Commit` (variadic option, existing callers unchanged; `Remember` saves an `equals` alias on the cleaned name, or repoints the existing one). `bookkeeping`: `MatchKey`, alias CRUD, `ImportWriter.ResolvePayee` / `RememberAlias`, payee delete/merge now handle aliases and the assigned-payee records; **`planUndo` now compares the transaction's payee with `import_lines.assigned_payee_id`, so a payee given by the import no longer counts as an edit** (the compatibility note from S5; S7 should record rule-assigned categories the same way). Services: `PayeeService.ListAliases` / `CreateAlias` / `UpdateAlias` / `DeleteAlias`, `ImportPlanLine.payee`, `ImportCommitRequest.payees`. Frontend: payee line with origin badge, `PayeeField` to change it and the remember checkbox in the review (`ImportFlow.svelte`, helpers in `importing.ts`); alias list and `PayeeAliasDialog.svelte` in Favorecidos; mock bindings port the cleaning and alias rules (`mocks/payeeCleaning.ts`); `errors.ts` translates the `payee_alias_*` codes. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new: `internal/importers/payees_test.go` with the cleaning table, shuffled alias overlaps, proposals on both Nubank fixtures, commit with and without remember, alias repoint, out-of-range choice, undo preview after payees assigned / changed / removed / merged; `bookkeeping/payee_aliases_test.go`; `services` end-to-end), `task check`, `task test` (Vitest), `task e2e` (73 Playwright tests, 4 new in `payee-aliases.spec.ts`: proposals on both samples, create / reuse / edit / delete an alias from the review and Favorecidos, no remember, empty payee), and the review looked at in the browser on mock bindings (1100x900). Not verified: the cleaning rules against real Nubank exports beyond the two synthetic samples, other banks' wordings, and the flow in a running Wails window. Open: the payee column makes review rows taller (about 3 lines), which is fine for 43 lines but a compact mode may be wanted for long statements. |
| 22/10/2026 | **M2-S7 categorization rules engine and rules screen done.** Migration `00007` (`categorization_rules`, `categorization_rule_tags`, `import_line_tags`; tag/payee/account references without foreign keys so deletions leave rules broken). New pure package `internal/categorize` (`Matches`, `Evaluate`, `Problems`, `MayContinue`). `internal/bookkeeping/rules.go`: rule CRUD with typed `rule_*` errors, `MoveRule` / `DuplicateRule` / `SetRuleEnabled` (priorities kept 1..N), `PreviewRule`, `PreviewApplyRules` / `ApplyRules` (one write transaction), `ImportWriter.PostImported` writes the line's tags on the counterpart split; `planUndo` compares the transaction's tags with `import_line_tags`. `importers.Plan` proposes tags and a rule payee per line, `Commit` takes `WithTags`; `importers.RuleTexts` gives the cleaned name to the rules. `services.RuleService` (List, Create, Update, Duplicate, Delete, SetEnabled, Move, Preview, PreviewApply, ApplyToUncategorized), registered in `main.go`; `ImportPlanLine.rules`, `ImportCommitRequest.tags`, payee source `rule`. Frontend: Regras tab (`Rules.svelte`, `RuleDialog.svelte` with live preview, `RulesApplyDialog.svelte`), tags per line in the review (`ImportFlow.svelte`), helpers `lib/rules.ts` and in `lib/importing.ts`, mock bindings (`mocks/rules.ts`, wired into the mock ledger and imports), `errors.ts` translations for the `rule_*` codes. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `internal/categorize/categorize_test.go`: matching table with case/accent folding, priority and ties, first match, continue, exclusive conflicts with shuffled rules, broken rules, determinism; `bookkeeping/rules_test.go`: validation codes, ordering/duplicate/delete, broken after deleting tag/payee/account, preview, apply with change counter once and integrity; `importers/rules_test.go`: proposals on the Nubank account sample, rule payee, commit with tags and undo not warning until tags change, invalid tags refused with nothing written; `services/rules_test.go`), `task check`, `task test` (Vitest 185), `task e2e` (77 Playwright tests, 4 new in `rules.spec.ts`: create and review proposal with an edit, reorder by buttons and Alt+arrows / disable / duplicate / delete / edit, preview and apply to uncategorized, broken rule after deleting its tag), and the Regras tab and rule dialog looked at in the browser on mock bindings (1024x768). Not verified: the flow against the real Go service in a running Wails window; rules are evaluated at plan time with the proposed payee, so changing a line's payee in the review does not re-run the rules (open point for S8); the counterpart-account action of the original sketch is not built. |
| 22/10/2026 | **M2-S8 history suggestions and rule from correction done.** Migration `00008_import_suggestions.sql` (`import_lines.suggested_tag_id`, `suggestion_source`, `suggestion_confidence`). `internal/categorize/suggest.go`: `Suggester` (rules, then the payee's history, then token similarity of the cleaned name, frequency-weighted), `Tokens`, `SuggestionText`, explicit thresholds; `internal/categorize/synth` (deterministic synthetic history and lines, invented names only). `db.ListCategoryHistory`, `bookkeeping.LoadCategorizer`; `importers.Plan` gives each line a `Suggestion`, `Commit` records it for the payee the line really got, `importers.CategorizeLine`. Services: `ImportPlanLine.suggestion` / `cleanedName`, `ImportService.SuggestLine`. Frontend: high suggestions pre-filled with the badge "Sugerida", low ones offered with "Usar", a payee change re-runs rules and history for the line, the rule offer after a correction ("Criar regra" opens `RuleDialog` with the new `initial` form; "Agora não" stops it for that description), helpers in `lib/importing.ts`, mock port `mocks/suggestions.ts` wired into the mock imports. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `categorize/suggest_test.go`: tokens, source order, payee thresholds 1/2/3 and 80%, ties by recency, case and accent folding, lookalikes low, common tokens, Category group only, cleaned names, determinism; `importers/suggestions_test.go`: source order on the card sample, suggestions recorded with the final payee, accepted suggestions do not make the undo warn, deleting the tag clears them, `CategorizeLine` follows the payee; `services/suggestions_test.go`), benchmarks run by hand (`BenchmarkPlanSuggestions` about 0.27 s for 500 lines over 50 000 transactions, `BenchmarkSuggest500Over50k` about 0.1 s), `task check`, `task test` (Vitest 192, new helper and mock-parity tests), `task e2e` (78 Playwright tests, new `e2e/suggestions.spec.ts`: offer dismissed and not repeated, high pre-filled, low accepted, rule created from the prefilled dialog, payee change re-suggests), and the review and rule dialog looked at in the browser on mock bindings (1100x900). Not verified: suggestion quality on real statements (only synthetic history), and the flow in a running Wails window against the Go service. Open: the offer names one category, so a rule with other tags must be edited in the dialog (the open point about the review not being re-planned after a rule is created from it was closed on 23/10/2026, see the later row). |
| 22/10/2026 | **M2-S9 "To review" list done; with it all nine M2 stories (S1 to S9) are built.** `db.ListToReview` / `ListToReviewIDs` (one row per posted transaction with an uncategorized Income/Expenses part; filters account, import batch, period; recorded suggestion joined from `import_lines`), `bookkeeping.ReviewList` (recorded low suggestion, else live rules and history), `ReviewCount` (now also `UncategorizedCount`, so Início, the list and the register filter agree), `SetCategories` (one write transaction, uncategorized parts only, all-or-none validation). `services.ReviewService` (List, SelectAll, Count, SetCategory, SetCategories), registered in `main.go`; no migration. Frontend: the **A revisar** tab of Importar (`Review.svelte`, helpers `lib/review.ts`, tab count in `lib/review.svelte.ts`), the rule prompt extracted to `RuleOffer.svelte` and shared with `ImportFlow.svelte`, the "Revisar agora" link on the Início card, mock bindings (`mocks/review.ts`, plus `recorded` / `suggestFor` from the import mock). No new error codes (the batch and tag ones already translate). | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `bookkeeping/review_test.go`, `services/review_test.go`), `task check` (0 errors), `task test` (Vitest 199, new `lib/review.test.ts`), `task e2e` (81 on bundled Chromium, new `e2e/review.spec.ts`), and the list and the Início card looked at in the browser on mock bindings (wide and 700 px). Not verified: no live Wails window, no real statements; the list over a very large uncategorized history was not benchmarked (the page query is paged and indexed on the transaction, the live suggestions load the history once per page). **M2 definition of done still needs the user's check with a month of real Nubank statements, locally.** |
| 22/10/2026 | **M2-S10 transfers between my own accounts in the import review done (requested addition).** Migration `00009` (`import_lines.assigned_counterpart_account_id`, `ON DELETE SET NULL`). `bookkeeping.ImportedLine.CounterpartAccountID` / `CheckCounterpart` and six `import_counterpart_*` errors; `importers.CounterpartChoices` / `WithCounterparts` (two-split transfer in the same write transaction, no payee, no tags, no suggestion, recorded on the line); undo compares with the recorded account; `ImportCommitRequest.counterparts` (`{index, accountId}`). Review: "Transferência de/para outra conta" per line, picker "Veio de" / "Foi para" with the transfer form's accounts, payee/tags/remember/suggestion/rule offer hidden and not sent while chosen, summary line; mock bindings, `errors.ts`, PT-BR messages. Synthetic fixture `testdata/importers/ofx/other-bank-account.ofx`. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check`, `task test`, `task e2e` (83 tests) pass; the review line looked at in a browser on mock bindings (960+ wide and 375 wide). The other bank's side is recognized by the existing possible-duplicate rule (no S3 change). Not verified: the Wails app with real statements; the reverse order (other bank imported first) is a documented gap; the rule/alias follow-up is not built. |
| 23/10/2026 | **M2-S11 tags only, one per tree: backend and docs done (requested change).** Migration `00010_tags_only.sql` (`NO TRANSACTION`, foreign keys off around an explicit transaction to rebuild `tags` and `split_tags`; drops `tag_groups`, the group columns and `categorization_rules.category_tag_id`; minimum clean-up of names and same-tree pairs). `bookkeeping`: `checkTagSet` / `tag_same_tree` on every tag write path, `MoveTag` refuses cross-tree conflicts (`tag_move_conflicts`), integrity issue `split_tags_same_tree`, `SetTags` replaces `SetCategories` (`review_no_tags`), `Untagged`/`UntaggedCount`, batch edit without category (`batch_tag_same_tree`), rules as tag lists (`rule_tag_same_tree`), undo count `retagged`; `categorize`: `TagFact{RootID}`, earlier tag of a tree wins, `Suggestion.TagID` over a per-split history (`db.ListTagHistory`); services renamed per *Tags* in `technical-decisions.md`; AGENTS.md domain rules and `project.md` concepts rewritten. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` all pass, including the new tests (one-per-tree refusals on entries, splits, batch, import commit, rules save/apply and review; siblings and cousins; move conflicts; integrity; multi-tag suggestions; migration from a version-9 ledger with groups and conflicting splits, ids and sequence kept, foreign keys back on). Not done here: the frontend (bindings, screens, mocks, i18n, E2E) is stale until the follow-up; `task check`, Vitest and Playwright were not run. Not verified with a real ledger (none in use). |
| 23/10/2026 | **M2-S11 frontend done (requested change); the story is complete.** Bindings regenerated (`task check`); `lib/tags.ts` (`rootId` helpers: `treeConflict`, `addToSelection`, `swapInSelection`, `firstTreeClash`), `tagState.tree`; `TagPicker` rewritten for one tree with the one-tag-per-tree block and hint; Tags screen as one tree (`TagGroupDialog` removed); QuickEntry, details/split editor, batch edit (add/remove tags only), register ("Tags" column, "Só sem tags", `?sem-tags=1`), Início card, review list ("Adicionar tags", `SetTags`/`SetTagsEach`), rules (tags only), import review (single suggested tag, offer with the chosen tags), undo count `retagged`; `lib/errors.ts` and `pt-BR.json` (no "categoria" left; group and exclusive messages removed). Mock bindings rewritten: tree rule like Go (`tag_same_tree`, `tag_move_conflicts`, `batch_tag_same_tree`, `rule_tag_same_tree`, `review_no_tags`), untagged semantics, rules where the earlier tag of a tree wins, suggestions over a multi-tag history counting a transaction once in the totals. Tests: Vitest for the tree helpers, rules, batch, importing, register, splits, errors and the suggester; Playwright specs updated (tags, tags-edit, splits, batch, home, review, rules, suggestions) with new cases: second tag of a tree blocked in the picker, trees combine, a transaction with several tags shows all of them, batch swap by remove plus add, move conflict, review row with several tags. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test`, `task e2e` all pass; looked at the Tags screen, the quick-entry tags field, the review line and the A revisar list in the browser on mock bindings. Not verified: the real app (Wails window) with real bindings; no merge-tags operation exists (not in the service contract). |
| 23/10/2026 | **Mercado Pago sources analysed; M2-S12 and M2-S13 added (requested addition).** Real files from the user (account statement in CSV, XLSX and PDF; credit card invoice in PDF) were inspected locally: Mercado Pago has no OFX, so two source-specific importers were scoped (account statement CSV, card invoice PDF) with acceptance criteria, the integrity-check policy (a broken balance chain or invoice total blocks the import with a typed error), the PDF library spike and the payment-pair test. Format findings recorded in `technical-decisions.md` (*Mercado Pago sources*, with a changelog row); M2 scope paragraph, dependency order and definition of done updated. | Docs only; nothing implemented. Verified: only the formats described, from one account statement and one invoice (no Pix received, bill or card payments, refunds, transfers or amounts of 1,000 or more in the statement; no invoice with international charges or installments checked). The real files stay in `local/samples/` and none of their values are in the repository. |
| 23/10/2026 | **M2-S12 done (Mercado Pago account statement CSV importer).** New `mercadopago` importer with header detection, the three integrity checks (blocking, typed errors naming the line), S6 cleaning entries, synthetic fixture, mock bindings, PT-BR messages and E2E; see the story's *As built*. | Verified: `gofmt`, `go vet`, `go test ./...`, `task check`, `task test` and `task e2e` pass. The parser was also run **locally only** against a real export in `local/samples/` (detected, parsed, all three checks passed; nothing from it was copied anywhere). Not verified: Pix received, refund and card-payment wordings, amounts of 1,000 or more and CRLF in a real file (presumed, covered by synthetic tests only); the app was not run in the real Wails shell. |
| 23/10/2026 | **M2-S13 backend done (Mercado Pago card invoice PDF importer); frontend open.** Spike chose `github.com/ledongthuc/pdf` (recorded with the rejected candidates); new `mercadopago-card` importer (row rebuilding by position, year inference, direction rules, charges as lines or summary-only, four blocking integrity checks, typed errors), `StatementInfo.cardInvoice` in the service, transfer pairs extended to own-money lines without a common `FITID`, S6 card-invoice entries, generated synthetic PDF fixtures; see the story's *As built, backend*. | Verified: `gofmt -l .` empty, `go vet ./...` and `go test -count=1 ./...` pass. The parser was also run **locally only** against the real invoice in `local/samples/` (detected with 95, parsed, every integrity check passed, all movements read and the card digits found; nothing from it was copied anywhere, the throwaway test was deleted). Not verified: invoices with non-zero charges, international purchases, refunds, several cards or a year boundary in a real file (synthetic only); the payment pair against a real bank-side file; frontend, mocks, PT-BR messages and E2E not done (next step); `task check`/`task e2e` not run. |
| 23/10/2026 | **M2-S13 frontend done (Mercado Pago card invoice PDF importer, mocks, E2E); story complete.** PT-BR messages and translators for the six card codes, `*.pdf` in the file picker pattern and drop texts, the invoice summary block and the informative summary-only charges note in the review, mock bindings reading the synthetic invoice with the own-money payment pairing and the ported cleaning rows, and the E2E spec; see *As built, frontend, mocks and E2E*. | Verified: `task check` (0 errors, 0 warnings), `task test` (208 Vitest tests), `task e2e` (94 tests on Playwright's bundled Chromium, 4 new), `gofmt`, `go vet`, `go test`; the review screen with an invoice was looked at once in the browser on the mock bindings. Not verified: the real Wails window with a real PDF and the native file dialog (the filter now includes `*.pdf`); the mock emulates only the summary integrity check and the file-level errors (the Go tests cover all four checks); layouts other than the synthetic invoice. |
| 23/10/2026 | **Rule created from the import review now reaches the other lines of the same review (M2-S8 follow-up).** Root cause: the review kept the plan's per-line proposals and nothing re-ran the rules after `RuleService.Create`, so a new rule only counted from the next `Plan`. Fix: `importers.CategorizeLines` and `ImportService.SuggestLines` (rules and history loaded once; answers per line with the tags, the suggestion and the payee a rule sets); `RuleDialog` `onsaved` in `ImportFlow.svelte` calls `linesToReevaluate` (which lines to send) and `applyReevaluation` (merge) from `lib/importing.ts`. Rules: only lines that will be created as ordinary entries (not duplicates, left out, linked or transfers) and are not the source line; tags still equal to the automatic proposal (none, a history suggestion, an older rule) are replaced by the new proposal (a rule's tag replaces an automatic one of the same tree; tags the user chose never change, and a user choice equal to the proposal counts as automatic); a payee the user did not change takes the payee a rule sets, one the user chose stays (decided per field, so a line with an edited payee but automatic tags still gets the tags); eligibility is checked again when the answer arrives. Feedback: a success toast "Regra aplicada em N outras linhas desta importação" (singular/plural), nothing extra when no other line changed (the "Regra criada" toast stands); the offer stays dismissed for the same description. "A revisar" (`Review.svelte`): its rows' suggestions are computed live from rules and history on every list read, so the dialog's `onsaved` now reloads the list and rows pick up the new rule as a suggestion; the rule tags nothing there by itself. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `services/suggest_lines_test.go`: order and indexes, no rule then rule, tags, suggestion source, rule payee with name, non-matching line, same answer as `SuggestLine`, empty request, no ledger), `task check` (0 errors, 0 warnings), `task test` (Vitest 216: 9 new cases for which lines are sent, precedence, tree replacement, chosen tags kept, payee rule, stale state, no match), `task e2e` (97 Playwright tests, new `rule-reevaluate.spec.ts`: account sample, edited line untouched and count toast, plural count and no repeated offer, no toast without matches). Not verified: the real Wails window against the Go service; the flow was not looked at by eye in the browser pane beyond the E2E run; "A revisar" has no new E2E (reload on `onsaved` only). Open: the rules see the payee a line has when the rule is saved, not the one a rule payee will give it (a payee-condition rule may match only after the payee is applied). |
| 23/10/2026 | **Page no longer scrolls out of the window (layout bug).** Root cause: visually hidden `.fp-sr` elements (`position: absolute`, no positioned ancestor) inside the scrolling `<main>` anchored to the viewport, so a long review (the card invoice) made the whole document scrollable (measured on the mock bindings: `documentElement.scrollHeight` 712 vs `clientHeight` 600 at 960x600, 946 vs 800 at 640x800 at 1.5x; `window.scrollBy` moved the page; no horizontal document overflow reproduced in Chromium). Fix: `html`/`body` are `overflow: hidden` + `overscroll-behavior: none`, `.shell` is `height: 100%` + `overflow: hidden`, `main` is `position: relative` + `overscroll-behavior: contain`. New `e2e/layout.spec.ts` (five window sizes/scale factors 1280x720@1, 1600x900@1.25, 1920x1080@1.5, 960x600@1, 640x800@1.5): no document/body scroll, `<main>` has no horizontal overflow, `window.scrollBy` is a no-op, the review action stays inside the window, on Início, Contas, Favorecidos, Importar (empty, review, Histórico, Regras) and the Register. Verified: the new E2E fails without the fix at the small sizes and passes with it, plus the full suites. **Not verified:** the real Wails WebView2 window and a touchpad (rubber-band/overscroll was only reasoned from the CSS, not exercised). |
| 23/10/2026 | **Tag field: create a tag inside a tree (requested change).** `TagPicker` offers "Criar dentro de uma tag…" (parent step with search and paths, any depth) and typed paths (`Casa > Mercado`, missing segments created), with an explicit swap confirmation when the split already has a tag of the target tree; wording in PT-BR, notice after the swap; `lib/tags.ts` pure helpers; messages `tag_picker_*`. Used everywhere the field allows creating (quick entry and edit, details, batch edit, review list, rule dialog, import review lines). | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test` (new Vitest cases for path parsing, path planning, swap decision), `task e2e` (new `tags-create-inside.spec.ts`: import review line, register edit with swap and Voltar, typed paths, top-level creation, keyboard-only flow; existing specs unchanged); looked at the list and confirmation in the browser on mock bindings. Not verified: the real Wails window with real bindings; the picker on narrow widths beyond the existing layout. |
| 23/10/2026 | M2-S14 added and done (requested addition): set or adjust an account's opening balance from Contas, the register header and a quiet register note; `bookkeeping.SetOpeningBalance`/`GetOpeningBalance` and `AccountService` methods over the creation model; opening balances no longer offered as possible duplicates of statement lines. | Verified: `go test ./...` (lifecycle, signs, refusals, cleared mark, not income/expense, balance on date, import comparison, undo, duplicates), Vitest (`lib/opening.ts`, errors), Playwright on mock bindings (`e2e/opening-balance.spec.ts`), `task check`; dialog looked at in Chromium on mock bindings. Not verified: the real Wails window. |
| 23/10/2026 | M2-S14 extended (requested addition): the opening balance accepts negative values (overdrawn account, card or loan credit) when creating and when adjusting; first built with a signed `MoneyInput` (superseded by the next row). | Verified: `go test ./...` (new negative tests for asset, investment, card, loan; import comparison), `go vet`, `gofmt`, Vitest, `task check` (0 errors, 0 warnings), Playwright on mock bindings (`e2e/opening-balance-negative.spec.ts` plus the whole suite); dialog looked at in Chromium on mock bindings. Not verified: the real Wails window. |
| 23/10/2026 | M2-S14 negative opening balance reworked (user decision): no minus typing; an explicit direction choice ("Com saldo"/"No vermelho", "Devendo"/"Com crédito a meu favor") in both dialogs, `MoneyInput` back to digits-only, `toNatural`/`fromNatural` helpers; service contract and Go tests unchanged. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test`, `task e2e` (rewritten `opening-balance-negative.spec.ts` plus the whole suite); adjust dialog looked at in Chromium on mock bindings. Not verified: the real Wails window; narrow widths beyond the existing layout. |
| 23/10/2026 | M2-S14 negative opening balance made visible (requested UX change): "No vermelho" / "Com crédito a meu favor" show the amount field in the negative tone with a `−R$` prefix and a hidden PT-BR description, the selected option and the preview amounts in the negative color; presentation only, input stays digits-only. | Verified: `gofmt -l .` empty, `go vet`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test` (Vitest, incl. `previewParts`), `task e2e` (new test: tone hook, prefix, description, reset on Com saldo / cleared amount, light and dark, card variant, no console errors), screenshots of create/adjust/card in both themes reviewed. Not verified: a real Wails window. |
| 23/10/2026 | **Import screen: accepted types and a details list (requested UX change):** the Importar drop zone says only `Formatos aceitos: OFX, QFX, CSV e PDF.` and a "Ver detalhes" button opens the list of every supported source (OFX for Nubank and other banks, Mercado Pago account statement CSV, Mercado Pago card invoice PDF) with file types, the account kind each imports and a tip. Both come from `ImportService.Sources()`. Verified: Go tests (registry normalization and order, service lists the three sources), Vitest on the format helpers, Playwright on mock bindings (zone text, details content, Esc and keyboard, focus returns), screenshots in light and dark. Not verified: the real Wails window and the native file dialog filter. |
| 23/10/2026 | **M2 verified by the user; definition of done met.** The user tested the imports with real data locally and reported they work. | Docs only. The user did not say which sources were exercised, so no per-importer claim is recorded. Real files stay in the git-ignored `local/samples/`; no real data entered the repository. Not claimed: the M1-S1 Linux build check (still open) or any flow beyond what the user reported. |
| 23/10/2026 | **M3 (Sync) detailed:** goal, scope, dependency order, shared rules (UI words, machine-local sync state, what "changed" means, decision table, invariants, two-machine test harness), stories S1 to S9 with acceptance criteria and a definition of done. S9 (add from a sync folder) kept from the outline because a second machine needs it; S2 carries a minimal passphrase dialog because sending cannot encrypt without one. Open questions SQ1 to SQ9 added to `project.md`; affected criteria marked *pending SQn*. Sync mechanics refined in `technical-decisions.md` (changelog row). | Docs only; nothing implemented. |
| 24/10/2026 | **M3 simplified (user decision):** sync is two user-triggered actions, Receber and Enviar, over one encrypted file `<ledger_id>.fpl.age` per ledger folder; no session lock (old S4 dropped), no manifest, no automatic sync, no merge. Stories rewritten as S1 settings and status, S2 send with encryption, S3 receive (verification, backup first, schema check), S4 state and the both-changed choice, S5 passphrase, S6 local backups and restore, S7 add from a sync folder, S8 ask on close (added by the user); order S1 → S2 → S3 → S4 → S5 → S7 → S8, S6 independent. Shared rules rewritten (decision table with edge states, per-machine state in `ledgers.json`, invariants, two-machine harness); definition of done updated. Open questions SQ1 to SQ9 resolved in `project.md`; `technical-decisions.md` *Sync* and *Backups* rewritten (changelog row). | Docs only; nothing implemented. |
| 24/10/2026 | **M3-S1 sync settings per ledger and status done.** `ledgers.Entry` gains the optional `sync` block (`folder`, `askOnClose`, `syncedRemoteHash`, `syncedChangeCounter`, `lastSyncAt`) with `Manager.SyncOf` / `SetSync` / `UpdateSync` / `SyncFolders` and `Session.ChangeCounter`; a registry without the block loads unchanged and rename keeps it. New `internal/sync` (no Wails imports): `FileName`, `Syncer.ValidateFolder` (unavailable, inside the data folder or containing it, used by another ledger with `ledger_name`, another ledger's file, several ledgers' files, not writable by probe file), `Configure` (a new folder starts with no sync history, the same folder keeps it), `Disable` (never touches the folder), `SetAskOnClose`, and `Status` (streams the folder file through SHA-256, decrypts nothing; every row of the state table; files not named `<uuid>.fpl.age` are ignored). `services.SyncService` (`Settings`, `Configure`, `Disable`, `SetAskOnClose`, `Status`) registered in `main.go`; `FileService.PickFolder` with the dialog injected like `PickStatement`. Screen `#/sincronizacao` (a route outside the sidebar list, so Ctrl+1..8 are unchanged) and the `SyncChip` under the ledger name in the sidebar (text in the full form, icon with the text as its name in the rail), refreshed on open, after sync actions, after account refreshes, on window focus and on route change. PT-BR messages and `errors.ts` translations for the seven `sync_*` folder codes (the other codes come with their stories). Mock `frontend/src/mocks/sync.ts` (folder names pick the outcome; `window.__mockSync.set` and `window.__mockPickedFolder` are the test hooks). | Verified: `go vet`, `go test ./...` (new: `internal/sync` table tests for every folder refusal and every state row, two machines with independent state, registry round trip; `services` test), `task check` (0 errors), Vitest (269, with the chip helper and the date-time formatter), Playwright on bundled Chromium (131, 13 new in `sync.spec.ts`). **Not verified:** the app in a real Wails window (native folder dialog, the window `focus` event) and a real cloud folder; the not-writable Go test is skipped on Windows (directory permission bits are not enforced there), so that branch was exercised on no platform in this run; the status is not yet refreshed by writes that do not refresh the accounts. |
| 24/10/2026 | **M3-S2 send (Enviar) with encryption done.** `filippo.io/age` v1.3.2 added (scrypt recipient and identity only). `Session.SnapshotToTmp` (`VACUUM INTO` with the ledger open, the snapshot's own `change_counter` read from the copy), `Manager.TmpDir` / `CleanTmp` (called at start-up in `main.go`). `sync.Syncer.Send`: refuses before writing (`sync_not_configured`, `sync_folder_unavailable`, `sync_folder_other_ledger`, `sync_remote_changed`, `sync_both_changed`, `sync_remote_missing` unless confirmed); `in_sync` writes nothing; a later send checks the passphrase against the folder file's header (`sync_passphrase_wrong`), a first send or a re-creation checks 8 to 256 characters; encrypts streaming to `<file>.<random>.partial` while hashing the ciphertext, flushes, re-checks the folder file right before the rename, renames, then stores hash, snapshot counter and time. Failure removes the `.partial` and the plaintext snapshot; `.partial` files older than an hour are cleaned by the next send. New typed errors (`sync_remote_changed`, `sync_both_changed`, `sync_remote_missing`, `sync_passphrase_*`, `sync_remote_corrupt`, `sync_replace_failed`) with PT-BR messages and `errors.ts` entries. `SyncService.Send(passphrase, confirmMissing)`; sync screen "Enviar" button and `SyncSendDialog` (typed twice with the loss statement for a first send or a re-creation, once otherwise; the field is emptied after the call). Mock `Send` mirrors the refusals. | Verified: `go vet`, `go test ./...` (new `send_test.go` on two machines with a copy-based cloud: first, second and unchanged send, send refused after the other machine sent, folder file changed between check and rename, interrupted send, old and young `.partial`, folder removed mid-send, wrong passphrase, write after the snapshot, missing file with and without confirmation, passphrase limits counted in characters, passphrase absent from the log, `ledgers.json` and the folder; every write test ends with the integrity check, a scan for the SQLite header and an empty `tmp/`), `task check`, Vitest (269), Playwright (137, 6 new). **Not verified:** the app in a real Wails window; real scrypt cost in the UI (tests lower the work factor, the service test uses the default one); a crash between the rename and the stored state (the next status would show a different folder file until a receive or the both-changed choice resolves it, which is S3/S4 territory); Wails may log call arguments at debug level, which was not checked for the passphrase. |
| 24/10/2026 | **M3-S3 receive (Receber), verified, backup first, done.** `sync.Syncer.Receive`: refuses (`sync_not_configured`, `sync_folder_unavailable`, `sync_folder_other_ledger`, `sync_remote_missing`, `sync_local_changes`, `sync_both_changed`), `in_sync` does nothing. The folder file is copied to `<dataDir>/tmp/` while hashing it, decrypted there (header that does not parse, failed payload authentication or unexpected end → `sync_remote_incomplete`; no matching passphrase → `sync_passphrase_wrong`), inspected (`sync_schema_too_new` with `found`/`supported`, `sync_remote_corrupt` for a file that is not a ledger or fails the integrity check with `count`, `sync_ledger_mismatch`), migrated on the copy and integrity-checked; only then `Session.Snapshot("before-pull")` and the new `Session.ReplaceCurrent` (old file set aside in `tmp/`, stale `-wal`/`-shm` removed, verified copy renamed in, reopened without the open password, everything put back on failure → `sync_replace_failed`); the stored hash, the received counter and the time are written last. The result says whether the received ledger's open password hash differs. `SyncService.Receive`; "Receber" on the sync screen with the same passphrase dialog (typed once), "Tentar de novo" after `sync_remote_incomplete`, the toast and the open-password notice. Instead of a Wails event `ledger.replaced` (services have no Wails import and the frontend already receives the result), the frontend calls `ledgerState.reload()`, which resets the account and tag stores, re-reads the open ledger and bumps `generation`, remounting the screens. | Verified: `go vet`, `go test ./...` (new `receive_test.go` on two machines: replace with same tables and counter and the `before-pull` backup, nothing to receive, every refusal, six damaged variants (zero bytes, cut in the header, header only, cut in the payload, last bytes missing, one flipped byte) each leaving the stored state and the local ledger untouched until the full file arrives, wrong passphrase, schema newer than the app, another ledger's file under this name, an age file that is not SQLite, an integrity failure, a failure at each of the two renames, a stale `-wal`/`-shm`, a clock two days behind, the open-password notice; every write test ends with the integrity check, the SQLite-header scan and an empty `tmp/`), `task check`, Playwright on bundled Chromium (5 new). **Not verified:** the app in a real Wails window; the migration of an **older** schema on the received copy has no Go test of its own (the fixture helper for older schemas is test-only inside `internal/db`; `Receive` calls the same `db.Open` migration that `internal/db` tests cover); the integrity-failure test skips itself if the broken ledger cannot be built. |
| 24/10/2026 | **M3-S4 state and the both-changed choice done.** `sync.Syncer.Choice` (folder file modified time, local change count, never-synced flag and the folder file hash it was computed from; `sync_remote_changed_again` outside `both_changed`), `KeepMine` and `UseFolder`, both taking that hash. `Manager.StoreBackup` (temp name then rename, 30 per kind, now with an extension so `.fpl.age` backups prune like `.db` ones) writes the folder file byte for byte as `<stamp>-discarded-remote.fpl.age` without decrypting it; the normal send then runs with `sendOpts.replaceHash` (allowed in `both_changed`, re-hashes right before the rename and refuses with `sync_remote_changed_again`; the copy is removed again if the send fails). A folder file that does not open at all (`sync_remote_corrupt`) can be replaced, and the passphrase typed becomes its new one; a file that opens but with another passphrase is refused. `UseFolder` is the S3 receive with snapshot kind `discarded-local` and the same hash check. `SyncService.Choice` / `KeepMine` / `UseFolder`. Screen `#/sincronizacao/escolher` (a second hidden route of the sync item), reached from "Enviar" and "Receber" in `both_changed`; two confirmations naming what is set aside and where it is kept, a passphrase field, "Cancelar" always available, and on `sync_remote_changed_again` the screen reads the folder again. `Router.go` now updates the path immediately so a screen can leave before a reload remounts the others (without that, a remounted choice screen asked for a choice that no longer existed and an effect loop appeared in Playwright). | Verified: `go vet`, `go test ./...` (new `choice_test.go` on two machines: the information, keep mine with the byte-identical `discarded-remote` file and B then seeing `remote_changed`, use the folder's with the `discarded-local` backup holding B's previous data, the file changing between screen and choice refusing both, never synced here with this ledger's file for both choices, a garbage folder file kept as a backup and replaced by "Manter a minha", wrong passphrase, an incomplete file leaving both sides untouched; each ends with the integrity, SQLite-header and empty-`tmp/` checks), `task check`, Playwright (6 new). **Not verified:** the app in a real Wails window; the narrow-window layout of the choice screen beyond the CSS grid wrapping. |
| 24/10/2026 | **M3-S5 passphrase (remember, change, loss warning) done.** `zalando/go-keyring` v0.2.8 is now a direct dependency; `config.Keyring` (service `FinancePlus`, account `sync:<ledger_id>`: `Remember`, `Recall`, `Forget`, `Available`) is the only place a passphrase is kept, behind a small `sync.Vault` interface so each test machine has its own vault. `Send` and `Receive` take `remember`; an empty passphrase means the remembered one (`sync_passphrase_required` when there is none); the entry is written only after the folder file was written and recorded (send) or decrypted and swapped in (receive), and an existing entry follows a typed passphrase that worked (so a passphrase changed on the other computer is replaced after a successful receive; a failed receive keeps it). A vault that refuses after a completed step is logged without the passphrase and never undoes the step. `Syncer.ChangePassphrase`: current checked against the folder file (or remembered), new one 8 to 256 characters, then a forced send with the new one in the same call; allowed in `in_sync` and `local_changes`, refused with that state's code otherwise (`not_sent` and `remote_missing` have no file to change). `Disable` and deleting a livro (`LedgerService.Delete`) clear the entry. `SyncService.Passphrase`, `Forget`, `ChangePassphrase`. UI: "Lembrar neste computador" (off by default, disabled with the no-vault text), "A frase-senha pode ter sido trocada no outro computador. Digite a frase-senha atual." when the remembered one fails, a Frase-senha card on the sync screen with the loss statement, "Trocar a frase-senha…" and "Esquecer neste computador"; the choice screen also uses the remembered one when the field is left empty. Send and receive go straight through when a frase-senha is remembered and open the dialog only when it is missing or refused. | Verified: `go vet`, `go test ./...` (new `passphrase_test.go`: stored only after success, required when nothing is remembered, forget and disable clear it, two ledgers never share an entry, unavailable vault, change on A then B with the old remembered one gets `sync_passphrase_wrong` and keeps its entry and then receives and replaces it, wrong current or bad new passphrase, change allowed with local changes and refused in `remote_changed`, `both_changed` and when nothing was sent, passphrase absent from the log, `ledgers.json`, the database and the folder; `config/keyring_test.go` with `keyring.MockInit()` and `MockInitWithError`), `task check`, Playwright (9 new). **Not verified:** the real OS vault (Windows Credential Manager) in the app: the tests use the go-keyring mock and an in-memory vault; `LedgerService.Delete` calls the real vault in `services` tests (a missing entry is not an error, so this is harmless but untested against a refusing vault); the app in a real Wails window. |
| 24/10/2026 | **M3-S6 local backups and restore done.** Backup kinds `before-undo`, `before-pull`, `discarded-local`, `discarded-remote` (`.fpl.age`), `before-restore` and `before-migration`, each with its own window of 30; pruning now counts a kind's `.db` and `.fpl.age` files together and never touches other kinds or a deleted ledger's final backup. `Manager.backupBeforeMigration`: when `db.Inspect` shows a schema older than the app, `db.BackupFile` (`VACUUM INTO` through a read-only connection, nothing migrated or written to the source) writes the copy before `db.Open` migrates; if the copy cannot be written the ledger is not migrated. `Manager.ListBackups` (newest first, kind, time from the name, size; for a `.db`, schema version, transaction count and latest date through read-only reads; an unreadable file is listed with `Readable` false; unknown kinds and stray files are not listed) and `Manager.BackupPath` (a bare file name of a known kind only). `sync.Syncer.Restore`: copies a `.db` backup (or decrypts a `.fpl.age` one with the passphrase, empty = remembered) into `<dataDir>/tmp/`, refuses another ledger's file (`backup_other_ledger`), a newer schema (`schema_too_new`), a non-ledger (`not_a_ledger`) and anything unreadable (`backup_unreadable`), migrates and integrity-checks the copy, sets `change_counter` to the previous local value plus one, writes `before-restore`, then `Session.ReplaceCurrent` as in S3; the backup file is never changed. `BackupService.List` / `Restore`. Configurações gets the "Cópias de segurança deste livro" card with the PT-BR labels and a restore confirmation naming the date and saying the current state is kept first. `db.MigrateUpTo` moved from a test-only file to `internal/db/oldschema.go` so other packages can build older-schema ledgers; this also allowed the missing S3 test of an older schema in the folder (migrated on the copy). | Verified: `go vet`, `go test ./...` (new `restore_test.go`: list contents and order, unreadable and unknown files, windows per kind independent with mixed extensions pruned together, `before-migration` only for an older schema, restore round trip with counter plus one and the backup file unchanged, `local_changes` after a restore and `both_changed` when the folder changed, restoring a kept folder file with the right, a wrong and no passphrase, every refusal and path trick, failure at each rename putting the file back), `task check`, Vitest (270), Playwright (5 new in `backups.spec.ts`). **Not verified:** the app in a real Wails window; the list for a ledger with thousands of backups is not exercised (at most 30 per kind by construction); the transaction count in the list reads each `.db` backup on every refresh. |
| 24/10/2026 | **M3-S7 add an existing ledger from a sync folder done.** `sync.AddFromFolder` (works with no ledger open): the folder must hold exactly one `<uuid>.fpl.age` (none: `sync_remote_missing`; several: `sync_folder_several_ledgers`; a conflicted copy or other names are ignored) and pass the S1 folder rules (`validateFolder`, shared with `ValidateFolder`, now without the "another ledger's file" rule); a UUID already registered is refused first, before any passphrase, with `sync_ledger_already_here` carrying `ledger_name` and `ledger_id`; then copy while hashing, decrypt and verify in `<dataDir>/tmp/` (the `ledger_id` inside must equal the file name's), `Manager.AddLedger` moves the file to `ledgers/<ledger_id>.db` with the same id, gives a clashing name " (2)", " (3)" (also inside the file) and writes the registry entry with the sync block (folder, hash, received counter, ask-on-close on), so the state is `in_sync`; the passphrase is remembered only after the add worked. Nothing is left behind on failure. `SyncService.AddFromFolder` and `VaultAvailable`. The picker gets "Adicionar de uma pasta de sincronização" (also on the empty picker): folder dialog, a probe call with an empty passphrase that runs the folder and already-here checks, then the passphrase dialog with "Lembrar neste computador", then the new livro is opened through the picker's own open flow (so a livro with an open password asks for it). "Já está aqui" offers "Abrir o livro". | Verified: `go vet`, `go test ./...` (new `add_test.go`: A creates and sends, B adds with the same id and data, `in_sync`, remembered passphrase used, B changes and sends and A receives; adding twice refused with name and id; wrong passphrase, truncated file, newer schema, file name and inner id differ, a file that is not a ledger, several files, no file, folder rules, a folder another ledger here uses; each refusal checks no ledger file, no registry entry and an empty `tmp/`; name clash "Ana (2)" and "Ana (3)" including the name inside the file), `task check`, Playwright (8 new in `sync-add.spec.ts`). **Not verified:** the app in a real Wails window; adding a livro that has an open password (the picker's existing unlock flow is reused, covered by its own tests but not through this path); a crash between the file move and the registry write (the next start would see a ledger file the registry rebuild scan registers by its own name, without a sync block). |
| 24/10/2026 | **M3-S8 ask on close done.** `sync.ShouldAskOnClose` (pure; ask only when sync is on, "Perguntar ao fechar" is on and the counter differs from the synced one or the livro was never sent from here; a folder problem does not suppress it) and `Syncer.AskOnClose` / `SyncService.ShouldAskOnClose`. `closeGuard` store plus `CloseGuardDialog` ("Enviar", "Fechar sem enviar", "Cancelar"; the passphrase fields only when it is not remembered or the file must be created; in `both_changed` "Enviar" goes to the choice screen and the close is cancelled; a failed send keeps the window open and the second button becomes "Fechar mesmo assim"). Guarded: switching livro from the sidebar and quitting. Quit: `main.go` registers a `WindowClosing` hook on the window that cancels the close and emits `financeplus:closing`; the frontend runs the guard and calls the new `AppService.Quit` (injected from the shell); asking to close a second time within 3 s closes the window anyway, so a frontend that does not answer can never trap the user. Opening a synced livro only shows its state. | Verified: `go vet`, `go test ./...` (decision table, `AskOnClose` against a real ledger including missing folder and sync off, and the A/B close-with-send cycle ending `in_sync` on both), `task check`, Playwright (7 new in `sync-close.spec.ts`; the quit is simulated through the mock close event). **Not verified:** the Wails window-close hook itself (`RegisterHook` + `Cancel` on `WindowClosing`, read from the Wails source for Windows but never run) and the Wails event reaching the frontend: this is the first thing to test by hand. Closing from the taskbar or the OS shutting down may bypass it. |
| 24/10/2026 | **M3 stories S1 to S8 are built; the milestone is not met yet.** The definition of done asks the user to move a real livro between two computers in the real Wails window, which has not happened. First things to check by hand: the native folder dialog, the window-close interception (S8), the OS password vault (S5), a real cloud folder with a file that arrives half-synced, and the restore of a backup. | Automated coverage only: Go two-machine tests, Vitest and Playwright on mock bindings. |
| 24/10/2026 | **Bringing back a deleted livro from its sync folder (fix after M3).** `sync_folder_other_ledger` now carries `ledger_id` and `registered_here`; when the folder's livro is not on this computer (for example one that was deleted), choosing that folder on the sync screen offers "Trazer o livro", which runs the S7 add flow for that folder (the livro is copied, stays tied to the folder, and appears in the livro list; the open livro does not change). Adding it through the picker's "Adicionar de uma pasta de sincronização" already worked and now has a Go test for the delete-then-add round trip. | Verified: Go (`add_test.go`, two new tests), `task check`, Playwright (`sync-add.spec.ts`, 1 new). Not verified in the real window. |
| 24/10/2026 | **M3 checked by the user across two computers (partial).** The user ran the app on a second computer (Linux) and reported that syncing worked correctly in both directions (Enviar on one, Receber on the other). The user did not list which other flows were exercised, so this does not say that the both-changed choice, restoring a backup, ask-on-close (including the window-close interception), the OS password vault on either system or a half-synced file were checked in the real windows. The M3 definition of done stays open until those are. The run also implies the app builds and starts on Linux, which was the open M1-S1 criterion; it was not recorded here as closed because the user did not say how it was built. | Reported by the user, 24/10/2026. |
| 24/10/2026 | **M3 manual checks by the user, second pass (Windows and Linux, real windows).** Reported working: the "Mudou nos dois lados" choice; restoring a backup (including keeping the replaced state as a copy); ask-on-close, including the window-close button; remembering the frase-senha in the OS vault, on both computers (the general flows only). | Reported by the user, 24/10/2026. **Still open:** the detailed vault checks (forgetting it, the frase-senha changed on the other computer, a computer without a vault, restoring a folder backup with its frase-senha) which the user will run later, and a file that arrives half-synced from a real cloud folder. The M3 definition of done stays open until those are reported. |
| 24/10/2026 | **M4 detailed (S1 to S8) with acceptance criteria.** User decision: each installment is its own transaction in the fatura it is billed in. Builder's calls recorded in the story text (closing-day rule, 12-month forecast horizon, matching windows and tolerance, Carnival setting, `statement_id` dropped in favor of date-derived membership). | Docs only; nothing built or verified. |
| 24/10/2026 | **M4-S3 and M4-S7 updated for anticipated installments (user decision):** installments stay one transaction each, at full value on the anticipation date; the discount is a separate credit linked to the plan; imports match installments by marker without a date window and propose the discount per plan. Fixture `nubank-card-anticipation.ofx` added earlier. | Docs only; nothing built or verified. |
| 24/10/2026 | **M4-S4 recurrence engine done.** `internal/schedule`: typed `Rule` (day part any / list / every N days / weekdays / nth weekdays; month part all / list / every N months), validation with `rule_invalid` (field) and `rule_unsupported_combination`, `Between(after, through)` and `Next(after)` over `YYYY-MM-DD` strings, end condition (`Start`, `Until`, `Count`), anchors for the interval parts, JSON with unknown fields refused, and the textual `dia mês` form with round-trip. The finances-core catalog is ported case by case (including the cases that were `todo` there, values checked by hand) plus leap day, `-1`, five-Friday months, anchors in the future and end after N across a year change. | Go tests only (`go test ./internal/schedule`); no schema or UI in this story. |
| 24/10/2026 | **T1 recorded:** a technical task to strengthen the validation pipeline (static analysis, complexity, security, project-invariant checks, one `task verify`). Not detailed or started. | Docs only. |
| 24/10/2026 | **M4-S1 card settings and statements done (not yet checked in the real window).** Migration `00011` (`card_statements`: only the dates an invoice stated), `internal/cards` (pure cycle math: closing day clamped to the month, a purchase on the closing day stays in that statement, due date = first due day after the closing, stated dates win and shift the neighbors; `StatementsOverview`, `OpenStatement`, `StatementRows`), card days in account create/edit (`bookkeeping.SetCardSettings`, `NewAccount.ClosingDay/DueDay`), `CardService` (`Statements`, `StatementRows`), Home line with the open fatura, the Faturas screen with a dialog to set the days, and `importers.Commit` recording the closing and due dates of an imported card invoice. Totals count only card splits whose transaction has an Income/Expenses split, so payments never count; forecasts are kept apart. Cycle rules checked against the Mercado Pago invoice fixtures (periods and due dates); the Nubank OFX has no closing date to check. | Go tests (cycle table, derived membership, totals, forecast apart, stated dates, services end to end, Home line, invoice import), Vitest for the mock cycle port, Playwright on mock bindings (`cards.spec.ts`). Not checked: the real Wails window, and forecast rows (no producer until M4-S3/S6). |
| 24/10/2026 | **M4-S2 statement payment done (not yet checked in the real window).** Migration `00012` (`card_statement_payments`: one row per linked transfer, `transaction_id` unique, `ON DELETE CASCADE` from the transaction), `bookkeeping.PayStatement` (a transfer from an asset account to the card plus the link, one DB transaction, one `change_counter` bump), `LinkStatementPayment` / `UnlinkStatementPayment`, `cards` (`Paid`, `PaidCount`, `Remaining`, `PaymentState` partial or paid, `StatementPayments`, `SuggestedPayments` from the closing date to 45 days after the due date), `CardService` (`Pay`, `LinkPayment`, `UnlinkPayment`, `StatementPayments`, `SuggestedPayments`), the Pagar fatura dialog (default amount the remaining total, default date the due date or today when past, last account remembered per card in `localStorage`), paid and partial badges with what is left or the credit, the linked payments with Desvincular and the suggestions with Vincular. | Go tests (full, partial, over, two payments, link, unlink, delete of a linked transfer, refusals, invariants, services), Playwright on mock bindings. Not checked: the real Wails window. |
| 26/10/2026 | **T2 recorded:** code quality notes from a general evaluation (mock ↔ Go drift, `change_counter` helpers, import pipeline size, T1 gates, oversized screens, Wails native surface). Not started; must not block M4. | Docs only. |
| 25/10/2026 | **M4-S3 installments done (not yet checked in the real window).** Migration `00013` (`installment_plans`, `installment_plan_tags`, `transactions.installment_plan_id` and `installment_no`), `internal/installment` (one marker parser: "Parcela 3/10", "3 de 10", "PARC 03/10"), `cards.InstallmentDates` (one installment per statement, clamped, moved into its statement), `bookkeeping` (`CreateInstallmentPlan`, `PreviewInstallments`, `AnticipateInstallments`, `CancelRemainingInstallments`, `ResizeInstallmentPlan`, `EditInstallments`, `GroupAsInstallments`, `DetachInstallment`; changing the card's days moves the forecast dates), `InstallmentService`, register lines with the "3 de 10" badge, the `?compra=` filter, `RegisterService.Upcoming` (forecast rows apart), the Parcelar fields in the quick entry with the preview table, the plan dialog (anticipate with the discount as its own line, edit the next ones, resize, cancel, take one out), grouping from the register selection and the plan section in the transaction details. Anticipation keeps each installment at its full value on the anticipation date and records the discount as a credit against Expenses linked to the plan, as the Nubank file shows it. | Go tests (cycle dates, split with remainder, create, refusals, preview, anticipate, cancel, resize, edit, group with and without markers, detach, card days, integrity after each), services end to end, marker table and the fixtures, Vitest for the mock arithmetic, Playwright on mock bindings (`installments.spec.ts`, 7 tests). Not checked: the real Wails window. Deliberate gaps: the plan dialog edits amounts only (tags and payee are in the core but not in the dialog); the "3 de 10" list in the details opens the other installment in place. |
| 25/10/2026 | **M4-S5 holidays and business days done (not yet checked in the real window).** `internal/schedule/holidays` (Easter by the Meeus/Jones/Butcher algorithm, the national holidays of any year, Consciência Negra from 2024, Carnival Monday and Tuesday as optional days, `Calendar` with the user's holidays yearly or one-off, `IsBusinessDay`, `Adjust` with none, previous or next across weekends, holidays and the year change); migration `00014` (`holidays`), `bookkeeping` (`CreateHoliday` refusing duplicates, `DeleteHoliday`, the Carnival setting in `meta`, `HolidayCalendar`), `HolidayService` and the Feriados block in Configurações (year browser, Carnival switch, add and remove). | Go tests (Easter 2020 to 2035, each holiday, Carnival both ways, chains, user holidays, services), Vitest for the mock port, Playwright on mock bindings (`holidays.spec.ts`). Not checked: the real Wails window. |
| 25/10/2026 | **M4-S6 scheduled transactions done (not yet checked in the real window).** Migration `00015` (`scheduled_transactions` with its tags, `scheduled_skips`, `transactions.schedule_id` and `schedule_nominal`), `bookkeeping` (`CreateSchedule`, `UpdateSchedule` with scope next or all, `SetSchedulePaused`, `DeleteSchedule`, `TopUpSchedules`, `RealizeForecast`, `UpdateOccurrence`, `SkipOccurrence`, `DeleteOccurrence`, `ScheduleEstimate`, `PreviewOccurrences`, `DueForecasts`), `ScheduleService`, the Agendados screen (next 30 days with overdue marked, the list with the rule in words, the guided form with the six-date preview, the four actions on a forecast also in the register's Previstos block and in the faturas) and the Home card. Occurrences are generated for 12 months from today, never into the past, once per (schedule, nominal date); the date lands on a business day by the adjust mode while the nominal date stays. The ledger tops the schedules up when it opens (it writes only when something is due). | Go tests (generation, adjustment, past start, top-up idempotent, realize, unknown and estimated, skip vs delete, edit scopes, realized untouched, pause and resume, delete, one occurrence, refusals, summaries, preview, card as source), services end to end, Vitest for the TS port of the engine and the form, Playwright on mock bindings (`schedules.spec.ts`, 9 tests). Not checked: the real Wails window. Deliberate gaps: the form creates expense, income and transfer schedules with two parts (no split editor); "Mudar só esta" changes date and amount in the dialog (tags are in the core). |
| 25/10/2026 | **M4-S8 recurrence detection done (not yet checked in the real window).** `schedule.Detect` (pure: groups by payee, or the folded description, and kind; at least 3 occurrences; weekly (gaps 6 to 8 days), monthly (consecutive months, the day within 4 days of the median, month-end series as `-1`, business-day shifts read as `next` or `previous`, or the same nth weekday) and yearly (365 days within 4); amounts fixed within 3% of the median, else estimated with the average; ended series, covered ones and dismissed ones are left out; the next date is the first one after half an interval past the last), migration `00016` (`schedule_suggestion_dismissals`), `bookkeeping` (`DetectSchedules`, `DismissSuggestion`, `RestoreSuggestion`, `CreateScheduleFromSuggestion` linking the old charges with no money moved), `ScheduleService` (`Suggestions`, `Dismiss`, `Restore`, `Dismissed`, `CreateFromSuggestion`) and the Sugestões tab of Agendados (found list, create prefilled, ignore, ignored list). | Go tests (the synthetic series of the story, descriptions without payee, month-end, ended, dismiss and restore, create and link, services), Vitest for the mock port, Playwright on mock bindings (`schedule-suggestions.spec.ts`, 3 tests). Not checked: the real Wails window; the toast after an import is wired but not covered by an automated test. |
| 27/10/2026 | **M4-S7 matching imported lines to forecasts done, except two items (not yet checked in the real window).** `importers.Plan` proposes the forecast of the account a line seems to be (schedule forecasts by direction, ±7 days, amount equal or within 10% when estimated, any when "a definir", payee through the alias; installments by marker with no date window), `Commit` with `ForecastChoices` promotes it (line date, amount, text, payee and tags; `schedule_id` / `installment_plan_id` kept; never twice), the undo demotes it back and the preview counts it, overdue forecasts are listed (`ImportPlan.Overdue`) and never deleted. Review: "Parece ser:" with "Usar a previsão" / "Criar nova" (default only for high confidence), the "Antecipada" badge, the overdue box; undo dialog shows the demote line. | Go tests (matching table, anticipation fixture, promote, never twice, undo and demote, overdue), Vitest (`importing.ts` helpers), Playwright on mock bindings (`import-forecasts.spec.ts`: offered and not merged, replace and undo, overdue). The two items left out here ("Criar parcelamento" and the discount proposal) are in the next row. The mock matches schedule forecasts only; installment-marker matching is covered by Go tests only. Not checked: the real Wails window. |
| 27/10/2026 | **M4-S7 closed: "Criar parcelamento" from a marker and anticipation discounts (not yet checked in the real window).** `importers.Plan` adds `PlanOffer` (card line with a marker and no forecast) and `Discount` (a credit "Desconto Antecipação <loja>" with the card's plans whose name starts like the merchant, cut-short names included, and that had installments billed that day in the ledger or on file lines matched to them). `Commit` takes `WithNewPlans` (the line is posted, then `PlanFromImportedLine` makes it installment n of a plan with only the installments after n as forecasts, with the line's payee and tags) and `WithDiscounts` (`PostDiscount`: credit on the card against the plan's Expenses account, plan tags and payee, linked to the plan, never income); a plan not proposed for the line is refused (`import_discount_not_a_match`), a line with no marker too (`import_plan_not_offered`). Migration `00018` (`import_created_plans`): the undo removes a plan the import created, with its forecasts, when nothing real is left (the preview counts it as `plansRemoved`); a discount's own Expenses account is not an "edit" for the undo. Review: a checkbox "Criar o parcelamento (n de N)" per offered line (off by default) and a radio per candidate plan for a discount (preselected only when one plan fits; several are left to the user, "Crédito comum" otherwise), summary lines and the undo line. | Go tests (`installment_offers_test.go`: offer, plan created with 9 forecasts, undo removes it, undo keeps a plan with a real installment, card without days refuses and writes nothing, discounts per plan with truncated name and no candidate, several plans of one merchant left to the user, refusal of a plan not proposed, undo without confirmation), service test on the synthetic anticipation fixture, Vitest (helpers and text parsers), Playwright on mock bindings (`import-installments.spec.ts`, 4 tests). **Not verified:** the real Wails window; the mock's discount evidence comes from the ledger only (it matches no installment forecasts), so the in-file evidence path is covered by Go tests only. A plan started from a marker has no installments before n (they were never recorded). |
| 27/10/2026 | **T3 noted (layout abstractions review).** Recorded in Technical tasks after the empty state of Agendados, Sugestões and Faturas was found off-center in the real window; the three cases themselves were fixed. | Docs only; nothing built. |
| 27/10/2026 | **T4 noted (Previstos default to one month).** Recorded in Technical tasks after the real-window validation showed 12 forecasts of one schedule filling the register. | Docs only; nothing built. |
| 27/10/2026 | **T5 noted (weekend-only adjustment, holidays dropped).** Decision after the real-window validation of M4 and a survey of GnuCash, Actual Budget, Firefly III and ZeroSum (option B). Recorded in Technical tasks with its scope. | Docs only; nothing built. |
| 27/10/2026 | **T5 done: schedules adjust for weekends only, holidays removed (not yet checked in the real window).** `internal/schedule/businessday` (`IsBusinessDay`, `Adjust`) replaces `internal/schedule/holidays`; `bookkeeping` generates and previews occurrences without a calendar; `HolidayService`, `db/holidays.go`, `bookkeeping/holidays.go` and the Carnival setting are gone; migration `00019` drops the `holidays` table and `meta.carnival_holidays`; the schedule form's label is now "Quando cair em fim de semana". Frontend: Feriados card, `HolidaySettings`, `lib/holidays`, the holiday mock and messages removed; `lib/businessday.ts` is the mock's adjustment; Configurações is back to one column. | Go tests (`businessday` table including a holiday on a Friday that no longer moves, migration test from version 18 with a holiday and the Carnival setting, the schedule suites unchanged and green), Vitest (314), `task check`, Playwright (214). Not checked: the real Wails window, and a ledger carrying holidays opening with the migration there. Forecasts already generated keep their dates; they change only when their schedule is regenerated. |
| 28/10/2026 | **M4 walked through by the user in the real Wails window (test livro, synthetic files).** Blocks checked: cards and statements (create the card with its days, spend on both sides of the closing, the Faturas screen, Registrar pagamento from a bank account), an installment purchase (preview, installments in their statements, anticipation with the discount as its own line, change the next ones, cancel the rest, take one out), scheduled transactions (fixed, estimated and "a definir" amounts, realize an occurrence, the 12-month forecasts), recurrence suggestions (find, create a schedule that links the old charges, ignore, bring back, ignored stays ignored after reopening), import matching to forecasts (offer, never merged silently, replace, the overdue list, undo brings the forecast back) and the card statement with an anticipation (installment matched and marked Antecipada, discount joined to its plan, plan created from a marker, undo clean). Found and fixed on the way: the empty states of Agendados, Sugestões and Faturas off-center; month and weekday toggles as round buttons and segmented options that overflowed their buttons; a Salvar that stayed disabled without saying why, caused by the default account not being picked when the account list arrived late; the Previstos list pushing the entries out of the register; the Configurações layout; the plan dialog too narrow for 12 installments; a card inside a card in Sugestões; the Pagar fatura wording (now Registrar pagamento). Decisions: holidays dropped for a weekend-only adjustment (T5). Notes opened: T3, T4, T6, T7. | Checked by the user by hand, with a test livro and synthetic files in `local/validacao/` (git-ignored). **Not claimed:** the user's real livro, real statements, five real recurring items, or any flow the user did not run (the plan dialog's tags and payee editing, the Home line of the open fatura, the toast after an import that finds new suggestions, and the card-days edit that moves forecast dates were not walked through). The commits are local; nothing was pushed. |
| 28/10/2026 | **T7 noted (installment descriptions after renumbering).** Recorded in Technical tasks after the real-window validation of M4 found a plan whose installment kept an old "Parcela 3/3" after one was taken out. | Docs only; nothing built. |
| 27/10/2026 | **T6 noted (show the schedule of a transaction).** Recorded in Technical tasks: the link to the schedule exists in the data and the service, but no screen shows it. | Docs only; nothing built. |
| 28/10/2026 | **T4, T6 and T7 detailed.** Each got proposed decisions and acceptance criteria in Technical tasks (T4: one-month default and period selector; T6: schedule badge, details line, click-through and filter; T7: one helper that rewrites generated "Parcela n/N" markers on every renumbering operation). | Docs only; nothing built. The decisions are proposals to confirm before any of them starts. |
| 28/10/2026 | **T8 noted (update the README).** Recorded in Technical tasks: the README still describes the project as of M1-S1. | Docs only; nothing built. |
