# Handoff

Where the work stands, for whoever goes on with it. Updated with every phase.

**Now:** phase 6 of 7 is done. Shipcase packs Next.js, Nuxt and browser-only (Vite) apps for five systems. `shipcase build` asks what to make and can keep the answers in `shipcase.json`. The packed program can make itself an app on macOS, Windows and Linux, and open it.

| Phase | Status |
|---|---|
| 1. Own repository, from mlpack's code | done |
| 2. `shipcase build`, and the questions about the config file | done |
| 3. A Mac program that makes and opens its own `.app` | done |
| 4. React and Nuxt | done |
| 5. Signing and installers | done |
| 6. README, CI and releases | done |
| 7. Try on every system, then archive mlpack | next |

How to build and test it, and what is where, is in the [README](README.md#work-on-it).

## Good to know

- Shipcase never imports mlpack. The code was copied once and lives here now.
- The launchers in `internal/stubs/bin` are built, not committed. Run `go generate ./internal/stubs` after a change to `cmd/launcher`, `cmd/window` or what they use, or packed apps keep the old one. This is also why `go install` can't work.
- A new framework is one file in `internal/project`, and a line in `Frameworks`. Take it out of `notYet` if it is there.
- `scripts/try.sh PROGRAM app BROWSER` tries what a person does: run the program, get the app, take it away.

## Not tried yet

- Signing with a real Apple Developer ID, and notarizing. It works with the identity `-`, which is none.

## Waiting for the owner

- Making the GitHub repository public.
- The first release: move "Unreleased" in the CHANGELOG to a version, then push a tag such as `v0.1.0`. **That publishes to Homebrew, Scoop and winget at once**, so make the repository public first.
