package services

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"financeplus/internal/db"
	"financeplus/internal/errs"
	"financeplus/internal/importers"
	"financeplus/internal/importers/csvmap"
)

// ImportCSVSettings is the column mapping of a CSV file the user confirmed (see csvmap.Settings).
// Columns are 0-based and -1 means none; every field is always sent.
type ImportCSVSettings struct {
	// Kind is "bank" or "credit_card".
	Kind      string `json:"kind"`
	Delimiter string `json:"delimiter"`
	// Encoding is "utf-8" or "windows-1252".
	Encoding  string `json:"encoding"`
	SkipStart int    `json:"skipStart"`
	SkipEnd   int    `json:"skipEnd"`
	HasHeader bool   `json:"hasHeader"`

	DateColumn int    `json:"dateColumn"`
	DateFormat string `json:"dateFormat"`
	TimeColumn int    `json:"timeColumn"`

	Decimal   string `json:"decimal"`
	Thousands string `json:"thousands"`

	DescriptionColumns []int `json:"descriptionColumns"`

	// AmountMode is "signed" or "split".
	AmountMode    string `json:"amountMode"`
	AmountColumn  int    `json:"amountColumn"`
	Invert        bool   `json:"invert"`
	InColumn      int    `json:"inColumn"`
	OutColumn     int    `json:"outColumn"`
	IDColumn      int    `json:"idColumn"`
	BalanceColumn int    `json:"balanceColumn"`
}

// ImportProfileInfo is a saved column mapping.
type ImportProfileInfo struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Settings ImportCSVSettings `json:"settings"`
	// LastAccountID is the account the profile imported into last, 0 when none.
	LastAccountID int64 `json:"lastAccountId"`
}

// ImportMapping is what Read offers for a CSV file no dedicated importer recognizes: the settings
// to start the mapping step from (the saved profile with the same header, else a guess from the
// file) and the saved profiles.
type ImportMapping struct {
	Settings ImportCSVSettings `json:"settings"`
	// ProfileID is the profile whose header matches the file, 0 when none (Settings is a guess).
	ProfileID int64               `json:"profileId"`
	Profiles  []ImportProfileInfo `json:"profiles"`
}

// ImportMapRequest asks to read a file with a mapping.
type ImportMapRequest struct {
	Data     []byte            `json:"data"`
	FileName string            `json:"fileName"`
	Settings ImportCSVSettings `json:"settings"`
	// ProfileID is the saved profile the mapping comes from, 0 for one that is not saved.
	ProfileID int64 `json:"profileId"`
}

