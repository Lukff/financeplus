package services

import (
	"slices"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/config"
)

// ComputerService holds the choices of this computer, kept outside any ledger.
type ComputerService struct{ dataDir string }

func NewComputerService(dataDir string) *ComputerService { return &ComputerService{dataDir: dataDir} }

// Locale returns the language chosen on this computer, or "" when none was.
func (s *ComputerService) Locale() (string, error) {
	settings, err := config.LoadSettings(s.dataDir)
	return settings.Locale, err
}

func (s *ComputerService) SetLocale(locale string) error {
	if !slices.Contains([]string{"pt-BR", "en"}, locale) {
		return bookkeeping.ErrPreferenceInvalid.With("key", bookkeeping.PrefLocale)
	}
	// A damaged file is replaced, keeping the network check off.
	settings, _ := config.LoadSettings(s.dataDir)
	settings.Locale = locale
	return config.SaveSettings(s.dataDir, settings)
}

// TextSize returns the text size chosen on this computer, or "" for the default.
func (s *ComputerService) TextSize() (string, error) {
	settings, err := config.LoadSettings(s.dataDir)
	return settings.TextSize, err
}

func (s *ComputerService) SetTextSize(size string) error {
	if !slices.Contains([]string{"small", "medium", "large"}, size) {
		return bookkeeping.ErrPreferenceInvalid.With("key", "text_size")
	}
	settings, _ := config.LoadSettings(s.dataDir)
	settings.TextSize = size
	return config.SaveSettings(s.dataDir, settings)
}
