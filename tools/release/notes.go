package main

import (
	"fmt"
	"strings"
)

// noteSections are the commit types listed in the notes, in order; other types (docs, test, ci,
// chore, refactor) do not change what the app does.
var noteSections = []struct{ prefix, title string }{
	{"feat: ", "New"},
	{"fix: ", "Fixed"},
}

const warning = `> **Unsigned executables.** The builds are not code-signed: Windows SmartScreen warns before
> running them ("More info" then "Run anyway"). Check the download against ` + "`SHA256SUMS`" + ` first.
>
> **Requirements:** Windows 10 or 11 with the WebView2 runtime; Linux x86-64 with GTK 4 and
> WebKitGTK 6.0 (Ubuntu 24.04 or Debian 13 and later). macOS is not built.
`

// renderNotes builds the release notes from the commit subjects since previous.
func renderNotes(version, previous string, subjects []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## FinancePlus %s\n\n%s", version, warning)
	if previous == "" {
		b.WriteString("\nFirst release.\n")
		return b.String()
	}
	listed := 0
	for _, section := range noteSections {
		var items []string
		for _, s := range subjects {
			if rest, ok := strings.CutPrefix(s, section.prefix); ok {
				items = append(items, "- "+rest)
			}
		}
		if len(items) > 0 {
			fmt.Fprintf(&b, "\n### %s\n\n%s\n", section.title, strings.Join(items, "\n"))
			listed += len(items)
		}
	}
	if listed == 0 {
		fmt.Fprintf(&b, "\nNo changes to the app since %s.\n", previous)
	}
	return b.String()
}