// ImportCSVPreviewLine is a line read with the mapping.
type ImportCSVPreviewLine struct {
	// Line is the line of the file the row starts on, from 1.
	Line        int    `json:"line"`
	Date        string `json:"date"`
	Time        string `json:"time"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	ExternalID  string `json:"externalId"`
}

// ImportCSVPreview is the file as the mapping reads it: the raw cells (to pick columns from) and,
// when the mapping is complete and valid, the first lines it produces.
type ImportCSVPreview struct {
	Header []string   `json:"header"`
	Rows   [][]string `json:"rows"`
	// Columns is the widest row.
	Columns int `json:"columns"`
	// Total is the number of data rows after the skipped ones.
	Total int `json:"total"`
	// Lines are the first lines read, empty while Problem is set.
	Lines []ImportCSVPreviewLine `json:"lines"`
	// Problem is why the mapping cannot be applied yet or the first line it cannot read; null when
	// the whole file reads.
	Problem *ImportCSVProblem `json:"problem"`
}

// ImportCSVProblem is a domain error carried in the preview (code and params as in errors).
type ImportCSVProblem struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

// ImportCSVPreviewRequest asks for the preview of a mapping.
type ImportCSVPreviewRequest struct {
	Data     []byte            `json:"data"`
	Settings ImportCSVSettings `json:"settings"`
}

// ImportProfileSave creates (ID 0) or replaces a profile. Data is the file the mapping was made
// for: its header identifies the layout.
type ImportProfileSave struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Settings ImportCSVSettings `json:"settings"`
	Data     []byte            `json:"data"`
}

// previewRows is how many raw rows and parsed lines the preview carries.
const previewRows = 12

func (s ImportCSVSettings) core(currency string) csvmap.Settings {
	desc := s.DescriptionColumns
	if desc == nil {
		desc = []int{}
	}
	return csvmap.Settings{
		Kind: s.Kind, Delimiter: s.Delimiter, Encoding: s.Encoding, SkipStart: s.SkipStart, SkipEnd: s.SkipEnd,
		HasHeader: s.HasHeader, DateColumn: s.DateColumn, DateFormat: s.DateFormat, TimeColumn: s.TimeColumn,
		Decimal: s.Decimal, Thousands: s.Thousands, DescriptionColumns: desc, AmountMode: s.AmountMode,
		AmountColumn: s.AmountColumn, Invert: s.Invert, InColumn: s.InColumn, OutColumn: s.OutColumn,
		IDColumn: s.IDColumn, BalanceColumn: s.BalanceColumn, Currency: currency,
	}
}

func settingsDTO(c csvmap.Settings) ImportCSVSettings {
	desc := c.DescriptionColumns
	if desc == nil {
		desc = []int{}
	}
	return ImportCSVSettings{
		Kind: c.Kind, Delimiter: c.Delimiter, Encoding: c.Encoding, SkipStart: c.SkipStart, SkipEnd: c.SkipEnd,
		HasHeader: c.HasHeader, DateColumn: c.DateColumn, DateFormat: c.DateFormat, TimeColumn: c.TimeColumn,
		Decimal: c.Decimal, Thousands: c.Thousands, DescriptionColumns: desc, AmountMode: c.AmountMode,
		AmountColumn: c.AmountColumn, Invert: c.Invert, InColumn: c.InColumn, OutColumn: c.OutColumn,
		IDColumn: c.IDColumn, BalanceColumn: c.BalanceColumn,
	}
}

func profileDTO(p db.ImportProfile) (ImportProfileInfo, bool) {
	var c csvmap.Settings
	if json.Unmarshal([]byte(p.Settings), &c) != nil {
		return ImportProfileInfo{}, false
	}
	return ImportProfileInfo{ID: p.ID, Name: p.Name, Settings: settingsDTO(c), LastAccountID: p.LastAccountID}, true
}

// csvImporter is the generic CSV source, which the registry always holds.
func (s *ImportService) csvImporter() (importers.Configurable, error) {
	imp, err := s.registry.Get(csvmap.SourceID)
	if err != nil {
		return nil, err
	}
	c, ok := imp.(importers.Configurable)
	if !ok {
		return nil, importers.ErrUnknownImporter.With("id", csvmap.SourceID)
	}
	return c, nil
}

// parseMapped reads the file with the mapping; currency sets the minor units amounts are read in.
func (s *ImportService) parseMapped(data []byte, set ImportCSVSettings, profileID int64, currency string) (importers.Importer, importers.Statement, error) {
	imp, err := s.csvImporter()
	if err != nil {
		return nil, importers.Statement{}, err
	}
	raw, _ := json.Marshal(set.core(currency))
	st, err := imp.ParseWith(data, raw)
	if err != nil {
		return nil, importers.Statement{}, err
	}
	st.Info.ProfileID = profileID
	return imp, st, nil
}

// currencyOf is the currency of the account, or the ledger's main currency when none is chosen yet.
func (s *ImportService) currencyOf(ctx context.Context, q db.Querier, accountID int64) (string, error) {
	if accountID != 0 {
		if a, err := db.GetAccount(ctx, q, accountID); err == nil {
			return a.Currency, nil
		}
	}
	return db.LedgerCurrency(ctx, q)
}

// checkProfile refuses a profile id that is not saved (0 is "none").
func checkProfile(ctx context.Context, q db.Querier, id int64) error {
	if id == 0 {
		return nil
	}
	if _, err := db.GetImportProfile(ctx, q, id); err != nil {
		return importers.ErrProfileNotFound.With("id", id)
	}
	return nil
}

// mappingFor builds what the mapping step starts from for a file with no dedicated importer.
func (s *ImportService) mappingFor(ctx context.Context, q db.Querier, imp importers.Configurable, data []byte) (*ImportMapping, int64, error) {
	list, err := db.ListImportProfiles(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	out := &ImportMapping{Profiles: []ImportProfileInfo{}}
	var matched *ImportProfileInfo
	var matchedLast int64
	for _, p := range list {
		info, ok := profileDTO(p)
		if !ok {
			continue
		}
		out.Profiles = append(out.Profiles, info)
		if matched == nil && p.LayoutKey != "" && csvmap.LayoutKey(data, info.Settings.core("")) == p.LayoutKey {
			copyInfo := info
			matched, matchedLast = &copyInfo, p.LastAccountID
		}
	}
	if matched != nil {
		out.Settings, out.ProfileID = matched.Settings, matched.ID
		return out, matchedLast, nil
	}
	raw := imp.Sniff(data)
	if raw == nil {
		return nil, 0, csvmap.ErrNeedsMapping
	}
	var guess csvmap.Settings
	if err := json.Unmarshal(raw, &guess); err != nil {
		return nil, 0, err
	}
	out.Settings = settingsDTO(guess)
	return out, 0, nil
}

// ReadMapped reads a CSV file with the mapping the user confirmed, like Read does for a file a
// dedicated source recognizes. It fails with the csv_* codes naming the first line it cannot read.
func (s *ImportService) ReadMapped(req ImportMapRequest) (ImportFile, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportFile{}, err
	}
	ctx := context.Background()
	if err := checkProfile(ctx, conn, req.ProfileID); err != nil {
		return ImportFile{}, err
	}
	cur, err := s.currencyOf(ctx, conn, 0)
	if err != nil {
		return ImportFile{}, err
	}
	imp, st, err := s.parseMapped(req.Data, req.Settings, req.ProfileID, cur)
	if err != nil {
		return ImportFile{}, err
	}
	file := ImportFile{FileName: req.FileName, FileSHA256: fileHash(req.Data), Statement: statementInfo(imp, st)}
	if req.ProfileID != 0 {
		if p, err := db.GetImportProfile(ctx, conn, req.ProfileID); err == nil && p.LastAccountID != 0 {
			if a, err := db.GetAccount(ctx, conn, p.LastAccountID); err == nil && !a.Closed && !a.Placeholder {
				file.SuggestedAccountID = a.ID
			}
		}
	}
	return file, nil
}

// CSVPreview shows how a mapping reads the file: the raw cells after the skipped rows, and the
// first lines the mapping produces or the problem that stops it. It never fails for a bad mapping
// (that is the Problem); only an unreadable ledger fails.
func (s *ImportService) CSVPreview(req ImportCSVPreviewRequest) (ImportCSVPreview, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportCSVPreview{}, err
	}
	ctx := context.Background()
	cur, err := s.currencyOf(ctx, conn, 0)
	if err != nil {
		return ImportCSVPreview{}, err
	}
	set := req.Settings.core(cur)
	out := ImportCSVPreview{Header: []string{}, Rows: [][]string{}, Lines: []ImportCSVPreviewLine{}}
	// The raw cells are shown even while the mapping is incomplete, so the delimiter, encoding and
	// skips are made readable first.
	read := set
	if !slices.Contains(csvmap.Delimiters, read.Delimiter) {
		read.Delimiter = ","
	}
	if read.Encoding != csvmap.EncodingWindows1252 {
		read.Encoding = csvmap.EncodingUTF8
	}
	read.SkipStart, read.SkipEnd = max(read.SkipStart, 0), max(read.SkipEnd, 0)
	table, err := csvmap.ReadTable(req.Data, read)
	if err != nil {
		out.Problem = problemOf(err)
		return out, nil
	}
	out.Header = append(out.Header, table.Header...)
	out.Total = len(table.Rows)
	for i, r := range table.Rows {
		out.Columns = max(out.Columns, len(r.Cells))
		if i < previewRows {
			out.Rows = append(out.Rows, r.Cells)
		}
	}
	out.Columns = max(out.Columns, len(table.Header))
	st, err := csvmap.Parse(req.Data, set)
	if err != nil {
		out.Problem = problemOf(err)
		return out, nil
	}
	rows := table.Rows
	for i, l := range st.Lines {
		if i >= previewRows {
			break
		}
		out.Lines = append(out.Lines, ImportCSVPreviewLine{
			Line: rows[i].Line, Date: l.Date, Time: l.Time, Amount: l.Amount, Description: l.Description, ExternalID: l.ExternalID,
		})
	}
	return out, nil
}

func problemOf(err error) *ImportCSVProblem {
	var e *errs.Error
	if errors.As(err, &e) {
		params := e.Params
		if params == nil {
			params = map[string]any{}
		}
		return &ImportCSVProblem{Code: e.Code, Params: params}
	}
	return &ImportCSVProblem{Code: "internal_error", Params: map[string]any{}}
}

// Profiles lists the saved column mappings by name.
func (s *ImportService) Profiles() ([]ImportProfileInfo, error) {
	conn, err := s.session.DB()
	if err != nil {
		return nil, err
	}
	list, err := db.ListImportProfiles(context.Background(), conn)
	if err != nil {
		return nil, err
	}
	out := make([]ImportProfileInfo, 0, len(list))
	for _, p := range list {
		if info, ok := profileDTO(p); ok {
			out = append(out, info)
		}
	}
	return out, nil
}

// SaveProfile creates a profile (ID 0) or replaces an existing one's name and mapping. The mapping
// must be valid; Data identifies the layout the profile is suggested for. It fails with
// "import_profile_name_empty", "import_profile_name_taken" or "import_profile_not_found".
func (s *ImportService) SaveProfile(req ImportProfileSave) (ImportProfileInfo, error) {
	conn, err := s.session.DB()
	if err != nil {
		return ImportProfileInfo{}, err
	}
	ctx := context.Background()
	set := req.Settings.core("")
	if err := set.Validate(); err != nil {
		return ImportProfileInfo{}, err
	}
	raw, _ := json.Marshal(set)
	p := db.ImportProfile{ID: req.ID, Name: req.Name, Settings: string(raw), LayoutKey: csvmap.LayoutKey(req.Data, set)}
	if req.ID != 0 {
		old, err := db.GetImportProfile(ctx, conn, req.ID)
		if err != nil {
			return ImportProfileInfo{}, importers.ErrProfileNotFound.With("id", req.ID)
		}
		p.LastAccountID = old.LastAccountID
	}
	id, err := importers.SaveProfile(ctx, conn, p)
	if err != nil {
		return ImportProfileInfo{}, err
	}
	saved, err := db.GetImportProfile(ctx, conn, id)
	if err != nil {
		return ImportProfileInfo{}, err
	}
	info, _ := profileDTO(saved)
	return info, nil
}

// RenameProfile changes a profile's name ("import_profile_name_empty", "import_profile_name_taken",
// "import_profile_not_found").
func (s *ImportService) RenameProfile(id int64, name string) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return importers.RenameProfile(context.Background(), conn, id, name)
}

// DeleteProfile removes a profile; the batches it imported stay.
func (s *ImportService) DeleteProfile(id int64) error {
	conn, err := s.session.DB()
	if err != nil {
		return err
	}
	return importers.DeleteProfile(context.Background(), conn, id)
}
