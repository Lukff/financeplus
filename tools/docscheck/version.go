package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// versionFile holds the one release version; every file in versionSites repeats it for a tool that
// cannot read it (Wails, NSIS, nfpm, MSIX, Info.plist). `docscheck set-version` rewrites them all.
const versionFile = "VERSION"

var versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// versionSite is one place a version is written: the first match of re has the value in group 1,
// and the value is the version followed by suffix (MSIX wants four numbers).
type versionSite struct {
	file   string
	re     *regexp.Regexp
	suffix string
}

var versionSites = []versionSite{
	{"build/config.yml", regexp.MustCompile(`(?m)^  version: "([^"]*)"`), ""},
	{"build/windows/info.json", regexp.MustCompile(`"file_version": "([^"]*)"`), ""},
	{"build/windows/info.json", regexp.MustCompile(`"ProductVersion": "([^"]*)"`), ""},
	{"build/windows/wails.exe.manifest", regexp.MustCompile(`name="com\.financeplus\.app" version="([^"]*)"`), ""},
	{"build/windows/nsis/wails_tools.nsh", regexp.MustCompile(`!define INFO_PRODUCTVERSION "([^"]*)"`), ""},
	{"build/linux/nfpm/nfpm.yaml", regexp.MustCompile(`(?m)^version: "([^"]*)"`), ""},
	{"build/darwin/Info.plist", regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`), ""},
	{"build/darwin/Info.plist", regexp.MustCompile(`<key>CFBundleVersion</key>\s*<string>([^<]*)</string>`), ""},
	{"build/windows/msix/app_manifest.xml", regexp.MustCompile(`\sVersion="([^"]*)"`), ".0"},
	{"build/windows/msix/template.xml", regexp.MustCompile(`\sVersion="([^"]*)"`), ".0"},
}

// checkVersionFiles finds the files whose version differs from VERSION (rule version-files).
func checkVersionFiles(read func(string) (string, error)) []Issue {
	raw, err := read(versionFile)
	if err != nil {
		return []Issue{{Rule: "version-files", File: versionFile, Message: err.Error()}}
	}
	version := strings.TrimSpace(raw)
	if !versionPattern.MatchString(version) {
		return []Issue{{Rule: "version-files", File: versionFile, Value: version, Message: "must be MAJOR.MINOR.PATCH (for example 0.2.0)"}}
	}
	var issues []Issue
	for _, site := range versionSites {
		content, err := read(site.file)
		if err != nil {
			issues = append(issues, Issue{Rule: "version-files", File: site.file, Message: err.Error()})
			continue
		}
		m := site.re.FindStringSubmatch(content)
		switch {
		case m == nil:
			issues = append(issues, Issue{Rule: "version-files", File: site.file, Value: site.re.String(), Message: "the version is not where docscheck looks (update versionSites)"})
		case m[1] != version+site.suffix:
			issues = append(issues, Issue{Rule: "version-files", File: site.file, Value: m[1], Message: fmt.Sprintf("is %q, VERSION says %q (run: task version:set -- %s)", m[1], version+site.suffix, version)})
		}
	}
	return issues
}

// setVersion writes version into VERSION and every versionSite, touching a file only when it changes.
func setVersion(root, version string) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("%q is not MAJOR.MINOR.PATCH", version)
	}
	write := func(name, content string) error {
		return os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(content), 0o644)
	}
	if err := write(versionFile, version+"\n"); err != nil {
		return err
	}
	byFile := map[string][]versionSite{}
	var order []string
	for _, site := range versionSites {
		if _, seen := byFile[site.file]; !seen {
			order = append(order, site.file)
		}
		byFile[site.file] = append(byFile[site.file], site)
	}
	for _, name := range order {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		content := string(b)
		for _, site := range byFile[name] {
			loc := site.re.FindStringSubmatchIndex(content)
			if loc == nil {
				return fmt.Errorf("%s: no version found for %s", name, site.re)
			}
			content = content[:loc[2]] + version + site.suffix + content[loc[3]:]
		}
		if content != string(b) {
			if err := write(name, content); err != nil {
				return err
			}
		}
	}
	return nil
}

// vcsTaskfiles are the stock Wails build files whose production flags must let Go stamp the commit
// and its time into the binary (the About card reads them). `wails3 update build-assets` can bring
// `-buildvcs=false` back; this rule catches it.
var vcsTaskfiles = []string{"build/windows/Taskfile.yml", "build/linux/Taskfile.yml", "build/darwin/Taskfile.yml"}

// checkVCSStamp finds production builds that switch the VCS stamp off (rule vcs-stamp).
func checkVCSStamp(read func(string) (string, error)) []Issue {
	var issues []Issue
	for _, name := range vcsTaskfiles {
		content, err := read(name)
		if err != nil {
			issues = append(issues, Issue{Rule: "vcs-stamp", File: name, Message: err.Error()})
			continue
		}
		if strings.Contains(content, "-trimpath -buildvcs=false") {
			issues = append(issues, Issue{Rule: "vcs-stamp", File: name, Message: "production flags have -buildvcs=false: the binary would carry no commit or build date"})
		}
	}
	return issues
}
