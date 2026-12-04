# Technical decisions: Sync and backups

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

## Sync *(Decided 24/10/2026: manual send and receive of one encrypted file; replaces the lock and manifest design)*

Stories and acceptance criteria: `backlog.md`, *M3: Sync*.

### Model

- **Sync is per ledger and optional.** Everything below applies to one ledger and its own sync
  folder; ledgers never share a folder.
- **Execution is local.** The app always works on the local database in the data folder
  (`config.DataDir()`, see *Ledger mechanics as built* in [`ledgers-accounts.md`](ledgers-accounts.md)), `<dataDir>/ledgers/<ledger_id>.db`.
  **Never inside a sync folder**; a sync folder inside the data folder, or containing it, is refused.
- **Sync is a copy** of the whole ledger between that database and **one encrypted file** in a
  folder that a cloud client keeps in sync. The app only reads and writes files there: no provider
  API, no network code. A cloud client may expose a file before it is complete and deliver files in
  any order; the authenticated encryption is what detects that.
- **Two user-triggered actions only:** **Receber** (folder → local) and **Enviar** (local → folder).
  The only prompt the app raises by itself is the ask-on-close dialog; opening a ledger only shows
  its state.

### Files in the sync folder

```
<sync folder>/
  <ledger_id>.fpl.age          # the ledger, encrypted with age with the ledger password
  <ledger_id>.fpl              # or: the unencrypted form, for a ledger without a password (M6-S4)
  <ledger_id>.fpl[.age].<random>.partial   # transient, during a send
```

- **Two forms, one at a time** *(M6-S4)*: `remoteFile` in `internal/sync/sync.go` is the only code
  that knows both names. A ledger without a password syncs the unencrypted form only after the user
  chose it explicitly ("Enviar sem senha…", `SendUnencrypted`); later sends keep the form the folder
  file has. Both forms of one ledger in the folder is an error (state and code
  `folder_both_forms`): the app cannot tell which is current (a rewrite was interrupted after the
  new form was saved, or the cloud program has not finished replacing one with the other); the user
  removes the older one. The status reports `plain` for the unencrypted form ("Sem criptografia" on
  the Sync screen).

- The name is the ledger's UUID: the file identifies its ledger without the passphrase, the name
  stays stable when the ledger is renamed, and nothing readable (not even the ledger name) is in
  clear text. The age header carries only the scrypt stanza.
- A ledger's folder holds exactly one such file. Other files are ignored (a cloud client's
  conflicted copies, notes). A `*.fpl.age` or `*.fpl` named for another UUID marks the folder as
  another ledger's: configuring or syncing this ledger there is refused (`sync_folder_other_ledger`), and
  "Adicionar de uma pasta" is the way to get that ledger.
- No manifest and no lock file.

### Per-machine sync state

Per ledger and per machine, in that ledger's `ledgers.json` entry (**never** in the ledger's `meta`,
so a snapshot never carries one machine's state to another):

| Field | Meaning |
|---|---|
| `folder` | the sync folder path on this machine |
| `askOnClose` | "Perguntar ao fechar", default `true` |
| `syncedRemoteHash` | SHA-256 of the whole encrypted file as this machine last sent or received it; empty if never synced here |
| `syncedChangeCounter` | `meta.change_counter` of the snapshot that was sent or received (read from the snapshot itself, not from the live database after later writes) |
| `lastSyncAt` | display only |

No machine name or ID is stored or written to the folder. A registry rebuilt by scanning has no sync
block, so the ledger shows sync off until it is configured again (which then counts as never synced).

### Change detection

- **Remote changed** ⇔ SHA-256 of the folder file now ≠ `syncedRemoteHash`.
- **Local changed** ⇔ the ledger's current `meta.change_counter` ≠ `syncedChangeCounter`. Every
  bookkeeping write bumps the counter in its own transaction, so any local write marks local as
  changed.
- The local database file is **never hashed** (SQLite file bytes change on open and checkpoint), and
  age encryption is randomized (a fresh file key each time), so two sends of the same content never
  share a hash; the hash identifies one file, not one content.
