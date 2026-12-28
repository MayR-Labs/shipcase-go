# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.0] - 2026-12-28

### Added

- `shipcase ci:setup` adds a workflow for GitHub Actions to your repository. It builds the app the way `shipcase.json` says, and makes a release with the programs. [How it works](docs/github-actions.md).
- `shipcase ci:build` starts such a build: it puts a tag such as `shipcase-build-20261228-191500` on the last commit, and asks whether to push it. Everything has to be committed first. A tag that has a release is never built again.
- A GitHub page in `shipcase configure`, to set this up, start a build, and see your builds with links to their releases, runs and tags.
- A GitHub Action, `MayR-Labs/shipcase-go`, that installs Shipcase in a workflow of your own.
- `shipcase build --no-secrets` stops if values from the project's `.env` files are in the app, instead of only warning.
- Each build also writes a text file next to the programs, such as `my-shop-1_4_0-build.txt`, that tells what is in them: whether Node.js is inside and which version, what kind of window it has, the names of its settings, and for each program what people get, its size and its SHA-256.

### Changed

- **Apps start at port 6572 instead of 3000**, unless `shipcase.json` says otherwise. The files that `shipcase init` made before say 3000, and keep it until you change `port`.
- If the port is in use, every app takes the next free one and says so. Before, only apps with a window did. With `--port` it is that port or none, and an app that is installed on a server keeps the port that it got.
- Starting an app a second time tells where it is running, or opens it, instead of starting another one on the same data.

### Fixed

- An app could start on a port that a development server such as `next dev` was using, and the browser then showed that one.

## [0.2.0] - 2026-12-28

### Added

- `shipcase configure` opens a page in your browser with every option of the project: its name and icon, the systems, the window with all that Electron can do, what people get, signing, settings and env files, and files. It checks them as you type, and shows what a build makes.
- An icon can be uploaded there in any format that the browser can show, such as JPEG or SVG. Shipcase makes it a square PNG file in the folder `shipcase`.

### Changed

- **`shipcase build` needs a `shipcase.json`, and no longer asks anything.** Run `shipcase init` once in projects without one. `--yes` still works, but does nothing.
- `shipcase init` sets the project up and opens `shipcase configure`. If the project is set up already, it says so and changes nothing.
- All that is wrong in `shipcase.json` is shown at once.

### Fixed

- Apps that run in the browser only no longer get the message that people have to install Node.js.

## [0.1.0] - 2026-12-25

### Added

- `shipcase build` packs a web app into one program for macOS, Windows and Linux, and asks what you want.
- Next.js, Nuxt, and browser-only apps made with Vite or Create React App.
- Programs that make themselves an app on the computer they are run on: a `.app` on a Mac, and an entry in the Start menu or the applications menu on Windows and Linux.
- A window with the web view of the system, or with Electron.
- `shipcase.json`, to keep your choices with the project.
- Packed apps can install themselves as a service on a server.
- Optional signing and notarizing with an Apple Developer ID.
