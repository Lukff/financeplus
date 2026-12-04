// Command release does the parts of a release that the workflow must not hold as shell: checking
// the tag, packaging the built binary, refusing anything else inside the archives, checksums and
// release notes.
//
//	go run ./tools/release check-tag vX.Y.Z   the tag must be v + the VERSION file
//	go run ./tools/release package            archive bin/financeplus(.exe) and the licenses into dist/,
//	                                          on Windows also the installer (needs NSIS), on Linux
//	                                          also the Debian package (needs the Wails CLI)
//	go run ./tools/release verify             every archive in dist/ holds only those files, and each
//	                                          has its installer or package
//	go run ./tools/release checksums          write dist/SHA256SUMS
//	go run ./tools/release notes vX.Y.Z       print the release notes of that tag
package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const (
	appName = "financeplus"
	binDir  = "bin"
	distDir = "dist"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: release check-tag <tag> | package | verify | checksums | notes <tag>")
	}
	version, err := readVersion("VERSION")
	if err != nil {
		return err
	}
	tag := ""
	if len(args) > 1 {
		tag = args[1]
	}
	switch args[0] {
	case "check-tag":
		return checkTag(tag, version)
	case "package":
		license, err := os.ReadFile(licenseFile)
		if err != nil {
			return err
		}
		notices, err := thirdPartyNotices()
		if err != nil {
			return err
		}
		path, err := packageBinary(binDir, distDir, version, runtime.GOOS, runtime.GOARCH, license, notices)
		if err != nil {
			return err
		}
		fmt.Println(path)
		if runtime.GOOS == "windows" {
			installer, err := buildInstaller(binDir, distDir, version, runtime.GOARCH, license, notices)
			if err != nil {
				return err
			}
			fmt.Println(installer)
		}
		if runtime.GOOS == "linux" {
			deb, err := buildDeb(binDir, distDir, version, runtime.GOARCH, license, notices)
			if err != nil {
				return err
			}
			fmt.Println(deb)
		}
		return verifyDir(distDir)
	case "verify":
		return verifyDir(distDir)
	case "checksums":
		return writeChecksums(distDir)
	case "notes":
		if err := checkTag(tag, version); err != nil {
			return err
		}
		previous, subjects, err := history(tag)
		if err != nil {
			return err
		}
		fmt.Print(renderNotes(version, previous, subjects))
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func readVersion(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// checkTag refuses a tag that does not name the version the build will carry.
func checkTag(tag, version string) error {
	if tag != "v"+version {
		return fmt.Errorf("tag %q does not match VERSION %q (expected %q)", tag, version, "v"+version)
	}
	return nil
}

// history returns the tag before tag (empty for the first release) and the commit subjects since it.
// The first release lists nothing: the whole development history is not release notes.
func history(tag string) (string, []string, error) {
	out, err := exec.Command("git", "tag", "--list", "v*", "--merged", tag, "--sort=-v:refname").Output()
	if err != nil {
		return "", nil, fmt.Errorf("git tag: %w", err)
	}
	previous := previousTag(strings.Fields(string(out)), tag)
	if previous == "" {
		return "", nil, nil
	}
	out, err = exec.Command("git", "log", "--no-merges", "--format=%s", previous+".."+tag).Output()
	if err != nil {
		return "", nil, fmt.Errorf("git log: %w", err)
	}
	var subjects []string
	for _, line := range strings.Split(string(out), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			subjects = append(subjects, s)
		}
	}
	return previous, subjects, nil
}

// previousTag picks the first tag after tag in a newest-first list.
func previousTag(newestFirst []string, tag string) string {
	for i, t := range newestFirst {
		if t == tag && i+1 < len(newestFirst) {
			return newestFirst[i+1]
		}
	}
	return ""
}