- **Timestamps never decide** (clock skew between machines is harmless); the folder file's modified
  time is shown for information only.
- `change_counter` is monotonic on each machine: a receive sets it to the received file's value (and
  `syncedChangeCounter` to the same); a restore sets it to the previous local value + 1.

States: `in_sync` (neither changed), `local_changes` (only local), `remote_changed` (only remote),
`both_changed` (the user chooses), plus `not_sent` (never synced here, no file: can only send),
never synced here with this ledger's file (counts as `both_changed`), `remote_missing` (synced
before, file gone: send after a confirmation), `folder_other_ledger`, `folder_unavailable` and `off`.
Problems found only by decrypting (incomplete file, wrong passphrase, newer schema, another ledger
inside, not a sound ledger) refuse the receive and leave the state and the stored hash as they were.
The full decision table is in `backlog.md` (*M3 shared rules*).

### Send

Preconditions, checked before writing: configured, folder reachable, not another ledger's folder,
**remote unchanged** (folder file hash = `syncedRemoteHash`, or no file on a first send). A send
never overwrites a version this machine has not seen, except through "Manter a minha" in the
both-changed choice, which first keeps the folder's file as a `discarded-remote` backup and then
sends against the hash the user saw. In `in_sync` nothing is written.

1. Snapshot the open ledger with **`VACUUM INTO`** into `<dataDir>/tmp/` (the ledger stays open;
   never copy the live file). Read the snapshot's `change_counter`.
2. Encrypt it with age, streaming, to `<file>.<random>.partial` **in the sync folder** while hashing
   the ciphertext; flush and close.
3. Re-hash the folder file and refuse if it no longer matches the expected hash (the other machine
   sent meanwhile).
4. Rename the `.partial` over `<file>`; remove the plaintext snapshot.
5. Store `syncedRemoteHash` (hash of the file written), `syncedChangeCounter` (the snapshot's) and
   `lastSyncAt`.

Any failure removes this send's `.partial` and the snapshot and leaves the folder file and the state
unchanged, so an interrupted send leaves the previous version valid. `.partial` leftovers of a crash
are removed by a later send once more than an hour old (cleanup only). Plaintext never goes into the
sync folder; only ciphertext is written there.

### Receive

1. Copy the folder file to `<dataDir>/tmp/` while hashing it, so what is verified is exactly what was
   hashed.
2. Decrypt the copy into `<dataDir>/tmp/` (decrypted files never go into the sync folder). An
   unparsable header, a failed payload authentication or an unexpected end of file is
   `sync_remote_incomplete` ("the folder is probably still syncing, try again shortly"); no
   matching passphrase is `sync_passphrase_wrong`.
3. `db.Inspect` the decrypted copy **before replacing anything**: `schema_too_new` refuses
   (`sync_schema_too_new`), `pre_release_ledger` (a file from a
   development build, said as such), `not_a_ledger` and integrity issues refuse (`sync_remote_corrupt`), a
   different `ledger_id` refuses (`sync_ledger_mismatch`). An older schema is migrated on the copy,
   then the integrity check runs on it.
4. Back up the current database (`before-pull`, or `discarded-local` from the choice) and
   overwrite the open WAL ledger in place from the verified copy (`db.RestoreFile` calls
   `modernc.org/sqlite`'s `(*sqlite.Conn).NewRestore` via `sql.Conn.Raw` with the verified copy
   opened read-only via `file:...?mode=ro`, copying all pages in a single SQLite pager
   transaction under the session lock; if the copy's SQLite `page_size` differs from the
   destination's, a temporary copy in `<dataDir>/tmp/` is first vacuumed to the destination's
   `page_size`). SQLite keeps the open connection in WAL mode, truncates excess pages, and rolls
   back if any step fails, leaving the open ledger untouched and returning `ledger_replace_failed`
   without closing the session or renaming database files on disk. (`sync_replace_failed` stays
   on the send path for failures replacing the file in the sync folder.)
   Short-lived read-only helpers (`db.Inspect`, `db.ReadMetaReadOnly`, `db.BackupFile`,
   `db.ReadFileStats`) also open via a `file:` URI with `mode=ro` (no `journal_mode(WAL)`), so
   they never create a missing file or switch backups (`VACUUM INTO`) to WAL (reading a closed WAL
   ledger leaves empty `-wal`/`-shm` index files until it is closed with writes); without a file
   on disk, opening returns `ledger_file_missing`.
5. Store the copy's hash, the received `change_counter` and `lastSyncAt`. From step 4 on the
   ledger is received: a state that cannot be stored is logged and the receive still succeeds
   (the next status then reads as both changed, where the user chooses).

A closed ledger opened only to change its meta (rename, restore, adding
from the folder) or a copy opened to check it is closed with `db.CloseFile`: the WAL is
checkpointed and its sidecars removed only after that and the close succeed, so a write still in the
WAL is never deleted with them.

Any refusal leaves the local ledger and the stored state untouched. The ledger password lives in
each machine's keyring, not in the database, so a receive or a restore never changes it (the
"different open password" notice is gone since M6-S1).

