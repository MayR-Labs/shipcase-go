# Handoff

Where the work stands, for whoever goes on with it. Updated with every phase.

**Now:** phase 4 of 7 is done. Shipcase packs Next.js, Nuxt and browser-only (Vite) apps. `shipcase build` asks what to make, and can keep the answers in `shipcase.json`. On a Mac, the packed program makes itself an app and opens it.

| Phase | Status |
|---|---|
| 1. Own repository, from mlpack's code | done |
| 2. `shipcase build`, and the questions about the config file | done |
| 3. A Mac program that makes and opens its own `.app` | done |
| 4. React and Nuxt | done |
| 5. Signing and installers | next |
| 6. README, CI and releases | |
| 7. Try on every system, then archive mlpack | |

## Work on it

```bash
go generate ./internal/stubs   # after any change to cmd/launcher, cmd/window or what they use
go test ./...
go build -o bin/shipcase ./cmd/shipcase
(cd testdata/sample && pnpm install)   # also testdata/react and testdata/nuxt
```

## Good to know

- Shipcase never imports mlpack. The code was copied once and lives here now.
- The launchers in `internal/stubs/bin` are built, not committed.
- The README still describes the tool as mlpack was. It is rewritten in phase 6.

## Waiting for the owner

- Making the GitHub repository public.
