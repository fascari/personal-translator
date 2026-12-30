# Personal Translator

A macOS app that translates, improves and explains text in your own voice. You describe how you write in a voice profile, and the result sounds like you wrote it in the other language.

It uses the ChatGPT plan you already have, through Sign in with ChatGPT, or a model that runs on your Mac with [Ollama](https://ollama.com). You need no API key, and the app has no server of its own and no telemetry.

## What it does

- Translates between languages, improves a text with small edits, and explains expressions and grammar.
- Follows a voice profile with your instructions, tone, terms and examples. You can import and export profiles as JSON files.
- Refines a result with a short instruction, such as "shorter" or "no greeting".
- Tries the next model of a list you choose when the first one can't answer, and names the one that did.
- Saves a searchable history on your Mac, only if you turn it on.

## Install

The app needs macOS 13 or later and runs on Apple silicon and Intel.

1. Download the DMG from the [latest release](https://github.com/fascari/personal-translator/releases/latest).
2. Open it and drag Personal Translator to Applications.
3. Open the app. macOS blocks it this first time, because the app isn't notarized by Apple.
4. Go to System Settings > Privacy & Security, scroll to Security and click Open Anyway. The button is there for about an hour after you try to open the app.
5. Confirm with your password.

Notarization needs a paid Apple Developer account, which this project doesn't have. If you want to check the download first, compare its SHA-256 with the `SHA256SUMS` file of the release:

```bash
shasum -a 256 ~/Downloads/PersonalTranslator-*.dmg
```

## Menu bar

The app stays in the menu bar while it runs. Closing the window only hides it, and your text stays there. Click the icon in the menu bar or the Dock to bring the window back. To quit, press Cmd+Q in the app, or right-click the menu bar icon and choose Quit Personal Translator.

## Updates

When a new version is out, the app says so in its window. Click Update and Restart to install it, and your profiles, settings and history stay. You can also choose Check for Updates… in the app menu, or turn off the automatic check in Settings > General.

After an update, macOS may ask for your login password so the new version can read your ChatGPT sign-in from the Keychain. Choose Always Allow. It asks again after each update, because without an Apple Developer account macOS can't tell that both versions come from the same developer.

The app installs a download only if it matches the checksum of its release. That catches a damaged or changed file, but it doesn't protect you if someone takes over the GitHub account, because they could replace the checksum too.

## Privacy

Your text goes to a provider only when you ask for a result. [PRIVACY.md](PRIVACY.md) lists what the app stores and every connection it makes.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to build the app, run the checks and publish a release.

## License

[MIT](LICENSE)
