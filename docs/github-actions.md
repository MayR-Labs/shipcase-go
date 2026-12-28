# Build on GitHub

GitHub can build your app and put the programs in a release, so that you have a page to send people to. It uses your `shipcase.json`, like `shipcase build` does on your computer.

```bash
shipcase ci:setup      # once: adds the workflow. Commit it
shipcase ci:build      # each time you want a build
```

Or do both on the **GitHub** page of `shipcase configure`. It also lists your builds, with whether they are done and links to their releases and tags.

![The GitHub page of shipcase configure: a button that starts a build, and a list of builds with links](assets/screenshots/github.png)

## What happens

`ci:build` puts a tag such as `shipcase-build-20261228-191500` on your last commit, and asks whether to push it. When the tag arrives, GitHub:

1. looks whether the tag has a release already, and stops if it does
2. builds the app for the systems in `shipcase.json`
3. makes a release with the programs, and with the [facts about them](configuration.md#the-app) as its text

GitHub only builds what is committed. So `ci:build` stops if there are changes that are not, and lists them. Commit them, or put them away with `git stash`. `git add` alone is not enough.

| Option | What it does |
|---|---|
| `ci:build --push` | Doesn't ask. For scripts |
| `ci:build --again` | Builds a commit that was built before |
| `ci:setup --each-system` | Builds for each system on a computer of that kind. For packages such as `better-sqlite3`, which npm doesn't have for every system. It takes more of your minutes |
| `ci:setup --force` | Replaces the workflow |

If the app is in a folder of the repository, name it: `shipcase ci:setup apps/shop`. Each app has its own workflow and its own tags.

**In a public repository, everybody can download the releases.**

## A tag is built once

- A tag with a release is never built again, also not if you push it again or run the workflow again. To do that, delete the release first.
- Two runs for one tag wait for each other, so the second one finds the release of the first.
- The release is made at the end, when every program is there. If a build fails, there is no release, and you can choose **Re-run jobs** on GitHub.
- `ci:build` doesn't tag a commit twice, unless you want it to.

If the repository has releases of its own, such as `v1.2.0`, those stay the latest one.

## Private repositories

The page asks GitHub about your builds. For a private repository it needs to know who you are: sign in once with `gh auth login`, from [GitHub's own command](https://cli.github.com), or set `GH_TOKEN`. Starting a build only needs git.

## Settings that are not in git

If the build needs settings from your `.env` file, put those lines in a secret of the repository, named `SHIPCASE_ENV`. The workflow adds them to `.env` before it builds. With [GitHub's own command](https://cli.github.com):

```bash
gh secret set SHIPCASE_ENV < .env.production
```

The build stops if a value that looks secret ends up in the app, because everybody who can see the release could read it. If that is fine, take `--no-secrets` out of the workflow.

`envFile` is something else. Its settings are packed as plain text, so commit that file, and keep secrets out of it.

## Which computers it uses

One with Linux builds for every system, which is the quickest and the cheapest. There are more of them if

- the app is [signed for Macs](configuration.md#sign-for-macs), which needs a Mac
- `bytecode` is on, which needs each kind of system
- you chose `--each-system`

GitHub counts the minutes of Macs and Windows several times in private repositories.

## Sign for Macs

Add these secrets to the repository, and run `ci:setup` after you set `mac.signIdentity`:

| Secret | What it is |
|---|---|
| `MAC_CERTIFICATE` | Your Developer ID certificate with its key, exported as a `.p12` file, and made text with `base64 -i certificate.p12` |
| `MAC_CERTIFICATE_PASSWORD` | The password of that file |
| `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` | Only if `mac.notaryProfile` is set. The last one is an [app-specific password](https://support.apple.com/102654) |

## In a workflow of your own

The action installs Shipcase, after it checked that the program is the one from the release:

```yaml
- uses: MayR-Labs/shipcase-go@v0.3.0
- run: shipcase build --target linux
```
