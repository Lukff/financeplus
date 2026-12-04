package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// debConfig describes the Debian package; it names its files from the repository root.
const debConfig = "build/linux/nfpm/nfpm.yaml"

// debStaging is where the package finds the license files, beside the binary and ignored by git.
const debStaging = "linux-package"

// debSuffix ends the name of every Debian package.
const debSuffix = ".deb"

// debName is the published file name of the Debian package.
func debName(version, goarch string) string {
	return fmt.Sprintf("%s-%s-linux-%s%s", appName, version, goarch, debSuffix)
}

// debArchive is the archive a Debian package is published beside.
func debArchive(deb string) string {
	return strings.TrimSuffix(deb, debSuffix) + ".tar.gz"
}

// buildDeb packages the built Linux binary into dist, carrying the same license files as the
// archive. It uses the packager of the Wails CLI.
func buildDeb(bin, dist, version, goarch string, license []byte, notices string) (path string, err error) {
	compiler, err := exec.LookPath("wails3")
	if err != nil {
		return "", errors.New("wails3 not found on PATH: it builds the Debian package")
	}
	if err := checkGlibc(filepath.Join(bin, binaryName("linux")), debConfig); err != nil {
		return "", err
	}
	staging := filepath.Join(bin, debStaging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	for name, data := range map[string][]byte{licenseFile: license, noticesFile: []byte(notices)} {
		if err := os.WriteFile(filepath.Join(staging, name), data, 0o644); err != nil {
			return "", err
		}
	}
	// The packager picks the file name; an empty folder leaves only one to take.
	out, err := os.MkdirTemp("", appName+"-deb-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(out)) }()
	cmd := exec.Command(compiler, "tool", "package", "-name", appName, "-format", "deb", "-config", debConfig, "-out", out)
	cmd.Env = append(os.Environ(), "GOARCH="+goarch)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("wails3 tool package: %w", err)
	}
	built, err := filepath.Glob(filepath.Join(out, "*"+debSuffix))
	if err != nil || len(built) != 1 {
		return "", fmt.Errorf("wails3 tool package left %q, want one package", built)
	}
	data, err := os.ReadFile(built[0])
	if err != nil {
		return "", err
	}
	path = filepath.Join(dist, debName(version, goarch))
	return path, os.WriteFile(path, data, 0o644)
}
