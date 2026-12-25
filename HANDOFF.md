# Handoff

Where the work stands, for whoever goes on with it. Updated with every phase.

**Now:** the code for `v0.1.0` is finished, and its CHANGELOG section is written. "Try on every system" passes, so the release is next, see below. Shipcase packs Next.js, Nuxt and browser-only (Vite) apps for five systems. `shipcase build` asks what to make and can keep the answers in `shipcase.json`. The packed program can make itself an app on macOS, Windows and Linux, and open it.

| Phase | Status |
|---|---|
| 1. Own repository, from mlpack's code | done |
| 2. `shipcase build`, and the questions about the config file | done |
| 3. A Mac program that makes and opens its own `.app` | done |
| 4. React and Nuxt | done |
| 5. Signing and installers | done |
| 6. README, CI and releases | done |
| 7. Try on every system | done |
| 8. Release `v0.1.0`, then archive mlpack | next |

How to build and test it, and what is where, is in the [README](README.md#work-on-it).

## Good to know

- Shipcase never imports mlpack. The code was copied once and lives here now.
- The launchers in `internal/stubs/bin` are built, not committed. Run `go generate ./internal/stubs` after a change to `cmd/launcher`, `cmd/window` or what they use, or packed apps keep the old one. This is also why `go install` can't work.
- A new framework is one file in `internal/project`, and a line in `Frameworks`. Take it out of `notYet` if it is there.
- Browser-only apps get their file types from `internal/launch/static.go`, not from the system. Some Windows computers call scripts plain text, and then the page stays empty.
- On Windows, a program that is still running keeps its file and folder in use. A launcher that has nothing more to do must end, never wait for Enter where nobody sees it.
- Electron for Intel takes close to two minutes to open the first time on GitHub's Apple Silicon Macs, because it is translated first. On an Intel Mac it takes seconds.
- GitHub sometimes has no Mac for `darwin-arm64` and gives up after 15 minutes. That is not a mistake in the code: run the failed jobs again. The same goes for the run before a release.
- `scripts/try.sh PROGRAM app BROWSER` tries what a person does: run the program, get the app, take it away.

## Not tried yet

- Signing with a real Apple Developer ID, and notarizing. It works with the identity `-`, which is none.

## The first release

The owner agreed on 25 December 2026 to make the repository public and to release `v0.1.0`, once "Try on every system" passes.

1. Make the repository public. The whole history was searched that day for passwords, keys and private data, and has none.
2. Push the tag `v0.1.0`. The release first tries packed apps on every system again. Then it **publishes to Homebrew, Scoop and winget at once**. Their downloads only work when the repository is public, so that comes first.
