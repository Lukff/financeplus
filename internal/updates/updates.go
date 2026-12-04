// Package updates asks whether a newer release of the app has been published. It makes the app's
// only request about itself, to the public GitHub API, and sends nothing about the user or the
// ledgers. It never downloads or installs anything.
package updates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"financeplus/internal/buildinfo"
	"financeplus/internal/errs"
)

// ErrUnavailable means the check could not be done: offline, GitHub unavailable, or an answer
// that cannot be read. The cause is for the log.
var ErrUnavailable = errs.New("update_unavailable")

const (
	// LatestURL answers with the newest published release; drafts and prereleases never count.
	LatestURL = "https://api.github.com/repos/Lukff/financeplus/releases/latest"
	// releasePage is built here, so an answer from the network never chooses what gets opened.
	releasePage = "https://github.com/Lukff/financeplus/releases/tag/v"

	timeout = 10 * time.Second
	maxBody = 1 << 20
)

// Result is what a check found.
type Result struct {
	// Newer is true when Version is later than the running one.
	Newer bool
	// Version is the latest published release, MAJOR.MINOR.PATCH.
	Version string
}

// Checker asks URL for the latest release.
type Checker struct {
	Client *http.Client
	URL    string
}

// NewChecker returns a checker of the published releases.
func NewChecker() *Checker {
	return &Checker{Client: &http.Client{Timeout: timeout}, URL: LatestURL}
}

// Check compares current (MAJOR.MINOR.PATCH) with the latest published release. Every failure
// is ErrUnavailable.
func (c *Checker) Check(ctx context.Context, current string) (Result, error) {
	latest, err := c.latest(ctx)
	if err != nil {
		return Result{}, ErrUnavailable.Wrap(err)
	}
	order, err := compare(latest, current)
	if err != nil {
		return Result{}, ErrUnavailable.Wrap(err)
	}
	return Result{Newer: order > 0, Version: latest}, nil
}

// ReleasePage is the web page of a release. It reports false for anything but MAJOR.MINOR.PATCH.
func ReleasePage(version string) (string, bool) {
	if !buildinfo.ValidVersion(version) {
		return "", false
	}
	return releasePage + version, true
}

func (c *Checker) latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return "", err
	}
	// GitHub refuses a request without an agent; the name alone says nothing about the machine.
	req.Header.Set("User-Agent", "FinancePlus")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("latest release: status %d", res.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&release); err != nil {
		return "", fmt.Errorf("latest release: %w", err)
	}
	if release.Draft || release.Prerelease {
		return "", fmt.Errorf("latest release %q is a draft or prerelease", release.Tag)
	}
	version, ok := strings.CutPrefix(release.Tag, "v")
	if !ok || !buildinfo.ValidVersion(version) {
		return "", fmt.Errorf("latest release: unexpected tag %q", release.Tag)
	}
	return version, nil
}

var parts = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// compare returns -1, 0 or 1 as a is earlier than, equal to or later than b.
func compare(a, b string) (int, error) {
	x, y := parts.FindStringSubmatch(a), parts.FindStringSubmatch(b)
	if x == nil || y == nil {
		return 0, fmt.Errorf("compare versions %q and %q", a, b)
	}
	for i := 1; i <= 3; i++ {
		m, err := strconv.Atoi(x[i])
		if err != nil {
			return 0, err
		}
		n, err := strconv.Atoi(y[i])
		if err != nil {
			return 0, err
		}
		switch {
		case m < n:
			return -1, nil
		case m > n:
			return 1, nil
		}
	}
	return 0, nil
}
