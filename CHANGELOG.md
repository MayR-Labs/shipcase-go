# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Each build also writes a text file next to the programs, such as `my-shop-1_4_0-build.txt`, that tells what is in them: whether Node.js is inside and which version, what kind of window it has, the names of its settings, and for each program what people get, its size and its SHA-256.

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
