# Configuration

`shipcase.json` keeps your choices with the project. Everything in it is optional, and flags win over it. `shipcase init` makes it, `shipcase configure` changes it on a page in your browser, and `shipcase build` needs it.

Its schema goes in `shipcase/schema.json`, so that editors can complete and explain the settings. Commit both. After an update, `shipcase schema > shipcase/schema.json` renews it.

```json
{
  "$schema": "./shipcase/schema.json",
  "name": "my-shop",
  "title": "My Shop",
  "icon": "public/icon.png",
  "targets": ["mac", "windows"],
  "includeNode": true,
  "window": "webview",
  "env": { "DATABASE_URL": "file:${SHIPCASE_DATA}/shop.sqlite" },
  "persist": ["uploads"],
  "include": ["drizzle"]
}
```

## The app

| Setting | Normally | What it does |
|---|---|---|
| `framework` | what `package.json` says | `nextjs`, `nuxt` or `vite`. `react` means `vite` |
| `name`, `version` | from `package.json` | The name of the file |
| `title` | the name | The name that people see |
| `icon` | a plain one | A square PNG file, at least 256 by 256 pixels. 1024 by 1024 is best |
| `buildCommand` | the `build` script | How to build the app |
| `dist` | `dist` | The folder that a Vite app is built in |
| `out` | a new one in `shipcase/builds` | Where the programs go |

Next to the programs, each build writes a text file with facts about them, such as `my-shop-1_4_0-build.txt`: whether Node.js is inside and which version, what kind of window it has, the names of its settings, and for each program what people get, its size and its SHA-256. It has no values of settings, because those can be private. A later build of the same version into the same folder replaces it.

## Systems and Node.js

| Setting | Normally | What it does |
|---|---|---|
| `targets` | this computer | `linux-x64`, `linux-arm64`, `darwin-x64`, `darwin-arm64`, `windows-x64`, `mac` or `all` |
| `includeNode` | `false` | Put Node.js inside |
| `nodeVersion` | the one on this computer | Such as `24` |
| `bytecode` | `false` | Compile the server code of Next.js. Each system has to be packed on its own kind |
| `ignoreNative` | none | Packages with compiled code that the app doesn't need |

Packages such as `sharp` have a part for each system, which Shipcase gets from npm. If one can't be had that way, such as `better-sqlite3`, Shipcase tells you, and you have to build on that system.

## Settings and files of the app

| Setting | What it does |
|---|---|
| `env` | Default settings. They are packed as plain text, **so no secrets** |
| `envFile` | Read more of them from a file made for this, such as `.env.client`. `env` wins |
| `host`, `port` | Where the app listens. Normally `127.0.0.1` and `6572`. If another program uses the port, the app takes the next free one, and says so |
| `persist` | Folders that the app writes to. They are kept through updates, and start empty |
| `include` | Files that the app reads and the framework didn't notice, such as database migrations |
| `exclude` | Files to leave out |
| `open` | Open the browser when the app starts, if it has no window |

**Folders matter.** Each version of the app has a folder of its own, and the old one is deleted after an update. What the app writes has to go in a folder in `persist`, or in the folder that the variable `SHIPCASE_DATA` names.

On the computer it runs on, settings go in a `.env` file. The command `info` of the packed program shows where that is.

## Window

`window` is `none`, `webview` or `electron`. Closing the window stops the app, and it can only be open once. On Linux, `webview` needs WebKitGTK, which is `libwebkit2gtk-4.1-0` on Ubuntu and Debian. If there is no web view, the app opens in the browser.

If the app has a window, `mac.output`, `windows.output` and `linux.output` say [what people get](../README.md#an-app-on-their-computer).

`electron` changes how that window looks:

| Setting | Normally | What it does |
|---|---|---|
| `version` | the newest | Which Electron |
| `width`, `height` | 1280, 800 | The size at the start |
| `minWidth`, `minHeight` | 0, 0 | The smallest size |
| `resizable` | `true` | Let people change the size |
| `maximized`, `fullscreen` | `false` | Start large |
| `kiosk` | `false` | Stay over the whole screen, for a till or an information screen |
| `alwaysOnTop` | `false` | Stay above other programs |
| `frame` | `true` | Have a title bar. Without it, give a part of the page the CSS `app-region: drag` |
| `menu` | `true` | The View and Window menus |
| `backgroundColor` | white | The color before the page shows |
| `devTools` | `false` | Allow the developer tools |

## Sign for Macs

`mac.id`, such as `com.example.my-shop`, is what macOS knows the app by. Choose it before the first release and keep it: the web view keeps what people saved, such as being signed in, by it.

With an Apple Developer ID, people can open what they downloaded in a browser. This only works on a Mac.

```bash
xcrun notarytool store-credentials my-shop   # once. It asks for your Apple account
```

```json
{
  "mac": {
    "id": "com.example.my-shop",
    "signIdentity": "Developer ID Application: Example Ltd (TEAMID)",
    "notaryProfile": "my-shop"
  }
}
```

Shipcase then signs the app, has Apple check it, and waits for the answer. A loose program can't carry that answer with it, so a Mac without a connection may refuse it the first time. A `.app` in a zip (`"output": "app"`) can.

With `"output": "installer"`, the signature is on the program that you share. The app that it makes is signed on their computer, without your name.
