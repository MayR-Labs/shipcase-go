# shipcase

Packs a Next.js app into one program, to install on a client's server or PC. An internal MayR Labs tool.

```bash
cd acme-shop-nextjs
shipcase                                  # asks what to pack for
shipcase --all-targets --include-node     # or say it
```

```
shipcase/builds/2026-12-24_165856/
  acme-shop-1_4_0-linux-x64          60 MB, nothing else to install
  acme-shop-1_4_0-linux-arm64
  acme-shop-1_4_0-darwin-x64
  acme-shop-1_4_0-darwin-arm64
  acme-shop-1_4_0-windows-x64.exe    51 MB
```

**[How to deploy a packed app](docs/DEPLOYMENT.md)** on a server, in an office or on one computer.

The client gets one file and runs it. With `--include-node` they don't need Node. The version in the name has no dots, because macOS would take `.0-darwin-x64` for a file type and not open it.

## Install

This repository is private, so only people in the MayR-Labs organisation with access to it can install shipcase. You need the [GitHub CLI](https://cli.github.com), signed in with `gh auth login`.

On macOS or Linux:

```bash
gh api repos/MayR-Labs/shipcase-go/contents/install.sh -H "Accept: application/vnd.github.raw" | sh
```

On Windows, in PowerShell:

```powershell
gh api repos/MayR-Labs/shipcase-go/contents/install.ps1 -H "Accept: application/vnd.github.raw" | Out-String | iex
```

It goes in `~/.local/bin`, or `%LocalAppData%\Programs\shipcase` on Windows. Set `SHIPCASE_BIN` to use another folder. To update, run `shipcase update`.

If the install says "Not Found", you are signed in to an account without access. `gh auth status` shows which one.

## What it protects

Be honest with yourself about this before you promise a client or a partner anything.

| | What a client can get out |
|---|---|
| Next.js as it is | Readable server code, and often `.env` |
| `shipcase` | Minified server code, in the app's folder once it has run |
| `shipcase --bytecode` | V8 bytecode. Tools can turn it back into rough code, with real effort |
| Logic that runs on your own server | Nothing |

- Browser code is public in every case.
- Text in the code, such as prompts, SQL and error messages, can be read even in bytecode.
- **Never ship a secret that is yours.** Anything the app can read, the client can read. Keep valuable logic and your own API keys behind an API that you host.

shipcase never packs `.env` files, TypeScript source or source maps. Settings from a `.env` file are only packed if you name it in `envFile`. After a build it looks for the values of your `.env` secrets in the output, and warns you if it finds one.

## Pack an app

Run `shipcase` in the project's folder. It uses the project's own build script and package manager, and turns on Next.js's standalone output by itself, so the project needs no changes.

In a terminal, shipcase asks for the systems, Node, bytecode and the window, unless a flag or `shipcase.json` says so already. Then it prints the command that does the same without questions. In CI and scripts, or with `--yes`, it asks nothing: it packs for this computer, without Node, unless you say otherwise.

Each run makes a new folder in `shipcase/builds`, named after the time. Git ignores it, and shipcase never deletes an old one. If one system can't be packed, the others still are.

| Option | What it does |
|---|---|
| `--target`, `-t` | `linux-x64`, `linux-arm64`, `darwin-x64`, `darwin-arm64`, `windows-x64`. `linux` and `windows` mean x64, `mac` means both kinds. Repeat it, or separate with commas |
| `--all-targets` | All five |
| `--include-node` | Put Node inside. It is downloaded from nodejs.org once, and checked |
| `--node-version 24` | Which Node, if not the one on this computer |
| `--bytecode` | Compile the server code. See below |
| `--build-command "..."` | Build another way |
| `--skip-build` | Pack the last build that shipcase made |
| `--window webview` | Show the app in [a window of its own](#a-window-of-its-own). `electron` brings its own Chromium |
| `--electron-version 45.8.2` | Which Electron, if not the newest |
| `--mac-app=false` | Make a plain program for Macs, and not [a `.app` in a zip](#a-app-for-macs) |
| `--env-file FILE` | Pack the settings in a `.env` file as the app's defaults. See `envFile` below |
| `--name`, `--app-version` | Change the file name |
| `--out`, `-o` | Put the programs in this folder instead |
| `--yes`, `-y` | Ask nothing |

### shipcase.json

Options can be kept in the project. Everything is optional, and flags win.

```bash
shipcase init
```

This asks for the systems, Node, bytecode and the window, and makes the file with your answers and the other common settings, ready to fill in. With `--yes` it asks nothing. It leaves a file that is already there alone, unless you add `--force`.

The file follows a [JSON Schema](internal/config/schema.json), and shipcase stops at a setting it doesn't know. `shipcase init` puts a copy in `shipcase/schema.json`, so that VS Code and others complete the settings and explain them. Commit it with the project. After an update of shipcase, `shipcase schema > shipcase/schema.json` renews it.

```json
{
  "$schema": "./shipcase/schema.json",
  "name": "acme-shop",
  "targets": ["linux", "windows"],
  "includeNode": true,
  "bytecode": false,
  "port": 3000,
  "host": "127.0.0.1",
  "open": false,
  "window": "none",
  "envFile": ".env.client",
  "env": { "DATABASE_URL": "file:${SHIPCASE_DATA}/shop.sqlite" },
  "persist": ["uploads"],
  "include": ["drizzle"],
  "exclude": ["docs"]
}
```

| Setting | What it is for |
|---|---|
| `env` | Default settings. They are packed as plain text, so no secrets |
| `envFile` | Read more default settings from a `.env` file. `env` wins over it, and `HOST` and `PORT` in either win over `host` and `port` |
| `persist` | Folders the app writes to. They are kept through updates, and start empty |
| `include` | Files the app reads that Next.js did not notice, such as database migrations |
| `exclude` | Files to leave out. shipcase lists what it took from the project, so look there first |
| `open` | Open the browser when the app starts |
| `window` | `none`, `webview` or `electron`. See below |
| `electron` | How the Electron window looks and works. See below |
| `mac` | The name and icon of [the `.app` for Macs](#a-app-for-macs) |
| `ignoreNative` | Packages with compiled code that the app doesn't need on the target |

`nodeVersion`, `buildCommand`, `version`, `framework` and `out` work too.

**`envFile` packs what is in the file, as plain text.** shipcase never does that by itself, so point it at a file made for the client, such as `.env.client`, and not at your own `.env`. It lists the names it packed, and warns about those that look like secrets. Secrets go in the `.env` on the client's computer instead. Of the `${...}` in a value, only `${SHIPCASE_DATA}` is filled in.

**Folders matter.** Each version of the app has its own folder on the client's computer, and an old one is deleted after an update. Anything the app writes has to go in a folder in `persist`, or in `SHIPCASE_DATA`, a variable with the path of a folder that stays.

**Database migrations** can run in `register()` in Next.js's `instrumentation.ts`, before the first request. Add their folder to `include`.

### A window of its own

For a person's own computer, the app can look like any other program, instead of a page in the browser.

| `window` | | Adds | On the client's computer |
|---|---|---|---|
| `none` | They open it in a browser | | |
| `webview` | The web view that the system has | about 1 MB | Mac: always there. Windows: part of Windows 11, and on most Windows 10. Linux: needs WebKitGTK, `libwebkit2gtk-4.1-0` on Ubuntu and Debian |
| `electron` | Electron, with a Chromium of its own | about 115 MB, or 150 MB on Windows. About twice that once unpacked | nothing needed |

Closing the window stops the app, and it can only be open once. If there is no web view, the app opens in the browser. On a server, or with `install` or `--window=false`, there is no window.

Which one? `webview` keeps the file small. It is a different browser on each system, so test the app on each. Choose `electron` if it has to look and work the same everywhere, or if one of these matters:

- **Signing in.** The web view of a Mac ignores cookies marked `Secure`, because a packed app has no HTTPS. If people can't stay signed in, turn that mark off in the settings of your sign-in library, or use `electron`.
- **Sign in with Google** and some others refuse to work inside any app window, also in Electron. Use the browser for those.

shipcase uses the newest Electron unless you choose one. Pack the app again now and then, because the Chromium inside only gets security fixes that way. The web view is updated with the system.

#### Electron settings

With `"window": "electron"`, the `electron` part of `shipcase.json` changes the window. Leave out what is fine as it is. `shipcase init` writes them all when you choose Electron.

```json
{
  "window": "electron",
  "electron": {
    "title": "Acme Shop",
    "icon": "public/icon.png",
    "width": 1100,
    "height": 760,
    "minWidth": 800
  }
}
```

| Setting | Normally | What it does |
|---|---|---|
| `title` | the app's name | The name in the title bar, the menu and the Dock. Without it, the title bar follows the title of the page |
| `icon` | Electron's | A square PNG file in the project, at least 256 by 256 pixels. 1024 by 1024 is best |
| `width`, `height` | 1280, 800 | Size of the window at the start |
| `minWidth`, `minHeight` | 0, 0 | People can't make it smaller than this |
| `resizable` | `true` | Whether people can change the size |
| `maximized` | `false` | Start as large as the screen |
| `fullscreen` | `false` | Start over the whole screen. People can leave it |
| `kiosk` | `false` | Stay over the whole screen, for a till or an information screen. Alt+F4, or Cmd+Q on a Mac, still quits |
| `alwaysOnTop` | `false` | Stay above other programs |
| `frame` | `true` | Whether there is a title bar. Without one, give a part of the page the CSS `app-region: drag`, or the window can't be moved |
| `menu` | `true` | The View and Window menus, with reload and zoom. On Windows and Linux they show after a press on Alt |
| `backgroundColor` | white | Color before the page shows, and behind pages that have none of their own. Such as `#1a2b3c` |
| `devTools` | `false` | Allow the developer tools. Leave it off for clients |
| `version` | the newest | Which Electron. `--electron-version` does the same |

The icon is for the window, the taskbar and the Dock, and for the `.app` on a Mac. On Windows and Linux, the packed file itself keeps the plain icon of its system. Pages never get access to Node or to files through Electron, and no setting changes that.

#### A .app for Macs

If the app has a window, Macs get it as a `.app` in a zip, such as `acme-shop-1_4_0-darwin-arm64.zip`. People open the zip, drag the app to Applications and double-click it. No Terminal opens. shipcase can make it on any system.

```json
{
  "window": "webview",
  "mac": {
    "title": "Acme Shop",
    "icon": "public/icon.png",
    "id": "com.example.acme-shop"
  }
}
```

| Setting | Normally | What it does |
|---|---|---|
| `title` | `electron.title`, or the app's name | The name in the Finder, the Dock and the menu |
| `icon` | `electron.icon`, or a plain one | A square PNG file in the project, at least 256 by 256 pixels |
| `id` | `shipcase.` and the app's name | What macOS knows the app by. Choose it before the first release and keep it, because the web view keeps what people saved, such as being signed in, by it |
| `app` | `true` | `false` makes a plain program like on other systems, which opens Terminal too. `--mac-app=false` does the same |

- **Intel and Apple's own processors** each need their own zip. `--target mac` makes both.
- **If something goes wrong**, the app shows a message. What it prints goes in `logs/app.log`, in the app's folder in `~/Library/Application Support`.
- **The commands** work with the program inside: `"Acme Shop.app/Contents/MacOS/acme-shop" info`.
- **Without a window** there is no `.app`, because nothing would show that it runs. Use `install` for that.

### Packages with compiled code

`sharp`, `@libsql/client` and others have a part for each system. When you pack for another one, shipcase gets that part from npm. If a package can't be had that way, such as `better-sqlite3`, shipcase stops and tells you: pack on that system instead.

### Bytecode

Bytecode only works with the exact Node that made it, so `--bytecode` always includes Node, and each system has to be packed on its own kind. GitHub Actions can do that:

```yaml
jobs:
  pack:
    strategy:
      matrix:
        include:
          - { os: ubuntu-latest, target: linux-x64 }
          - { os: windows-latest, target: windows-x64 }
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v7
      - uses: pnpm/action-setup@v6
      - uses: actions/setup-node@v7
        with: { node-version: 24 }
      - run: pnpm install --frozen-lockfile
      - name: Install shipcase
        shell: bash
        env:
          GH_TOKEN: ${{ secrets.SHIPCASE_TOKEN }} # can read the contents of shipcase-go
        run: |
          file=shipcase-linux-amd64
          if [ "$RUNNER_OS" = Windows ]; then file=shipcase-windows-amd64.exe; fi
          gh release download -R MayR-Labs/shipcase-go -p "$file" -O "$RUNNER_TEMP/shipcase.exe"
          chmod +x "$RUNNER_TEMP/shipcase.exe"
      - shell: bash
        run: '"$RUNNER_TEMP/shipcase.exe" --target ${{ matrix.target }} --bytecode'
      - uses: actions/upload-artifact@v7
        with: { name: "${{ matrix.target }}", path: shipcase/builds/*/* }
```

## On the client's computer

```bash
./acme-shop-1_4_0-linux-x64                    # run it here, until Ctrl+C
sudo ./acme-shop-1_4_0-linux-x64 install       # run it always, as a service
```

`install` copies the program to a fixed place, starts it, and starts it again after a crash or a restart of the computer. On Linux and on Macs with `sudo`, it runs as the account that used `sudo`, not as root. On a Mac without `sudo` it runs while that person is signed in. On Windows, use a terminal opened with **Run as administrator**.

**To update**, run `install` with the new version. Settings and data stay.

| Command | |
|---|---|
| `status`, `start`, `stop`, `restart` | control the service |
| `uninstall` | remove the service. The data stays |
| `info` | the version, and where things are kept |
| `help` | all options |

**Settings** go in a `.env` file that `info` shows the place of. `install --env-file client.env` adds the lines of a file to it, and `install --port 80` changes the port. `${SHIPCASE_DATA}` in a value means the data folder. Restart after a change.

**Other computers can't open the app at first.** It listens on this computer only. For a server without nginx or Caddy in front of it, or an office network, add `--host 0.0.0.0`.

| | Files are in |
|---|---|
| Linux, with `sudo` | `/var/lib/<name>`, and the program in `/usr/local/bin` |
| Linux | `~/.local/share/<name>` |
| Mac, with `sudo` | `/Library/Application Support/<name>`, and the program in `/usr/local/bin` |
| Mac | `~/Library/Application Support/<name>` |
| Windows | `%LocalAppData%\<name>` |

With `sudo` and without it are two separate places, so use the same one every time.

Linux needs glibc 2.28 or newer: Ubuntu 20.04, Debian 10, RHEL 8 and later. Alpine doesn't work.

### Macs, without an Apple Developer ID

shipcase signs Mac programs "ad hoc". That is free, and Apple's own processors need it, but it doesn't tell macOS who made the program. So macOS stops it if it came through a browser, a chat app or AirDrop. No tool can change that without a Developer ID. Either:

- Download it with `curl`, which macOS doesn't mark: `curl -fLo shop https://… && chmod +x shop && ./shop`
- Or remove the mark: `xattr -d com.apple.quarantine ./shop`
- For a `.app`, use `xattr -dr com.apple.quarantine "/Applications/Acme Shop.app"`
- Or open it once, then allow it in **System Settings, Privacy & Security, Open Anyway**

### Windows

SmartScreen warns about programs without a signature: **More info, Run anyway**. Some antivirus programs are suspicious of any program that unpacks another one. A code signing certificate fixes both, and a packed program can be signed like any other.

## Work on it

```bash
go generate ./internal/stubs     # the launchers and windows for apps. Again after a change to them
go test ./...
go build -o shipcase ./cmd/shipcase

cd testdata/sample && pnpm install && cd ../..
./shipcase testdata/sample --bytecode --yes --out ../../bin
scripts/try.sh bin/shipcase-sample-1_2_3-darwin-x64
```

**Try on every system**, in GitHub Actions, packs the sample app and runs it on Linux, Windows and both kinds of Mac, also as a service and in both kinds of window. Run it before you trust a change to the launcher.

To make a release, push a tag. It runs that first, and then puts the files on a private release:

```bash
git tag v1.2.3 && git push origin v1.2.3
```

A packed app is a small Go program (the launcher) with a compressed archive behind it. The first time it runs, it unpacks the archive, then starts Node on it. shipcase carries the launcher for every system, so packing needs no Go.

| Folder | What it does |
|---|---|
| `internal/cli` | the `shipcase` command |
| `internal/config` | `shipcase.json` |
| `internal/nextjs` | builds the app and chooses its files |
| `internal/native` | compiled code for other systems |
| `internal/noderuntime` | downloads Node |
| `internal/electron` | downloads Electron, and the script that runs in it |
| `internal/bytecode` | compiles the server code |
| `internal/files`, `internal/bundle` | the archive, the packed program, and signing for Macs |
| `internal/macapp` | the `.app` for Macs, its icon and its zip |
| `internal/launch`, `cmd/launcher` | the launcher: unpacking, settings, starting, the service |
| `internal/support` | the script that runs inside Node before the app |
| `internal/window`, `cmd/window` | the window with the web view of the system |
| `internal/stubs` | the built launchers and windows |
| `testdata/sample` | a Next.js app that uses a bit of everything |
