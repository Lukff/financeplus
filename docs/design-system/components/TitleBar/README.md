# TitleBar

The title bar the app draws in place of the system frame, at the top of every screen (ledger choice, lock and first run included). Discreet: same background as the page (`bg`), no divider, 36px (`size-control`).

**Markup:** `header.fp-titlebar` in three columns: `.fp-titlebar-brand` (`.fp-titlebar-mark` and `.fp-titlebar-name`, "Finance**Plus**" with "Plus" in `accent-ink`), the `button.fp-titlebar-cmd` command in the center and `.fp-titlebar-end` with `.fp-titlebar-drag` and `.fp-titlebar-ctl` (`.fp-titlebar-min`, `.fp-titlebar-max`, `.fp-titlebar-close`). Svelte: props `commandShortcut`, `controls`, `maximized` and callbacks `oncommand`, `onminimize`, `onmaximize`, `onclose`.

- **Command in the center of the window**, like VS Code's Command Center: a 24px tall box, between 240 and 480px wide, `line` outline and transparent background; magnifier, "Buscar ou executar um comando" and the key in force, centered. On mouse over, `surface-hover` background and `line-strong` outline. Opens the command bar (CommandPalette). With no ledger open, it does not appear.
- **Window buttons** on the right, 46px each, drawn in thin SVG (1px stroke, like the system's): minimize, maximize (becomes "Restaurar" with the window maximized) and close. `ink-muted` tone; on mouse over, `surface-hover`, and close turns `negative`. Each with `aria-label`. Where the system draws its own (macOS), `controls` is off.
- **Drag** by the brand and by the empty spaces; double click maximizes. The drag areas use `app-region: drag` (WebView2 treats them like the system bar) and `--wails-draggable` (Linux); the buttons mark `--wails-non-client-region` (`minimize`, `maximize`, `close`). The drag area never covers the command. Outside the app it is just a property with no effect.
- The ledger name does not go in the bar (the sidebar already shows it); it is in the window title, "FinancePlus · Pessoal", for the taskbar and Alt+Tab.
