package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func versionReader(version string, override map[string]string) func(string) (string, error) {
	files := map[string]string{
		"VERSION":                             version + "\n",
		"build/config.yml":                    "info:\n  version: \"" + version + "\" # The application version\n",
		"build/windows/nsis/wails_tools.nsh":  `!define INFO_PRODUCTVERSION "` + version + `"`,
		"build/windows/info.json":             `{"fixed": {"file_version": "` + version + `"}, "info": {"0000": {"ProductVersion": "` + version + `"}}}`,
		"build/linux/nfpm/nfpm.yaml":          "name: x\nversion: \"" + version + "\"\n",
		"build/darwin/Info.plist":             "<key>CFBundleShortVersionString</key>\n\t\t<string>" + version + "</string>\n<key>CFBundleVersion</key>\n\t\t<string>" + version + "</string>",
		"build/windows/msix/app_manifest.xml": "<Identity\n    Version=\"" + version + ".0\" />\n<T MinVersion=\"10.0.1.0\" />",
		"build/windows/msix/template.xml":     "<Identity\n        Version=\"" + version + ".0\"\n/>",
		"build/windows/wails.exe.manifest":    "<assemblyIdentity name=\"com.financeplus.app\" version=\"" + version + "\"/>",
	}
	for k, v := range override {
		files[k] = v
	}
	return func(name string) (string, error) {
		if c, ok := files[name]; ok {
			return c, nil
		}
		return "", errors.New("missing " + name)
	}
}

func TestCheckVersionFiles(t *testing.T) {
	tests := []struct {
		name     string
		override map[string]string
		want     int
		contains string
	}{
		{"all agree", nil, 0, ""},
		{"one file differs", map[string]string{"build/linux/nfpm/nfpm.yaml": "version: \"0.0.9\"\n"}, 1, "nfpm.yaml"},
		{"msix needs four numbers", map[string]string{"build/windows/msix/template.xml": "<I\n Version=\"1.2.3\"/>"}, 1, "template.xml"},
		{"version not found", map[string]string{"build/config.yml": "info: {}\n"}, 1, "build/config.yml"},
		{"bad VERSION", map[string]string{"VERSION": "1.2\n"}, 1, "MAJOR.MINOR.PATCH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issues := checkVersionFiles(versionReader("1.2.3", tt.override))
			if len(issues) != tt.want {
				t.Fatalf("got %d issues, want %d: %v", len(issues), tt.want, issues)
			}
			if tt.contains != "" && !strings.Contains(issues[0].String(), tt.contains) {
				t.Errorf("issue %q does not mention %q", issues[0].String(), tt.contains)
			}
		})
	}
}

func TestSetVersionRewritesEveryFile(t *testing.T) {
	root := t.TempDir()
	read := versionReader("0.1.0", nil)
	names := []string{versionFile}
	for _, s := range versionSites {
		names = append(names, s.file)
	}
	for _, name := range names {
		c, _ := read(name)
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := setVersion(root, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	disk := func(name string) (string, error) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		return string(b), err
	}
	if issues := checkVersionFiles(disk); len(issues) != 0 {
		t.Fatalf("after set-version: %v", issues)
	}
	if got, _ := disk("VERSION"); got != "0.2.0\n" {
		t.Errorf("VERSION = %q", got)
	}
	if got, _ := disk("build/windows/msix/app_manifest.xml"); !strings.Contains(got, `Version="0.2.0.0"`) || !strings.Contains(got, `MinVersion="10.0.1.0"`) {
		t.Errorf("msix manifest = %q", got)
	}
	if err := setVersion(root, "v1"); err == nil {
		t.Error("setVersion accepted a bad version")
	}
}

func TestCheckVCSStamp(t *testing.T) {
	files := map[string]string{}
	for _, name := range vcsTaskfiles {
		files[name] = "BUILD_FLAGS: '-tags production -trimpath -ldflags=\"-w -s\"'"
	}
	read := func(name string) (string, error) {
		if c, ok := files[name]; ok {
			return c, nil
		}
		return "", errors.New("missing " + name)
	}
	if issues := checkVCSStamp(read); len(issues) != 0 {
		t.Fatalf("clean files: %v", issues)
	}
	files["build/linux/Taskfile.yml"] = "BUILD_FLAGS: '-tags production -trimpath -buildvcs=false -ldflags=x'"
	issues := checkVCSStamp(read)
	if len(issues) != 1 || issues[0].File != "build/linux/Taskfile.yml" {
		t.Fatalf("want one issue on the linux Taskfile, got %v", issues)
	}
}
