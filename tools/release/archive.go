package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const checksumsFile = "SHA256SUMS"

// binaryName is the executable inside an archive of goos.
func binaryName(goos string) string {
	if goos == "windows" {
		return appName + ".exe"
	}
	return appName
}

// archiveName is the published file name: zip for Windows, tar.gz elsewhere (it keeps the
// executable bit).
func archiveName(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("%s-%s-%s-%s%s", appName, version, goos, goarch, ext)
}

type archiveEntry struct {
	name string
	mode int64
	data []byte
}

// allowed is everything an archive of goos holds.
func allowed(goos string) []string {
	return []string{licenseFile, noticesFile, binaryName(goos)}
}

// packageBinary archives the built binary under dist with the license of the app and the notices of
// what it carries, and nothing else.
func packageBinary(bin, dist, version, goos, goarch string, license []byte, notices string) (string, error) {
	name := binaryName(goos)
	data, err := os.ReadFile(filepath.Join(bin, name))
	if err != nil {
		return "", fmt.Errorf("read the built binary (run task build first): %w", err)
	}
	if err := os.MkdirAll(dist, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dist, archiveName(version, goos, goarch))
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	write := writeTarGz
	if goos == "windows" {
		write = writeZip
	}
	files := []archiveEntry{{name, 0o755, data}, {licenseFile, 0o644, license}, {noticesFile, 0o644, []byte(notices)}}
	if err := errors.Join(write(f, files), f.Close()); err != nil {
		return "", err
	}
	return path, nil
}

func writeZip(w io.Writer, files []archiveEntry) error {
	z := zip.NewWriter(w)
	for _, file := range files {
		entry, err := z.Create(file.name)
		if err != nil {
			return err
		}
		if _, err := entry.Write(file.data); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeTarGz(w io.Writer, files []archiveEntry) error {
	gz := gzip.NewWriter(w)
	t := tar.NewWriter(gz)
	for _, file := range files {
		header := &tar.Header{Name: file.name, Mode: file.mode, Size: int64(len(file.data)), Typeflag: tar.TypeReg}
		if err := t.WriteHeader(header); err != nil {
			return err
		}
		if _, err := t.Write(file.data); err != nil {
			return err
		}
	}
	return errors.Join(t.Close(), gz.Close())
}

// published lists the files of dist that a release carries, sorted: archives and the Windows
// installers and Debian packages beside them.
func published(dist string) (archives, installers []string, err error) {
	entries, err := os.ReadDir(dist)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		switch name := e.Name(); {
		case strings.HasSuffix(name, ".zip"), strings.HasSuffix(name, ".tar.gz"):
			archives = append(archives, name)
		case strings.HasSuffix(name, ".exe"), strings.HasSuffix(name, debSuffix):
			installers = append(installers, name)
		}
	}
	sort.Strings(archives)
	sort.Strings(installers)
	if len(archives) == 0 {
		return nil, nil, fmt.Errorf("no archive in %s", dist)
	}
	return archives, installers, nil
}

// entries lists the paths inside one archive.
func entries(path string) ([]string, error) {
	if strings.HasSuffix(path, ".zip") {
		z, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		var names []string
		for _, f := range z.File {
			names = append(names, f.Name)
		}
		return names, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	t := tar.NewReader(gz)
	var names []string
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		names = append(names, h.Name)
	}
}

// verifyDir refuses any archive that holds anything but the binary and its license files, so no
// ledger, sample or local file can ride along in a release, and none ships without the notices.
// Each Windows archive comes with its installer and each Linux one with its Debian package, and
// there is no other executable or package.
func verifyDir(dist string) error {
	names, installers, err := published(dist)
	if err != nil {
		return err
	}
	for _, name := range installers {
		var archive string
		switch {
		case strings.HasSuffix(name, installerSuffix):
			archive = installerZip(name)
		case strings.HasSuffix(name, debSuffix):
			archive = debArchive(name)
		}
		if !slices.Contains(names, archive) {
			return fmt.Errorf("%s: not the installer or package of an archive in %s", name, dist)
		}
	}
	for _, name := range names {
		goos, base, suffix := "linux", strings.TrimSuffix(name, ".tar.gz"), debSuffix
		if strings.HasSuffix(name, ".zip") {
			goos, base, suffix = "windows", strings.TrimSuffix(name, ".zip"), installerSuffix
		}
		if !slices.Contains(installers, base+suffix) {
			return fmt.Errorf("%s: no %s beside it", name, base+suffix)
		}
		got, err := entries(filepath.Join(dist, name))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		slices.Sort(got)
		want := allowed(goos)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			return fmt.Errorf("%s: holds %q, want exactly %q", name, got, want)
		}
	}
	return nil
}

// writeChecksums writes dist/SHA256SUMS in the format `sha256sum -c` reads.
func writeChecksums(dist string) error {
	if err := verifyDir(dist); err != nil {
		return err
	}
	names, installers, err := published(dist)
	if err != nil {
		return err
	}
	names = append(names, installers...)
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dist, name))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	return os.WriteFile(filepath.Join(dist, checksumsFile), []byte(b.String()), 0o644)
}
