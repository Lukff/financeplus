package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// installerDir holds the NSIS script; makensis runs there, where its includes are.
const installerDir = "build/windows/nsis"

// installerSuffix ends the name of every Windows installer.
const installerSuffix = "-installer.exe"

// installerName is the published file name of the Windows installer.
func installerName(version, goarch string) string {
	return fmt.Sprintf("%s-%s-windows-%s%s", appName, version, goarch, installerSuffix)
}

// installerZip is the archive an installer is published beside.
func installerZip(installer string) string {
	return strings.TrimSuffix(installer, installerSuffix) + ".zip"
}

// buildInstaller compiles the NSIS installer of the built Windows binary into dist, carrying the same
// license files as the archive.
func buildInstaller(bin, dist, version, goarch string, license []byte, notices string) (path string, err error) {
	if goarch != "amd64" && goarch != "arm64" {
		return "", fmt.Errorf("no installer for %s", goarch)
	}
	compiler, err := findMakensis()
	if err != nil {
		return "", err
	}
	// Outside the tree: a file left in it would stamp a later build as modified.
	staging, err := os.MkdirTemp("", appName+"-installer-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(staging)) }()
	for name, data := range map[string][]byte{licenseFile: license, noticesFile: []byte(notices)} {
		if err := os.WriteFile(filepath.Join(staging, name), data, 0o644); err != nil {
			return "", err
		}
	}
	binary, err := filepath.Abs(filepath.Join(bin, binaryName("windows")))
	if err != nil {
		return "", err
	}
	path = filepath.Join(dist, installerName(version, goarch))
	out, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	cmd := exec.Command(compiler,
		"-V2",
		"-DINFO_PRODUCTVERSION="+version,
		"-DARG_WAILS_"+strings.ToUpper(goarch)+"_BINARY="+binary,
		"-DARG_LICENSE_DIR="+staging,
		"-DARG_OUTFILE="+out,
		"project.nsi")
	cmd.Dir = installerDir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("makensis: %w", err)
	}
	return path, nil
}

// findMakensis looks on PATH and then where the NSIS setup installs, which does not change PATH.
func findMakensis() (string, error) {
	if path, err := exec.LookPath("makensis"); err == nil {
		return path, nil
	}
	if programs := os.Getenv("ProgramFiles(x86)"); programs != "" {
		path := filepath.Join(programs, "NSIS", "makensis.exe")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.New("makensis not found: install NSIS 3 to build the Windows installer")
}
