package services

import (
	"context"
	"time"

	"financeplus/internal/config"
	"financeplus/internal/ledgers"
	"financeplus/internal/sync"
)

// SyncService exposes explicit per-ledger sync operations; nothing runs automatically.
type SyncService struct {
	session *ledgers.Session
	syncer  *sync.Syncer
}

func NewSyncService(session *ledgers.Session) *SyncService {
	return &SyncService{session: session, syncer: sync.New(session)}
}

type SyncSettings struct {
	Folder     string `json:"folder"`
	AskOnClose bool   `json:"askOnClose"`
	// LastSyncAt is an RFC 3339 UTC timestamp, empty when never synced on this computer.
	LastSyncAt string `json:"lastSyncAt"`
}

// SyncStatus says whether this computer and the sync folder are in step. State is one of: off,
// in_sync, local_changes, remote_changed, both_changed, not_sent, remote_missing,
// folder_other_ledger, folder_unavailable, folder_both_forms.
type SyncStatus struct {
	State  string `json:"state"`
	Folder string `json:"folder"`
	// RemoteModifiedAt is the folder file's modified time (RFC 3339 UTC), information only.
	RemoteModifiedAt string `json:"remoteModifiedAt"`
	// LocalChanges counts changes made here since the last send or receive.
	LocalChanges int64  `json:"localChanges"`
	LastSyncAt   string `json:"lastSyncAt"`
	AskOnClose   bool   `json:"askOnClose"`
	// Plain is true when the copy in the folder is not encrypted.
	Plain bool `json:"plain"`
}

