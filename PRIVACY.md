# Privacy

Personal Translator runs on your Mac. It has no server of its own, no telemetry and no analytics, so its developer receives nothing from you.

## Where your text goes

The app sends text only after you ask for a result or refine one. Each request carries the text, the languages, the tone and the voice profile you chose, including its examples. A refinement also carries the previous result and your instruction.

| Provider | Where it goes |
|---|---|
| ChatGPT | `api.openai.com`, under your own ChatGPT account and OpenAI's terms. The app asks OpenAI not to store the response. |
| Ollama | The address in Settings, which is your own Mac unless you change it. The app warns you when the address is on another machine. |

If you fill the fallback list, a request that fails goes to the next provider on it. The list starts empty. A profile marked as local only is sent only to Ollama on this Mac.

## Other connections

| Connection | When | What it sends |
|---|---|---|
| `auth.openai.com` | When you sign in or out, and when your session is renewed | What the sign-in needs, including a random identifier of this installation |
| `api.openai.com` | To list the models, once you are connected | Your access token |
| Ollama address | To find Ollama and list its models | No text |
| `api.github.com` and GitHub's download servers | When the app opens, once a day while it runs, and when you check for or install an update | A plain request for the latest release. It has no text, account or identifier, but GitHub sees your IP address, as any site does. |

You can turn off the automatic update check in Settings > General. With it off, the app contacts GitHub only when you choose Check for Updates… and when you install what it found.

## What stays on your Mac

| Data | Where |
|---|---|
| ChatGPT tokens | The macOS Keychain, never in a file |
| Profiles, settings, the name and email of the connected account | `~/Library/Application Support/PersonalTranslator/app.db` |
| History | The same file, only while Save history is on |

If you turn on Open at login, macOS keeps the app in its own list of login items. The app stores nothing about it.

History is off until you turn it on. It holds the source text, the result and how each one was made. You can delete one entry or all of them, or have old entries deleted after 7, 30 or 90 days. Deleting an entry also erases its text from the file.

The app doesn't encrypt that file. Only your macOS user can read it, and FileVault encrypts the whole disk if you turn it on.

The app never writes your text, results or tokens to a log.

## Removing everything

1. Disconnect ChatGPT in the app, which ends the session and deletes the tokens from the Keychain.
2. Turn off Open at login in Settings > General, if it is on.
3. Delete Personal Translator from Applications.
4. Delete the folder `~/Library/Application Support/PersonalTranslator`.
5. Delete `~/Library/WebKit/com.fascari.personaltranslator` and `~/Library/Caches/com.fascari.personaltranslator`, which macOS creates for the window of the app.
