# M8: The app's own title bar

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S4 were built on 27/11/2026; the TitleBar look was approved by the user and published to the Pomar the same day. Checked in the real Windows window and, for Linux, in WSLg. Still open, kept in *Open checks*: resizing the Windows window by its edges, closing with unsent changes, and snapping and the window menu on a real Linux desktop.
> Story IDs (for example `M8-S1`) stay valid.


**Goal:** replace the native Windows title bar with one drawn by the app, in the Pomar look and
following the theme, without losing anything the native bar gives (drag, double-click to maximize,
Windows 11 Snap Layouts, resize edges, the system menu, a screen reader name for each control).

**Status:** drafted 27/11/2026 from the Ideas list (priority 1 set by the user on 26/11/2026);
S1 to S4 done 27/11/2026; the Linux window and two Windows window checks are in Open checks.

**What the pinned Wails (`v3.0.0-alpha2.117`) gives, checked in its source on 27/11/2026:**
- `Frameless: true` keeps the Windows shadow and rounded corners
  (`Windows.DisableFramelessWindowDecorations` stays false) and the resize edges.
- The runtime's CSS property `--wails-non-client-region: caption | minimize | maximize | close`
  marks drag and button areas. With `Windows.NonClientRegionSupport` and
  `Windows.WebView2CompositionHosting`, WebView2 answers them as real `HTCAPTION` / `HTMAXBUTTON`
  areas, so the Snap Layouts flyout opens over the custom maximize button.
- macOS: `Mac.TitleBar` (`MacTitleBarHidden*`) hides the title bar and keeps the traffic lights.
- Linux: frameless GTK windows lose the window manager's decorations; resize and drag rely on the
  runtime. Not checked yet.

**Decided with the user (27/11/2026):**
1. **What the bar holds:** the app mark ("FinancePlus" with its square mark) on the left; in the
   center of the window a discreet command box that opens the command bar (UX5), like VS Code's
   Command Center (thin `line` outline, no fill, centered icon and text, the shortcut in effect);
   window controls on the right. The ledger name stays in the sidebar and in the window title
   ("FinancePlus · <ledger>"). No command without an open ledger.
2. **Look:** 36 px, same `bg` as the page, no divider; thin SVG window glyphs (not a system font,
   so Linux draws them too), close in `negative` on hover. Studied with screenshots (variants with a
   left-aligned command, a floating pill and a Slack-like filled box were turned down).

3. **macOS** (decided 27/11/2026): keeps the native title bar; no Mac to test on.
4. **Linux** (decided 27/11/2026): our bar too, frameless; the Wails runtime drags
   (`--wails-draggable`) and resizes from the edges, the app handles the double-click. Checked by
   the user on a real Linux machine (Open checks).

**Stories:**

- [x] **M8-S1: Frameless window spike (Windows).** *Done 27/11/2026: works; results in
  `docs/decisions/frontend.md` (Window and title bar). Edge resize, the close prompt with unsent
  changes and Linux are in Open checks / S4.* Turn on `Frameless`, `NonClientRegionSupport`
  and `WebView2CompositionHosting` behind the current UI with a throwaway 36 px bar, and check in
  the real window: drag; double-click maximizes and restores; Snap Layouts over maximize; Win+arrow
  snapping; resize on all edges and corners; Alt+Space system menu; shadow and rounded corners;
  maximized window not clipped at the top; min size 960 × 600 kept; the close request still goes
  through the frontend (unsent changes prompt, `closeRetryWindow`); single instance still focuses
  the window; dialogs and the top layer (`fp-menu`, popovers) are not covered by the bar. Records
  in `docs/decisions/` what works, what does not and the options chosen. Builds a Linux binary and
  notes what frameless does there (feeds decision 4).
  *Done when:* the check list is filled in the decisions file; no product code kept if the spike
  fails (the milestone is then re-planned with the user).

- [x] **M8-S2: `TitleBar` component in the Pomar.** *Done 27/11/2026: approved by the user; published to the
  Pomar view on 27/11/2026.* The visual study for decisions 1 and 2
  (screenshots in both themes), then the component in `frontend/src/lib/components/` with the
  design system README, tokens only, shown in `DevComponents`, a Vitest browser test (control
  labels, maximize/restore label swap, focus order). Window actions come in as callback props; the
  component has no Wails import.
  *Done when:* approved by the user; `design-guard` passes without raising its baseline.

- [x] **M8-S3: The bar in the app (Windows).** *Done 27/11/2026: checked in the real window (drag,
  maximize/restore from the button and by double-click, Snap Layouts, the command, close); edge resize
  and the close prompt with unsent changes stay in Open checks.* The window goes frameless with the S1 options; the
  shell mounts `TitleBar` on every screen, including the ledger picker, the lock screen and the
  first run; the ledger name follows the open ledger; maximize/restore follows window events;
  i18n messages in PT-BR and English; the mock build draws the bar so E2E covers it (controls
  present and named). Docs: `technical-decisions.md` (window section) and changelog row.
  *Done when:* the S1 check list passes again in the real window, in both themes, and `task verify`
  is green.

- [x] **M8-S4: macOS and Linux per decisions 3 and 4.** *Done 27/11/2026: Linux frameless with our
  bar, macOS native. Checked in WSLg (Ubuntu 26.04, GTK4 + WebKitGTK 6.0): drag, double-click,
  minimize, maximize/restore with the icon swap, close, resize by edge and corner. WSLg needs software
  rendering (`WEBKIT_DISABLE_DMABUF_RENDERER=1 LIBGL_ALWAYS_SOFTWARE=1`) or the window never shows,
  and cannot bring back a minimized window on a second launch (Wayland), with or without our bar.
  Snapping on a real desktop is in Open checks.* Applies the chosen behavior per platform
  (build-time or runtime switch in `main.go`, the bar hiding its own controls where the OS draws
  them). Linux checked by the user on a real machine; macOS goes to *Open checks* if no machine is
  available.

**Out of scope:** a menu bar (File, Edit…), tabs in the title bar, a custom app icon (separate
idea), the dark theme pass.
