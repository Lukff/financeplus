// Command docscheck keeps the docs and the commit workflow consistent. The same rules run
// in `go test ./...` (TestRepository) and in the git hooks of .githooks:
//
//	go run ./tools/docscheck check             every docs and layout rule on the repository
//	go run ./tools/docscheck commit-msg <file> the commit message rules of AGENTS.md
//	go run ./tools/docscheck pre-commit        the docs rules on the staged files, then check
//	go run ./tools/docscheck set-version X.Y.Z  write the release version into VERSION and the build files
//
// DOCSCHECK_SKIP_CHANGELOG=1 lets a typo-level fix of a decisions file through without a
// changelog row; use it only when the user agrees.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fail("usage: docscheck check | commit-msg <file> | pre-commit")
	}
	root, err := findRoot()
	if err != nil {
		fail(err.Error())
	}
	r := repo{root}
	switch os.Args[1] {
	case "check":
		os.Exit(report(r, nil))
	case "commit-msg":
		if len(os.Args) < 3 {
			fail("usage: docscheck commit-msg <file>")
		}
		b, err := os.ReadFile(os.Args[2])
		if err != nil {
			fail(err.Error())
		}
		if issues := checkCommitMessage(string(b)); len(issues) > 0 {
			printIssues("commit message refused", issues)
			os.Exit(1)
		}
	case "pre-commit":
		out, err := exec.Command("git", "diff", "--cached", "--name-only", "--diff-filter=ACMRD").Output()
		if err != nil {
			fail("git diff --cached: " + err.Error())
		}
		staged := strings.Fields(strings.ReplaceAll(string(out), "\r", ""))
		res := checkStaged(staged, os.Getenv("DOCSCHECK_SKIP_CHANGELOG") == "1")
		for _, w := range res.Warnings {
			fmt.Fprintln(os.Stderr, "docscheck warning: "+w.Message)
		}
		privacyIssues := checkPrivacyStaged(staged, func(f string) (string, error) {
			b, err := exec.Command("git", "show", ":"+f).Output()
			return string(b), err
		})
		os.Exit(report(r, append(res.Errors, privacyIssues...)))
	case "set-version":
		if len(os.Args) < 3 {
			fail("usage: docscheck set-version MAJOR.MINOR.PATCH")
		}
		if err := setVersion(root, os.Args[2]); err != nil {
			fail(err.Error())
		}
	case "coverage":
		os.Exit(runCoverage(root, os.Getenv("COVERAGE_WRITE") == "1"))
	default:
		fail("unknown command " + os.Args[1])
	}
}

func report(r repo, extra []Issue) int {
	issues, err := checkRepository(r)
	if err != nil {
		fail(err.Error())
	}
	issues = append(extra, issues...)
	if len(issues) == 0 {
		return 0
	}
	printIssues("docs consistency check failed", issues)
	return 1
}

func printIssues(title string, issues []Issue) {
	fmt.Fprintln(os.Stderr, "docscheck: "+title+":")
	for _, is := range issues {
		fmt.Fprintln(os.Stderr, "  - "+is.String())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "docscheck: "+msg)
	os.Exit(2)
}
