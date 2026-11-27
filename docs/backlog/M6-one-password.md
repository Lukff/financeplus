# M6: One password per ledger

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S5 were built and approved by the user on 26 and 27/11/2026 (S1 and S3 to S5 also checked in the real Windows window); still open is the manual check on a Linux machine without a keyring (listed in *Open checks* in [`backlog.md`](../backlog.md)).
> Story IDs (for example `M6-S1`) stay valid.


**Goal:** each ledger has one optional password, used both to open it and to encrypt its sync file,
so the user has one secret to remember instead of two (the open password and the sync passphrase).

**Status:** detailed 26/11/2026 from the approved design. No story started.

**Builds on:** `config.Keyring` (`sync:<id>` today), the open password in `internal/ledgers`
(Argon2id hash in `meta.open_password_hash`, `ledger_password_invalid` with a fixed pause), the sync
send, receive, change-passphrase, add-from-folder and restore flows in `internal/sync`, and the
password and sync dialogs in the frontend.

**Dependency order:** S1 → S2 → S3 → S4; S5 after S3. Each story updates
`docs/decisions/ledgers-accounts.md`, `docs/decisions/sync-backups.md` and the changelog for what it
changes.

### M6-S1: The password lives in the keyring

**As a** user, **I want** my ledger's password kept only on my machine **so that** nothing about it
sits inside the ledger file.

- [x] One keyring entry per ledger (`ledger:<id>`); `ledgers.json` gains "has password" and "ask on
  this machine"; entries without them read as no password, ask off. Old `sync:<id>` entries are
  ignored (sync still reads them until M6-S3).
- [x] A goose migration drops `open_password_hash`; the Argon2id code and the database password
  operations go away. Old backups that still carry the key restore fine.
- [x] Set, change (current one first) and remove in Go; 8 to 256 characters; turning "ask" off needs
  the current password, turning it on does not. The current password is never refused for its length.
- [x] Open with "ask" on compares with the keyring entry in constant time, keeping the fixed pause on
  a wrong one; with "ask" off it opens directly. `Manager.List` reads the marker from `ledgers.json`.
- [x] Keyring entry missing on a never-synced ledger: it opens, `Open` reports `passwordLost` (the
  message arrives in M6-S2), and the marker is cleared. A keyring that fails while a password exists
  fails closed.
- [x] Go table tests for every case above. Also done here, ahead of M6-S3: the receive and restore
  "different open password" notice (`PasswordChanged`) is gone, since the password no longer travels.

### M6-S2: Password in the ledger screens

**As a** user, **I want** to set and manage the password where I create and configure the ledger.

- [x] Creating a ledger offers an optional password, typed twice.
- [x] The ledger settings set, change and remove the password and toggle "pedir senha para abrir
  nesta máquina"; the picker shows the lock only when this machine asks. Kept in the picker's row
  menu (decided with the user on 26/11/2026). A password missing from the keyring shows a notice to
  set it again.
- [x] All text through Paraglide; E2E on the mock build for set, change, remove and the toggle.

### M6-S3: Sync uses the ledger password

**As a** user, **I want** sync to use the same password **so that** I never type a second one.

- [x] Send and receive use the keyring entry with age and never prompt; the separate passphrase
  prompts, the "remember" choice and `Syncer.Forget` go away. The first send of a ledger without a
  password asks for one, which becomes the ledger password (decided with the user on 26/11/2026).
- [x] Changing the password on a synced ledger ends with a send under the new one (today's change
  flow). The other machine keeps opening with the old entry; its next sync fails to decrypt, asks for
  the current password and replaces the entry only after it decrypts. It happens on the Sync screen;
  the picker answers `ledger_password_synced` for change and remove (decided with the user).
- [x] Synced ledger with the keyring entry missing: it opens with a notice (a toast that stays), and
  the next sync asks for the password and checks it by decrypting.
- [x] Adding a ledger from the folder asks the password, checks it by decrypting, stores it with
  "ask" on. Restoring an encrypted backup asks only to decrypt and never touches the keyring.
- [x] `ReceiveResult.PasswordChanged` and its notice are removed (done in M6-S1).
- [x] Go tests on the two-machine harness for the change, the missing entry and add-from-folder.

### M6-S4: Sync without a password

**As a** user, **I want** to sync a ledger without a password only as a choice I made knowingly.

- [x] A ledger without a password syncs an unencrypted file (`<uuid>.fpl`); one place knows both file
  forms, and a folder holding both is an error (`folder_both_forms`).
- [x] Turning sync on without a password warns that the data will sit unencrypted in the cloud
  folder and offers to set a password (wording approved on 27/11/2026).
- [x] The sync panel shows "Sem criptografia" while that is the case.
- [x] Setting or removing the password on a synced ledger rewrites the folder file in the new form in
  the same flow; the old form moves to the backups only after the new file and the state are saved.
- [x] An unencrypted folder file for a ledger that has a password here always asks for confirmation
  ("A senha do livro foi removida em outro computador?"); refusing changes nothing. An encrypted file
  for a ledger without a password here asks for the password.
- [x] Go tests for every transition, including a swapped file and an interrupted rewrite.

### M6-S5: A machine without a keyring

**As a** user on a machine with no keyring (for example Linux without a Secret Service), **I want** to
keep using a ledger with a password there.

- [x] Send, receive and add-from-folder ask for the password each time on that machine; nothing is
  stored.
- [x] Opening with "ask" is not offered there, and the app explains why; setting a password is
  refused with `keyring_unavailable`.
- [x] Go tests with a fake unavailable keyring; manual check on a Linux machine goes to *Open checks*.
