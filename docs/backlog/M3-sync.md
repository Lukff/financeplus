# M3: Sync

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S8 are built and the user checked sync on Windows and Linux in the real windows;
> the definition of done below is **not fully met**: still open are the detailed vault checks (forgetting the frase-senha, the frase-senha changed on the other computer, a computer without a vault, restoring a folder backup with its frase-senha) and a file that arrives half-synced from a real cloud folder (see the progress log).
> Story IDs (for example `M3-S2`) stay valid; the progress log lives in [`../progress-log.md`](../progress-log.md).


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