### Both changed

A minimal screen with two choices and cancel, showing only what is cheap and certain: the folder
file's modified time and the number of local changes since the last sync
(`change_counter - syncedChangeCounter`). No transaction-level diff, no merge.

- **Manter a minha:** copy the folder file byte for byte to backups as `discarded-remote`
  (`.fpl.age`, or `.db` for the unencrypted form; no decryption needed, so even a file that never
  decrypts can be set aside), then send.
- **Usar a da pasta:** back up the local database as `discarded-local`, then receive.

Both choices carry the folder file hash the screen was built from and refuse
(`sync_remote_changed_again`) if it changed meanwhile.

### Schema compatibility *(Decided)*

On receive, an older ledger is migrated on the temporary copy; a newer one is refused with a clear
message (update the app first). The check uses `db.Inspect` on the decrypted copy before anything is
replaced. "Manter a minha" makes the same check on the folder file it is about to set aside and
refuses a newer one (`sync_schema_too_new`, 04/12/2026): an older app cannot say what it would throw
away. Anything else that stops that reading leaves the choice to the send's own checks, so a file
that does not open can still be set aside. `0.1.0` does not have this refusal. A send in any other
state looks only at the file's hash, so after a computer goes back to an older version its next send
replaces the newer file it had itself sent or received.

### Encryption

`filippo.io/age` with a passphrase (scrypt) recipient (see *Go stack* in [`technical-decisions.md`](../technical-decisions.md)). Authenticated: a truncated or
tampered file fails to decrypt, which is how a half-synced file is detected. Encryption and
decryption stream (no whole plaintext in memory). No cryptography of our own.

### Passphrase: the ledger password *(Decided: one per ledger; M6-S3)*

- The passphrase of the folder file **is the ledger password** (*Ledger password as built* in
  [`ledgers-accounts.md`](ledgers-accounts.md)), kept only in this machine's keyring
  (`ledger:<ledger_id>`). Send, receive, "use the folder's version", "keep mine" and restore use it
  without asking. Old `sync:<ledger_id>` entries of earlier versions are ignored.
- **First send** of a ledger without a password: the password is typed twice (8 to 256 characters)
  and becomes the ledger password here once the send worked (`Manager.AdoptPassword`: keyring entry,
  `hasPassword`, asked to open). A ledger that already has one sends its first file with it.
- **Without a vault** (`SyncService.VaultAvailable` false) nothing is kept: the ledger keeps opening
  without a password there. The dialogs of the first send, set, change and add from folder, and the closing question when it asks for a new password, say so
  instead of promising the password to this computer (`keyringText` in the frontend; 03/12/2026).
- **Asked only when needed:** `sync_passphrase_required` when the keyring holds nothing (entry lost,
  or no keyring), `sync_passphrase_wrong` when it no longer opens the folder file (changed on the
  other computer). A typed password that worked replaces the entry; a wrong one changes nothing.
  Later sends check the password against the folder file's header before writing, so a typo cannot
  re-encrypt the ledger under an unknown password.
