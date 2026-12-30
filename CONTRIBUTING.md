# Contributing

Bug reports and pull requests are welcome. For a larger change, open an issue first so we can agree on it before you write the code.

Never paste real text, tokens or your `app.db` into an issue, because they can hold private data.

## Set up

You need macOS, Xcode's command line tools and [mise](https://mise.jdx.dev).

```bash
mise install
corepack enable
task dev
```

`task dev` opens the app and reloads it when you change the code. [AGENTS.md](AGENTS.md) has the project layout, the code conventions, the privacy rules and how to sign development builds so the Keychain stops asking for your password.

## Before a pull request

Run `task check`, the same target that CI runs. It covers formatting, linters and tests for Go and the frontend.

Tests don't cover the native window, the menu or the Keychain. If your change touches them, follow the verify recipe in [AGENTS.md](AGENTS.md) and say in the pull request what you checked.

## Publish a release

Only the maintainer publishes releases. The version has three numbers, as in `1.2.3`, and the tag adds a `v`.

1. Start from an up-to-date `main` with no local changes, and check that CI passed.
2. Build the files:

   ```bash
   task release VERSION=1.2.3
   ```

   This creates the DMG, the ZIP and `SHA256SUMS` in `bin/release`.
3. Install the app from the DMG and open it.
4. Publish the release:

   ```bash
   gh release create v1.2.3 bin/release/* --title "1.2.3" --notes-file build/release-notes.md --generate-notes
   ```

Always upload the three files with the names they have. People install from the DMG, installed apps update from the ZIP, and an app refuses a release whose ZIP isn't in `SHA256SUMS`. An installed app offers the version as soon as GitHub marks the release as the latest, so a draft or a pre-release reaches nobody.

### Signature

Releases have an ad-hoc signature. That is why macOS blocks the first launch and why the Keychain asks for the password after each update.

A self-signed certificate doesn't help with the Keychain. We tested two builds signed with the same one on macOS 27.2, and the second couldn't read what the first had saved, because without an Apple team the Keychain ties an item to one exact build.

An Apple Developer ID would solve both. The `release` task would then have to sign and notarize the app before it makes the ZIP and the DMG, which it doesn't do yet. `wails3 setup` stores the identity, and the `darwin:sign:notarize` task in `build/darwin/Taskfile.yml` shows the command to use.
