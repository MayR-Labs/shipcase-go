<p align="center"><img src="docs/assets/logo.svg" width="72" height="72" alt="Shipcase logo"></p>

# Shipcase

<sub>Made by [MLabs](https://opensource.mlabs.ng) · free and open source</sub>

**Shipcase** packs your web app into a single program. People run one file. They don't need Node.js, Docker or a terminal, and it can become an app on their computer, with its own window and icon.

```bash
cd my-shop
shipcase init        # sets the project up, and opens the page below
shipcase build       # packs the app
```

`shipcase configure` opens a page in your browser with every option: the app's name and icon, the systems to build for, the window, the settings it starts with, and more. It tells you what is wrong as you type, and shows which files a build makes.

<p align="center"><img src="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/app.png" alt="The App page of shipcase configure: the name of the app, its icon, and the name and version of the program" width="860"></p>

<table>
<tr>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/systems.png"><img src="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/systems.png" alt="The Systems page: checkboxes for macOS, Windows and Linux, and a switch that puts Node.js inside" width="100%"></a><br><b>Every system from one computer</b><br><sub>With Node.js inside, if you want.</sub></td>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/window.png"><img src="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/window.png" alt="The Window page in dark mode: the browser, a window with the web view of the system, or Electron" width="100%"></a><br><b>A window of its own</b><br><sub>The web view of the system, or Electron.</sub></td>
</tr>
<tr>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/what-people-get.png"><img src="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/what-people-get.png" alt="What people get on a Mac: a program that makes the app, the app in a zip, or a plain program" width="100%"></a><br><b>Choose what people get</b><br><sub>An app in Applications or the Start menu, or a plain program.</sub></td>
<td width="50%" valign="top"><a href="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/build.png"><img src="https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/docs/assets/screenshots/build.png" alt="The Build page, with the four files that a build makes" width="100%"></a><br><b>See what a build makes</b><br><sub>Before you run it.</sub></td>
</tr>
</table>

Your app stays as it is. API routes, server actions and server rendering keep working, because the real server is inside.

| Framework | Works with | Size, about |
|---|---|---|
| **Next.js** | the server, and `output: "export"` | 60 MB, with Node.js inside |
| **Nuxt** | the server, and `nuxt generate` | 45 MB, with Node.js inside |
| **React, Vue, Svelte** and others with Vite, or Create React App | apps that run in the browser only | 8 MB. Node.js isn't needed |

SvelteKit, Astro, Remix, React Router as a framework, TanStack Start, SolidStart, Angular and Gatsby don't work yet.

## Install

| | |
|---|---|
| **Homebrew** (macOS, Linux) | `brew install mayr-labs/tap/shipcase` |
| **winget** (Windows) | `winget install MayRLabs.Shipcase` |
| **Script** (macOS, Linux) | `curl -sSL https://raw.githubusercontent.com/MayR-Labs/shipcase-go/main/install.sh \| bash` |

With **Scoop** (Windows):

```powershell
scoop bucket add mayr-labs https://github.com/MayR-Labs/scoop-bucket
scoop install mayr-labs/shipcase
```

`go install` doesn't work, because the programs that go in front of packed apps are built first. See [Work on it](#work-on-it).

## Use it

| Command | What it does |
|---|---|
| `shipcase init` | Makes `shipcase.json` and the folder `shipcase`, then opens `configure`. Once for each project |
| `shipcase configure` | Changes the options on a page in your browser. The page is only on your computer, and stops when you are done |
| `shipcase build` | Builds with what `shipcase.json` says |
| `shipcase ci:setup` | Has GitHub build the app. Once for each project |
| `shipcase ci:build` | Starts a build on GitHub |

`init` changes nothing if the project is set up already. `init --yes` only makes the files. On a computer without a browser, `configure --no-browser` shows the address, or edit `shipcase.json` [by hand](docs/configuration.md).

### Build

`shipcase build` runs your project's own build script, then packs the result for each system you chose. You can build for all of them on one computer.

It asks nothing, so it works the same in CI. Next to the programs, it writes a [text file](docs/configuration.md#the-app) that tells what is in them: whether Node.js is inside, what kind of window it has, their sizes and their SHA-256.

Options change something for one build, and leave the file as it is:

```bash
shipcase build --target mac-arm64,windows --out ../release
```

| Option | What it does |
|---|---|
| `--target`, `-t` | `linux-x64`, `linux-arm64`, `darwin-x64`, `darwin-arm64`, `windows-x64`. `darwin` is macOS. `mac` means both kinds of Mac |
| `--all-targets` | All five |
| `--include-node` | Put Node.js inside, so that nobody has to install it |
| `--window webview` | Show the app in a window of its own. `electron` does it with a Chromium of its own |
| `--mac-output`, `--windows-output`, `--linux-output` | [What people get](#an-app-on-their-computer) |
| `--title`, `--icon` | The name and the picture that people see |
| `--skip-build` | Pack the last build again |
| `--no-secrets` | Stop if values from your `.env` files are in the app, instead of only warning |

`shipcase build --help` lists the rest, and [Configuration](docs/configuration.md) explains `shipcase.json`.

### Build on GitHub

```bash
shipcase ci:setup      # once: adds a workflow for GitHub Actions. Commit it
shipcase ci:build      # tags the last commit, and asks whether to push the tag
```

GitHub then builds the app the way `shipcase.json` says, and makes a release with the programs. Each tag is built once. You can do the same on the GitHub page of `shipcase configure`, which also links to each release. [Build on GitHub](docs/github-actions.md) tells about secrets, signing and apps in a folder.

## An app on their computer

If the app has a window, you choose what each system gets.

| | `installer`, the usual choice | `executable` | `app`, only for Macs |
|---|---|---|---|
| **You share** | one program | one program | a zip |
| **They** | run it once | run it each time | drag the app to Applications |
| **They get** | an app in Applications, the Start menu or the applications menu | nothing else | an app |

With `installer`, the program puts the app together on their computer and opens it:

```
$ ./my-shop-1_0_0-darwin-arm64
Making the app My Shop
My Shop is in /Users/ada/Applications
```

Running a newer version updates the app. `app --remove` takes it away and keeps its data. `run` starts it without making an app.

### Electron, or not?

You rarely need it. `webview` uses the web view that the system already has and adds about 1 MB. Electron adds 115 to 150 MB. Choose it if the app has to look the same everywhere, or if people can't stay signed in: the web view of a Mac ignores cookies marked `Secure`, because the app has no HTTPS.

### Warnings from macOS and Windows

**macOS** blocks apps without an Apple Developer ID **if they came through a browser**, a chat app or AirDrop. That is also true for a program that makes the app itself. You can:

- have people download it with `curl`, or with Homebrew from a tap of your own. macOS doesn't block what `curl` gets:
  ```bash
  curl -fLo my-shop https://example.com/my-shop && chmod +x my-shop && ./my-shop
  ```
- have them allow it once, in **System Settings, Privacy & Security, Open Anyway**
- [sign it](docs/configuration.md#sign-for-macs), which needs a paid Apple Developer account

**Windows** SmartScreen warns about programs without a signature: **More info, Run anyway**. Some antivirus programs distrust any program that unpacks another. A code signing certificate helps with both, and you can sign a packed program like any other.

## On a server

The same file can run as a service, which starts with the computer and again after a crash:

```bash
sudo ./my-shop-1_0_0-linux-x64 install
```

**[How to deploy a packed app](docs/DEPLOYMENT.md)** covers servers, HTTPS, updates, backups and office networks. Linux needs glibc 2.28 or newer, so Alpine doesn't work.

## What it doesn't do

- **It doesn't hide your code.** The server code is JavaScript in a folder on their computer. `--bytecode` makes that of Next.js harder to read, not impossible.
- **It doesn't keep secrets.** Shipcase never packs `.env` files, and warns if it finds their values in the build. Keep your own API keys on a server of yours.
- **It doesn't update itself.** Node.js and Electron are inside, so build again now and then to get their security fixes.
- **It isn't closed to the computer it is on.** The app answers on a local port, which other programs there can reach.

## How it works

A packed app is a small Go program with a compressed archive behind it. The first time it runs, it unpacks the archive in the person's own folder, starts Node.js on your server, and opens a window. Browser-only apps are served by the program itself.

## Work on it

You need Go 1.26, and Node.js with pnpm for the samples.

```bash
go generate ./internal/stubs     # the programs in front of packed apps. Again after a change to them
go generate ./internal/web       # the page of shipcase configure. Only after a change to internal/web/ui
go test ./...
go build -o bin/shipcase ./cmd/shipcase

(cd testdata/sample && pnpm install)
bin/shipcase build testdata/sample --out ../../bin
scripts/try.sh bin/shipcase-sample-1_2_3-darwin-x64
```

| Folder | What it does |
|---|---|
| `internal/cli` | the commands, packing and signing |
| `internal/ci` | the workflow for GitHub Actions, and the tags that start it |
| `internal/configure` | what the page of `shipcase configure` talks to |
| `internal/web` | the page itself. `dist` is built from `ui`, and committed |
| `internal/project` | what each framework needs. **Add a framework here** |
| `internal/config` | `shipcase.json` and its schema |
| `internal/bundle`, `internal/files` | the packed program and the archive in it |
| `internal/launch`, `cmd/launcher` | the program in front of packed apps |
| `internal/window`, `cmd/window`, `internal/electron` | the windows |
| `internal/macapp`, `internal/icons` | the `.app` and the icons |
| `internal/native`, `internal/noderuntime` | compiled packages and Node.js for other systems |

The workflow **Try on every system** packs the samples and runs them on Linux, Windows and both kinds of Mac.

## Licence

[MIT](LICENSE)
