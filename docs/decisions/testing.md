# Technical decisions: Testing

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

### End-to-end tests *(Decided, M1-S5)*

- `frontend/e2e/` holds Playwright tests that run the real frontend with the **in-memory mock
  bindings** (`VITE_MOCK_BINDINGS=1`; no Go, no window). `task e2e` runs them. The mock backend
  (`src/mocks/`) ports the Go rules each screen needs, so a flow such as "create account, enter an
  expense, see the balance change" runs end to end; tests start from a seed
  (`openLedger(page, { accounts, tags, entries })`) unless creating the data is the subject.
- Browser: Playwright's **bundled Chromium** (`pnpm exec playwright install chromium` once). Never the
  installed Edge or Chrome (`channel: "msedge"`/`"chrome"`): on Windows each launch of a branded
  browser with a fresh profile counts as a failed logon, and a parallel run locks the account.
  `PW_CHANNEL` stays empty.
- The mocks are a second implementation of the rules: they are for UI flows only. The Go tests stay
  the authority; a smoke suite against a real `wails3 dev` build can be added later.

## Testing

- `go test ./...` with table-driven tests; `go vet ./...` before committing.
- Ledger invariants covered by tests on every write path, plus the integrity check.
- Each importer tested against anonymized fixtures (real structure, fake data). No personal
  data committed. Real samples (OFX, CSV, XLSX, PDF) live only in the git-ignored
  `local/samples/`; `.gitignore` blocks `*.csv`, `*.xlsx` and `*.pdf`, with exceptions under
  `testdata/`.
- Sync tested with temp directories simulating two machines (normal send and receive, both
  changed, never-synced cases, half-synced or truncated file, wrong passphrase, schema newer than
  the app, another ledger's file, interrupted send, folder unreachable, refusal to send over a
  changed folder, clock skew); the harness is described in `backlog.md` (*M3 shared rules*).
- **Where a test belongs** *(Decided 12/11/2026, T12)*: pure logic (sentence building, routes, keys,
  colors, formatting, reducers) goes in **Vitest Node** (`*.test.ts` next to the module; if the logic sits
  inside a `.svelte` file, extract it to a `.ts` module first). **One design-system component** that needs a
  real browser (focus, the top layer, computed CSS or layout of that component) goes in **Vitest browser
  mode** (`*.browser.test.ts` next to the component), with a harness in `src/test/` when it needs a
  composition. Anything that involves **mock services, routing or several screens** goes in **E2E**
  (Playwright). Keep browser mode lean (about 10 to 15 tests): every browser test must fail when the
  behavior it guards is removed (break the component on purpose, see it fail, restore it), and it does not
  repeat what a Node test already checks. A regression that needs the real mouse sequence of the app
  (the menu "press inside" case that crashed WebView2) stays in E2E.
- **E2E tests with Playwright** *(Decided, from `financemin`)*: the Svelte frontend is built with
  the Wails bindings replaced by a **mocked bindings module** (in-memory fake of the services) into
  `frontend/.e2e-dist` and served by `vite preview` (about 28 requests per page instead of ~420 on the
  dev server); `E2E_DEV=1` runs the Vite dev server instead, for debugging, and `E2E_PORT` gives
  parallel runs their own port. It covers the main flows (account creation, entry forms, import
  review, batch edit, budgets). The Go side is covered by its own tests; a small
  smoke suite against a real `wails3 dev` build can be added later if needed. The run is capped at
  **4 parallel workers** (`workers` in `frontend/playwright.config.ts`, overridable with the
  `PW_WORKERS` environment variable) instead of Playwright's default of half the logical cores, to
  keep the machine usable while the suite runs. **Tracing is off by default** (`trace` in the
  config): recording a trace for every test writes thousands of small artifact files under
  `frontend/test-results/`, which made the run noticeably slower; `PW_TRACE=retain-on-failure`
  turns it back on when a failure needs debugging.
