package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	licenseFile = "LICENSE"
	noticesFile = "THIRD_PARTY_NOTICES.txt"
	fontLicense = "docs/design-system/fonts/OFL.txt"
	// Compiled into the interface by the build although it is a development dependency.
	paraglideDir = "frontend/node_modules/@inlang/paraglide-js"
)

// component is one piece of third-party code or material a released binary carries.
type component struct {
	name, version string
	texts         []string // the full license and notice texts
}

var licenseName = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice|unlicense)([-_.].*)?$`)

// licenseTexts reads the license and notice files lying directly in dir.
func licenseTexts(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, e := range entries {
		if e.IsDir() || !licenseName.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		texts = append(texts, strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")))
	}
	return texts, nil
}

// goComponents turns the "version|path|package dir|module dir" lines of go list into one component
// per module. Folders between a linked package and its module root count too: that is where code a
// module copied from elsewhere keeps its own license.
func goComponents(list string) ([]component, error) {
	byModule := map[string]*component{}
	seen := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		f := strings.Split(line, "|")
		if len(f) != 4 {
			return nil, fmt.Errorf("unexpected go list line %q", line)
		}
		version, path, dir, root := f[0], f[1], filepath.Clean(f[2]), filepath.Clean(f[3])
		c := byModule[path]
		if c == nil {
			c = &component{name: path, version: version}
			byModule[path] = c
		}
		for {
			if !seen[dir] {
				seen[dir] = true
				texts, err := licenseTexts(dir)
				if err != nil {
					return nil, err
				}
				c.texts = append(c.texts, texts...)
			}
			if dir == root || dir == filepath.Dir(dir) {
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	var out []component
	for _, c := range byModule {
		if len(c.texts) == 0 {
			return nil, fmt.Errorf("module %s has no license file", c.name)
		}
		slices.Sort(c.texts)
		c.texts = slices.Compact(c.texts)
		out = append(out, *c)
	}
	return out, nil
}

type npmPackage struct {
	Name     string   `json:"name"`
	Versions []string `json:"versions"`
	Paths    []string `json:"paths"`
	License  string   `json:"license"`
	Author   string   `json:"author"`
}

const mitText = `Permission is hereby granted, free of charge, to any person obtaining a copy of this software and
associated documentation files (the "Software"), to deal in the Software without restriction,
including without limitation the rights to use, copy, modify, merge, publish, distribute,
sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial
portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT
NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES
OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.`

// npmComponent reads one installed package. Some MIT packages publish no license file: the standard
// text then goes with the author their manifest declares.
func npmComponent(name, version, dir, license, author string) (component, error) {
	texts, err := licenseTexts(dir)
	if err != nil {
		return component{}, err
	}
	if len(texts) == 0 {
		if license != "MIT" || author == "" {
			return component{}, fmt.Errorf("package %s has no license file (declared: %q by %q)", name, license, author)
		}
		texts = []string{"MIT License\n\nCopyright (c) " + author + "\n\n" + mitText}
	}
	return component{name: name, version: version, texts: texts}, nil
}

// npmComponents reads the output of `pnpm licenses list --json`, grouped by license.
func npmComponents(data []byte) ([]component, error) {
	var groups map[string][]npmPackage
	if err := json.Unmarshal(data, &groups); err != nil {
		return nil, fmt.Errorf("pnpm licenses: %w", err)
	}
	var out []component
	for _, packages := range groups {
		for _, p := range packages {
			if len(p.Paths) != len(p.Versions) {
				return nil, fmt.Errorf("pnpm licenses: %s has %d paths for %d versions", p.Name, len(p.Paths), len(p.Versions))
			}
			for i, dir := range p.Paths {
				c, err := npmComponent(p.Name, p.Versions[i], dir, p.License, p.Author)
				if err != nil {
					return nil, err
				}
				out = append(out, c)
			}
		}
	}
	return out, nil
}

func renderThirdParty(components []component) string {
	slices.SortFunc(components, func(a, b component) int {
		return strings.Compare(a.name+" "+a.version, b.name+" "+b.version)
	})
	var b strings.Builder
	b.WriteString("FinancePlus includes the third-party software and material below, each under its own license.\n")
	b.WriteString("The license of FinancePlus itself is in the LICENSE file.\n")
	for _, c := range components {
		fmt.Fprintf(&b, "\n%s\n%s %s\n%s\n", strings.Repeat("=", 80), c.name, c.version, strings.Repeat("=", 80))
		for _, text := range c.texts {
			fmt.Fprintf(&b, "\n%s\n", text)
		}
	}
	return b.String()
}

func output(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// thirdPartyNotices gathers what the binary built on this machine carries: the Go modules linked
// into it and the Go runtime, the frontend packages and the font. It needs the frontend installed.
func thirdPartyNotices() (string, error) {
	list, err := output("go", "list", "-tags", "production", "-deps", "-f",
		"{{if .Module}}{{if not .Module.Main}}{{.Module.Version}}|{{.Module.Path}}|{{.Dir}}|{{.Module.Dir}}{{end}}{{end}}", ".")
	if err != nil {
		return "", err
	}
	components, err := goComponents(string(list))
	if err != nil {
		return "", err
	}

	env, err := output("go", "env", "GOROOT", "GOVERSION")
	if err != nil {
		return "", err
	}
	goroot, goversion, _ := strings.Cut(strings.TrimSpace(string(env)), "\n")
	std, err := licenseTexts(strings.TrimSpace(goroot))
	if err != nil || len(std) == 0 {
		return "", fmt.Errorf("license of the Go standard library in %s: %v", goroot, err)
	}
	components = append(components, component{name: "Go standard library and runtime", version: strings.TrimSpace(goversion), texts: std})

	data, err := output("pnpm", "--dir", "frontend", "licenses", "list", "--prod", "--json")
	if err != nil {
		return "", err
	}
	packages, err := npmComponents(data)
	if err != nil {
		return "", err
	}
	components = append(components, packages...)

	var manifest struct{ Name, Version, License string }
	raw, err := os.ReadFile(filepath.Join(paraglideDir, "package.json"))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	paraglide, err := npmComponent(manifest.Name, manifest.Version, paraglideDir, manifest.License, "")
	if err != nil {
		return "", err
	}
	font, err := os.ReadFile(fontLicense)
	if err != nil {
		return "", err
	}
	components = append(components, paraglide, component{
		name: "Manrope font", texts: []string{strings.TrimSpace(strings.ReplaceAll(string(font), "\r\n", "\n"))},
	})
	return renderThirdParty(components), nil
}