- Losing it everywhere makes the folder file unrecoverable (the local database stays readable); the
  UI says so on the first send and in the change dialog. Disabling sync keeps the password: it
  belongs to the ledger.
- **Change** happens on the Sync screen, with the ledger open: current (must match the keyring entry
  and open the folder file), new twice, then a send with the new one in the same flow, and only then
  the new one is stored. The picker refuses change and remove for a ledger whose folder file exists
  (`ledger_password_synced`); removing the password of a synced ledger arrives with the unencrypted
  form (below). The other machine finds out on its next receive: its entry fails with
  `sync_passphrase_wrong`, the app asks for the current one, and the entry is replaced only after a
  successful decryption.
- **Set or remove on a synced ledger** *(M6-S4)*, on the Sync screen, in the states that allow a
  change: "Definir senha do livro…" (`SetPassphrase`, unencrypted copy) writes the encrypted form;
  "Remover senha do livro…" (`RemovePassphrase`, current password required and checked like a
  change) writes the unencrypted form. The new form is written and renamed into place, the sync state
  is saved, then the old form moves to the backups (`discarded-remote`: `.fpl.age`, or `.db` for the
  unencrypted form), and only then is the password stored or dropped here. A failure while setting
  the old form aside is only logged and leaves `folder_both_forms`. The picker refuses setting a
  password on a synced ledger too (`ledger_password_synced`).
