# FinancePlus

Personal finance desktop app with double-entry bookkeeping underneath and an interface made for
people who are not accountants. Go + Wails v3 shell, Svelte 5 + TypeScript frontend.

Read `AGENTS.md` first, then `docs/project.md`, `docs/technical-decisions.md` and
`docs/backlog.md`.

## Requirements

Go, Node.js, [Task](https://taskfile.dev), and the Wails v3 CLI (`wails3`). On Linux the Wails
system libraries are also needed (`wails3 doctor` lists what is missing).

## Commands

```bash
task dev     # app in dev mode (frontend hot reload)
task build   # production build into bin/
task test    # Go + frontend unit tests
task vet     # go vet
task check   # frontend type check
```

The first `task build` or `task dev` generates the Wails bindings and builds the frontend.
In dev mode, `#/dev/componentes` shows the base components.