func utc(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Settings returns the open ledger's sync settings, or nil when sync is off.
func (s *SyncService) Settings() (*SyncSettings, error) {
	set, err := s.syncer.Settings(context.Background())
	if err != nil || set == nil {
		return nil, err
	}
	return &SyncSettings{Folder: set.Folder, AskOnClose: set.AskOnClose, LastSyncAt: utc(set.LastSyncAt)}, nil
}

// Configure turns sync on for the open ledger, or moves it to another folder. A folder that cannot
// be used fails with one of the sync_folder_* codes and nothing changes.
func (s *SyncService) Configure(folder string) (SyncStatus, error) {
	if err := s.syncer.Configure(context.Background(), folder); err != nil {
		return SyncStatus{}, err
	}
	return s.Status()
}

// ShouldAskOnClose says whether closing the open livro (closing it, switching to another or
// quitting) should ask to send first: sync is on, "Perguntar ao fechar" is on and the livro changed
// since the last send or receive here, or was never sent from here.
func (s *SyncService) ShouldAskOnClose() (bool, error) {
	return s.syncer.AskOnClose(context.Background())
}

// Disable turns sync off for the open ledger. The folder and its file stay where they are.
func (s *SyncService) Disable() error {
	return s.syncer.Disable(context.Background())
}

func (s *SyncService) SetAskOnClose(ask bool) error {
	return s.syncer.SetAskOnClose(context.Background(), ask)
}

// Status compares the open ledger with its sync folder. It needs no passphrase and decrypts
// nothing.
func (s *SyncService) Status() (SyncStatus, error) {
	st, err := s.syncer.Status(context.Background())
	if err != nil {
		return SyncStatus{}, err
	}
	return SyncStatus{
		State:            string(st.State),
		Folder:           st.Folder,
		RemoteModifiedAt: utc(st.RemoteModifiedAt),
		LocalChanges:     st.LocalChanges,
		LastSyncAt:       utc(st.LastSyncAt),
		AskOnClose:       st.AskOnClose,
		Plain:            st.Plain,
	}, nil
}

// SyncSendResult is what Send did: Outcome is "sent" or, when nothing had changed and nothing was
// written, "in_sync". Status is the state afterwards.
type SyncSendResult struct {
	Outcome string     `json:"outcome"`
	Status  SyncStatus `json:"status"`
}

// Send writes the open ledger to its sync folder, encrypted with the ledger password. An empty
// passphrase means the one this computer's keyring holds; a typed one that worked becomes the ledger
// password here (the first send of a ledger without one gives it one). Nothing here logs or returns
// it. confirmMissing is the user's yes to creating the file again when it vanished from the folder.
func (s *SyncService) Send(passphrase string, confirmMissing bool) (SyncSendResult, error) {
	outcome, err := s.syncer.Send(context.Background(), passphrase, confirmMissing)
	if err != nil {
		return SyncSendResult{}, err
	}
	st, err := s.Status()
	if err != nil {
		return SyncSendResult{}, err
	}
	return SyncSendResult{Outcome: string(outcome), Status: st}, nil
}

// SyncReceiveResult is what Receive did: Outcome is "received" or, when both sides already agreed,
// "in_sync".
type SyncReceiveResult struct {
	Outcome string     `json:"outcome"`
	Status  SyncStatus `json:"status"`
}

// SendUnencrypted is the user's explicit choice to send a livro without a password with the copy in
// the folder unencrypted; later sends keep that form.
func (s *SyncService) SendUnencrypted(confirmMissing bool) (SyncSendResult, error) {
	outcome, err := s.syncer.SendUnencrypted(context.Background(), confirmMissing)
	if err != nil {
		return SyncSendResult{}, err
	}
	st, err := s.Status()
	if err != nil {
		return SyncSendResult{}, err
	}
	return SyncSendResult{Outcome: string(outcome), Status: st}, nil
}

// Receive replaces the open ledger with the sync folder's version after checking it; a refusal
// leaves this computer untouched. The previous local version is kept as a backup. The passphrase
// is used for this call only. acceptRemoved is the user's yes to an unencrypted copy for a livro
// that has a password here (sync_password_removed without it); the password is then removed here.
func (s *SyncService) Receive(passphrase string, acceptRemoved bool) (SyncReceiveResult, error) {
	res, err := s.syncer.Receive(context.Background(), passphrase, acceptRemoved)
	if err != nil {
		return SyncReceiveResult{}, err
	}
	st, err := s.Status()
	if err != nil {
		return SyncReceiveResult{}, err
	}
	return SyncReceiveResult{Outcome: string(res.Outcome), Status: st}, nil
}

// SyncChoice is what the user sees when the livro changed here and in the folder. RemoteHash goes
// back with the choice, which is refused if the folder file is not that one any more.
type SyncChoice struct {
	// RemoteModifiedAt is when the folder file was last modified (RFC 3339 UTC), information only.
	RemoteModifiedAt string `json:"remoteModifiedAt"`
	// LocalChanges is how many changes were saved here since the last sync.
	LocalChanges int64 `json:"localChanges"`
	// NeverSyncedHere: this computer never synced this livro with this folder.
	NeverSyncedHere bool   `json:"neverSyncedHere"`
	RemoteHash      string `json:"remoteHash"`
}

// Choice describes the situation of a livro that changed on both sides. Outside it, it fails with
// sync_remote_changed_again.
func (s *SyncService) Choice() (SyncChoice, error) {
	c, err := s.syncer.Choice(context.Background())
	if err != nil {
		return SyncChoice{}, err
	}
	return SyncChoice{
		RemoteModifiedAt: utc(c.RemoteModifiedAt),
		LocalChanges:     c.LocalChanges,
		NeverSyncedHere:  c.NeverSyncedHere,
		RemoteHash:       c.RemoteHash,
	}, nil
}

// KeepMine sets the folder's version aside (kept in the livro's backups) and sends this computer's.
// remoteHash is the folder file the user decided about.
func (s *SyncService) KeepMine(passphrase, remoteHash string) (SyncSendResult, error) {
	outcome, err := s.syncer.KeepMine(context.Background(), passphrase, remoteHash)
	if err != nil {
		return SyncSendResult{}, err
	}
	st, err := s.Status()
	if err != nil {
		return SyncSendResult{}, err
	}
	return SyncSendResult{Outcome: string(outcome), Status: st}, nil
}

// UseFolder sets this computer's version aside (kept in the livro's backups) and receives the
// folder's, with every check of a normal receive (acceptRemoved as in Receive).
func (s *SyncService) UseFolder(passphrase, remoteHash string, acceptRemoved bool) (SyncReceiveResult, error) {
	res, err := s.syncer.UseFolder(context.Background(), passphrase, remoteHash, acceptRemoved)
	if err != nil {
		return SyncReceiveResult{}, err
	}
	st, err := s.Status()
	if err != nil {
		return SyncReceiveResult{}, err
	}
	return SyncReceiveResult{Outcome: string(res.Outcome), Status: st}, nil
}

// SyncPassphrase says whether this computer has a keyring and whether it holds the livro's password.
// The password itself never leaves the keyring.
type SyncPassphrase struct {
	Available  bool `json:"available"`
	Remembered bool `json:"remembered"`
}

func (s *SyncService) Passphrase() (SyncPassphrase, error) {
	info, err := s.syncer.Passphrase()
	if err != nil {
		return SyncPassphrase{}, err
	}
	return SyncPassphrase{Available: info.Available, Remembered: info.Remembered}, nil
}

// ChangePassphrase changes the password of a synced livro: current must match it, the copy in the
// folder is encrypted with next and sent right away, and next becomes the livro's password here. The
// other computer finds out on its next receive. Allowed when in sync or with only local changes;
// otherwise it fails with that state's code.
func (s *SyncService) ChangePassphrase(current, next string) (SyncStatus, error) {
	if err := s.syncer.ChangePassphrase(context.Background(), current, next); err != nil {
		return SyncStatus{}, err
	}
	return s.Status()
}

// SetPassphrase gives a password to a synced livro whose copy in the folder is unencrypted: the copy
// is written again encrypted and next becomes the livro's password here.
func (s *SyncService) SetPassphrase(next string) (SyncStatus, error) {
	if err := s.syncer.SetPassphrase(context.Background(), next); err != nil {
		return SyncStatus{}, err
	}
	return s.Status()
}

// RemovePassphrase removes the password of a synced livro (current must match it): the copy in the
// folder is written again unencrypted, and the other computer is asked to accept it.
func (s *SyncService) RemovePassphrase(current string) (SyncStatus, error) {
	if err := s.syncer.RemovePassphrase(context.Background(), current); err != nil {
		return SyncStatus{}, err
	}
	return s.Status()
}

// VaultAvailable reports whether this computer has a keyring to keep livro passwords in.
func (s *SyncService) VaultAvailable() bool {
	return config.LedgerPasswords{}.Available()
}

// AddFromFolder adds a livro that already lives in a sync folder to this computer, keeping its id.
// The folder must hold exactly one livro's file. An empty passphrase only checks the folder and
// whether the livro is already here (sync_passphrase_required means "ask for it now"). On success
// the livro is registered with sync on and in step, its password kept here and asked to open; it is
// not opened.
func (s *SyncService) AddFromFolder(folder, passphrase string) (LedgerSummary, error) {
	ctx := context.Background()
	m := s.session.Manager()
	entry, err := sync.AddFromFolder(ctx, m, time.Now, folder, passphrase)
	if err != nil {
		return LedgerSummary{}, err
	}
	list, err := m.List(ctx) // the lock state comes from the ledger itself
	if err != nil {
		return LedgerSummary{}, err
	}
	for _, e := range list {
		if e.ID == entry.ID {
			return summary(e), nil
		}
	}
	return summary(entry), nil
}
