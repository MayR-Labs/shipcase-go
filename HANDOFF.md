# Handoff

Where the work stands, for whoever goes on with it. Updated with every phase.

**Now:** `v0.3.0` is the newest release, and the repository is public. Shipcase packs Next.js, Nuxt and browser-only (Vite) apps for five systems. `shipcase init` sets a project up, `shipcase configure` changes its options on a page in the browser, and `shipcase build` packs what `shipcase.json` says. `shipcase ci:setup` and `shipcase ci:build` have GitHub do that, and make a release. The packed program can make itself an app on macOS, Windows and Linux, and open it.

| Phase | Status |
|---|---|
| 1. Own repository, from mlpack's code | done |
| 2. `shipcase build`, and the questions about the config file | done |
| 3. A Mac program that makes and opens its own `.app` | done |
| 4. React and Nuxt | done |
| 5. Signing and installers | done |
| 6. README, CI and releases | done |
| 7. Try on every system | done |
| 8. Release `v0.1.0` | done |
| 9. `init`, `configure` in the browser, and a `build` without questions | done |
| 10. Release `v0.2.0` | done |
| 11. Builds on GitHub, with `ci:setup`, `ci:build` and a page in `configure` | done |
| 12. Release `v0.3.0` | done |
| 13. Archive mlpack | next |

How to build and test it, and what is where, is in the [README](README.md#work-on-it).

## Good to know

- Shipcase never imports mlpack. The code was copied once and lives here now.
- The launchers in `internal/stubs/bin` are built, not committed. Run `go generate ./internal/stubs` after a change to `cmd/launcher`, `cmd/window` or what they use, or packed apps keep the old one. This is also why `go install` can't work.
- The page of `shipcase configure` is in `internal/web/ui`, and its build in `internal/web/dist` is committed. Run `go generate ./internal/web` after a change. CI fails if they differ.
- A new option goes in `internal/config` with its check in `check.go`, in `schema.json`, and on the page in `internal/web/ui/src/pages.js`.
- A new framework is one file in `internal/project`, and a line in `Frameworks`. Take it out of `notYet` if it is there.
- Browser-only apps get their file types from `internal/launch/static.go`, not from the system. Some Windows computers call scripts plain text, and then the page stays empty.
- On Windows, a program that is still running keeps its file and folder in use. A launcher that has nothing more to do must end, never wait for Enter where nobody sees it.
- Electron for Intel takes close to two minutes to open the first time on GitHub's Apple Silicon Macs, because it is translated first. On an Intel Mac it takes seconds.
- GitHub sometimes has no Mac for `darwin-arm64` and gives up after 15 minutes. That is not a mistake in the code: run the failed jobs again. The same goes for the run before a release.
- `scripts/try.sh PROGRAM app BROWSER` tries what a person does: run the program, get the app, take it away.

- The workflow of `ci:setup` is `internal/ci/workflow.yml`. It only calls `shipcase ci:plan`, `shipcase build` and `gh`, so most changes belong in Go. Check it with [actionlint](https://github.com/rhysd/actionlint) after a change.
- That workflow uses the action (`action.yml`) of the release that made it, so it can only run once that release is out.

## Not tried yet

- The certificate and notary steps of the workflow, for the same reason as below.
- Signing with a real Apple Developer ID, and notarizing. It works with the identity `-`, which is none.

## The first release

`v0.1.0` came out on 25 December 2026, on [GitHub](https://github.com/MayR-Labs/shipcase-go/releases/tag/v0.1.0), Homebrew and Scoop. The repository was made public first, after its history was searched for passwords and keys.

Still open, for the owner:

- winget: [the pull request](https://github.com/microsoft/winget-pkgs/pull/516955) waits for Microsoft's contributor agreement to be signed, and then for their review.
- <https://opensource.mlabs.ng/packages/shipcase> does not exist yet. Homebrew, Scoop and winget name it as the homepage.