- **Receiving the other form:** an unencrypted folder file for a ledger that has a password here is
  refused with `sync_password_removed` until the user accepts ("A senha do livro foi removida em
  outro computador?"; focus on "Recusar"); the accepted receive runs every check and then drops the
  password here. Refusing changes nothing, so a swapped unencrypted file is never taken silently. An
  encrypted file for a ledger without a password here asks for the password (M6-S3).

### State matrix

"Keyring" is this machine's `ledger:<id>` entry; "marker" is `hasPassword` in `ledgers.json`. Any
refusal leaves the local ledger, the folder file, the stored sync state and the keyring untouched.

With the ledger password:

| Operation | Marker | Keyring | Folder file | Result |
|---|---|---|---|---|
| Send | off | — | none / never synced here | Asks a new password (twice); on success it is stored, marker and ask on |
| Send | on | holds it | opens with it | No prompt |
| Send | on | holds it | does not open | `sync_passphrase_wrong`: asks the current one; replaces the entry only after the send works |
| Send | on | missing | any | `sync_passphrase_required`: asks once, checks it against the file, stores it |
| Send | any | unavailable | any | `sync_passphrase_required` every time; nothing stored (M6-S5 polishes) |
| Receive / use the folder's version | on | holds it | opens | No prompt |
| Receive | on | holds it / missing | does not open | Asks; replaces the entry only after decryption |
| Receive | off | — | encrypted | Asks; on success stores it, marker and ask on |
| Change password (Sync screen) | on | holds it | opens with it | Current checked against the entry and the file, new twice, sent at once, then stored |
| Change / remove in the picker | on, synced | — | — | `ledger_password_synced`: points to the Sync screen (remove refused until M6-S4) |
| Add from folder | — | — | encrypted | Asks; checked by decrypting; stored with marker and ask on (if storing fails the ledger is added without a marker) |
| Restore an encrypted backup | — | any | — | Decrypts with the typed value or the entry; never changes the entry |

Encrypted and unencrypted forms:

| Here | Folder file | Action | Result |
|---|---|---|---|
| no password | none | Enviar, password typed twice | `.fpl.age`, password kept here |
| no password | none | Enviar sem senha | `.fpl` |
| no password | `.fpl` | Enviar / Receber | `.fpl`, nothing asked |
| no password | `.fpl` | Definir senha do livro | `.fpl.age`, old `.fpl` to backups, password kept |
| password | `.fpl.age` | Remover senha do livro (current) | `.fpl`, old `.fpl.age` to backups, password dropped |
| password | `.fpl` (removed elsewhere, or swapped) | Receber | asks; refuse: nothing; accept: received, password dropped |
| no password | `.fpl.age` (set elsewhere) | Receber | asks for the password, keeps it |
| any | both forms | any | `folder_both_forms`, nothing written |
| password | `.fpl.age` | interrupted before the old form is set aside | new `.fpl` and state saved; `folder_both_forms` until the user removes `.fpl.age` |

### Ask on close

When the app quits, or the ledger is closed or switched, and sync is configured, "Perguntar ao
fechar" is on and local changed, the app asks: "Enviar", "Fechar sem enviar", "Cancelar". "Enviar"
runs the normal send (passphrase prompt, or the both-changed choice, if needed); a failed send keeps
the window open with the error and offers "Fechar mesmo assim". No prompt when sync is off, the folder
is not configured or nothing changed. The Wails shell only hands the window-close request to the
frontend; asking to close again within 3 s (`closeRetryWindow` in `main.go`) closes anyway, so a
frontend that does not answer never traps the user. Closing from the taskbar or an OS shutdown is not
known to be intercepted (see *Open checks* in the backlog).

### Add a ledger from a sync folder

On a machine that does not have the ledger yet: pick the folder → it must hold exactly one ledger's
file in one form → refuse a UUID already registered here → ask the ledger password (not for the
unencrypted form, which adds the ledger without one) → receive steps 1 to 3
into `<dataDir>/tmp/` (inner `ledger_id` equal to the file name's) → move to
`ledgers/<ledger_id>.db` with the **same `ledger_id`** → registry entry with the sync state → the
password kept as the ledger password here, asked to open (if the keyring refuses, the ledger is added
without it and the password is asked at each sync) → open.

### Deliberately not done

- **No lock:** nothing stops the ledger from being open on two machines; the hash and counter
  detection turns that into a refused send or the both-changed choice, never a silent overwrite.
  No takeover, no expiry, no "use without syncing" mode.
- **No manifest:** the encrypted file is the whole remote state; nothing in the folder is in clear
  text.
- **No merge:** whole-ledger replace only; the version set aside is kept as a backup.
- **No automatic sync:** nothing is received on open or sent in the background or on a timer.
- No machine identity, no history of versions in the folder (history lives in local backups).
- **No recovery for two short crash windows:** a crash between the folder-file rename and the
  stored sync state makes the next status see a different folder file (a receive or the both-changed
  choice resolves it); a crash between the ledger file move and the registry write of "add from a
  folder" leaves a ledger the registry rebuild registers under its own name, without a sync block.

## Backups *(Decided 24/10/2026)*

`VACUUM INTO` copies per ledger in `<dataDir>/backups/<ledger_id>/`, never in a sync folder.
*As built (M2-S5):* `ledgers.Session.Snapshot(kind)` writes `<UTC timestamp with ms>-<kind>.db` and
keeps the newest 30 of that kind (`SnapshotKeep`); other files, such as a deleted ledger's final
backup (`-deleted.db`), are not listed and are never pruned; the import undo uses kind
`before-undo`. *M3:*

| Kind | Written | Format |
|---|---|---|
| `before-undo` | before an import batch undo (exists) | `.db` |
| `before-pull` | before a receive replaces the local database | `.db` |
| `discarded-local` | "Usar a da pasta" in the both-changed choice | `.db` |
| `discarded-remote` | "Manter a minha", or the old form after a rewrite in the other form: the folder file as it was, byte for byte | `.fpl.age`, or `.db` (unencrypted form) |
| `before-restore` | before a restore replaces the local database | `.db` |
| `before-migration` | before `db.Open` migrates an older schema (from a connection that does not migrate; today the migration runs without one) | `.db` |

A backup never replaces another: when two fall on the same millisecond, the later one takes the
next free one.

Retention: the newest **30 per kind**, `.db` and `.fpl.age` of a kind counted together. Restore,
from Configurações, verifies the backup like a received copy (same `ledger_id`, schema not newer,
integrity), writes `before-restore`, replaces the open database in place the same way a receive
does and sets `change_counter` to the previous local value + 1; a `.fpl.age` backup is decrypted
with the ledger password from the keyring or a typed one (the password it was written with) and the
keyring entry is never changed by a restore. No daily backups in M3.
