---
name: window-check
description: Check a change by hand in the real app window, on a throwaway profile with invented data. Use when the user asks to try or verify something in the real window or on their machine, or when a story needs a check the mock build cannot give (WebView2, native dialogs, window size, files on disk).
---

# Check in the real window

Windows only. The one danger is touching the user's own profiles: the app keeps its data under
`%LOCALAPPDATA%\FinancePlus`, so every run here points `LOCALAPPDATA` at a folder of the check.

## Steps

1. **List what to check** first: one line per behavior, with the expected result. Every line ends the
   check as passed, failed or not tried.
2. **Prepare** (Bash, repository root; `local/` is git-ignored):

   ```bash
   tasklist //FI "IMAGENAME eq financeplus.exe"   # one already running would take the launch
   wails3 build
   root=$(pwd -W)
   go run ./tools/seed -data "$root/local/check/data/FinancePlus"
   mkdir -p local/check/files && cp testdata/importers/ofx/nubank-account.ofx local/check/files/
   LOCALAPPDATA="$root/local/check/data" nohup ./bin/financeplus.exe > local/check/app.log 2>&1 &
   ```

   Copy only the sample files the check needs, always from `testdata/`.
3. **Drive** with computer-use: `request_access` for `financeplus.exe` (if it is not found, the
   window is still opening: ask again), then `open_application`.
   - The profile list must show only "Teste". Anything else: close the app and stop.
   - Minimum size: drag the bottom-right corner inwards; the window stops at 960 × 600.
   - Native file dialog: type the full path, then press Return as its own action.
4. **Confirm what was saved** when the screen cannot show it: close the app and query the profile's
   `.db` under `local/check/data`.
5. **Close and clean**: `taskkill //F //IM financeplus.exe`, `rm -rf local/check`.
6. **Record** in `docs/backlog.md`: what was seen, at which size and date, stays in the story or in
   *Open checks*; what was not tried stays open. Report the same to the user, failures first.

A fix made during the check needs a new `wails3 build` and another look: an automated test does not
replace what was meant to be seen in the window.
