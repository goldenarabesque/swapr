<img src="docs/banners/title.webp" alt="Swapr, VALORANT and League of Legends account switcher: one click, another account" width="100%">

**One click, another account.** Swapr is a free, open source **VALORANT account switcher** for Windows. It works for every game of the Riot Client: League of Legends, TFT and Legends of Runeterra too. Fast, private, and no password stored.

**[Download](../../releases/latest)** · **[Website](https://swapr.majhul.xyz/)** · **[AlternativeTo](https://alternativeto.net/software/swapr/)** · **[Report a bug](../../issues/new?template=bug_report.yml)**

<p align="center">
  <a href="../../releases/latest"><img src="https://img.shields.io/github/downloads/goldenarabesque/swapr/total?style=flat-square&label=downloads&labelColor=18181b&color=3f3f46" alt="Total downloads"></a>
  <a href="../../releases/latest"><img src="https://img.shields.io/github/v/release/goldenarabesque/swapr?style=flat-square&label=release&labelColor=18181b&color=3f3f46" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%7C%2011-3f3f46?style=flat-square&labelColor=18181b" alt="Windows 10 and 11">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/goldenarabesque/swapr?style=flat-square&labelColor=18181b&color=3f3f46" alt="MIT License"></a>
</p>


<p align="center">
  <img src="docs/demo-en.webp" alt="Switching account in Swapr: one click on Play, then Ctrl+4, and the window takes the colours of each new account's card" width="420">
</p>

<p align="center">
  <img src="docs/screenshot-en.png" alt="Swapr: active session with player card, rank and level, and the list of saved accounts" width="260">
  <img src="docs/empty-en.png" alt="Swapr on first launch: no accounts yet, with the steps to save one" width="260">
</p>

<img src="docs/banners/features.webp" alt="Features" width="100%">

- **Your card, everywhere** (new in 2.0): Swapr opens in its own window, with no title bar, and takes on the colours of the signed-in account's player card, blurred behind frosted glass. Switch accounts and the whole window changes with it.
- **Switch in one click**: Swapr closes the Riot Client, swaps the saved session, then opens the Riot Client, VALORANT or League of Legends.
- **Your accounts, your order, your keyboard**: drag the **⠿** handle on the left of a card to reorder your accounts (or focus it and use ↑ ↓). Hold **Ctrl** to see each account's number, and press **Ctrl+1** to **Ctrl+9** to switch without the mouse. The tray menu and the taskbar list follow the same order.
- **See who is on which account**: the active session shows what the signed-in account is doing (in the menus, in queue, agent select, in a match). If your saved accounts are friends with the one signed in, a card shows **In a match elsewhere** or **Online elsewhere** when someone uses that account on another device, and Swapr asks before switching to it, so that person isn't signed out. Riot only shows the state of friends: add your accounts as friends of each other.
- **Sign in again, before it fails**: an account whose saved session no longer signs in (after "Sign out" in the Riot Client, say) shows **Sign in again**, and its button walks you through it.
- **Cards that stay up to date, VALORANT and LoL**: while VALORANT or the League of Legends client is open, Swapr reads the signed-in account's rank and level (and its player card or League profile icon) every 30 seconds and updates its card, no click needed. Pick **LoL** in "After switching, open" and the cards show League rank, level and icon, with the account's League profile background (the splash art picked in the client) on the big card.
- **Lives next to the clock**: closing the window keeps Swapr in the notification area (or quits it, if you turn on **Quit Swapr when I close the window** in Settings). Right-click its icon to see your accounts, each with its player card and the current one marked, and switch in one click (or press 1 to 9). The same menu has **Open Swapr**, **Settings** and **Quit**, which closes it for good. On Windows 11 (22H2 and later) the menu is Swapr's own, in frosted glass tinted with the signed-in account's card, like the window.
- **Switch from the taskbar too**: pin Swapr to the taskbar and right-click its icon for the same list.
- **Opens with Windows, if you want**: turn on **Open Swapr when Windows starts** in **Settings** (the gear button, also in the icon's menu). Swapr opens its window and puts its icon next to the clock as soon as you sign in.
- **Copy your VALORANT settings to your other accounts**: crosshairs, keybinds, sensitivity and everything else. Open the **⋯** menu of the account signed in, pick **Copy VALORANT settings**, choose the accounts, and each one gets them the next time you switch to it. Each account's own settings are saved first, and **Put back previous settings** undoes it. This uses Riot's settings service with your own session, unofficially (see the FAQ).
- **Stats in one click**: open any account's tracker.gg profile (VALORANT) or op.gg profile (League of Legends, on the server you pick) in your browser. The Stats button follows the game picked in "Open after switching".
- **Built to be safe**: sessions are encrypted with Windows DPAPI, a backup is made before every switch, and no password is ever stored.
- **Updates in one click (optional)**: turn on **Check at startup** in **Settings** to see a banner when a new version is out. **Install** downloads it from GitHub, checks its SHA-256 against `SHA256SUMS.txt` and the digest GitHub shows, puts it in place of `Swapr.exe` and restarts Swapr. Nothing is installed without your click.
- **No installer, no account, no telemetry**: one .exe, open source.
- **French and English**: follows your Windows language.

If Swapr saves you a few logins, a ⭐ on GitHub helps other players find it.

<a name="download"></a>

<img src="docs/banners/download.webp" alt="Download" width="100%">

1. Grab `Swapr-vX.Y.Z-windows-x64.zip` from the [latest release](../../releases/latest).
2. Extract it (right-click → *Extract All*) and run `Swapr.exe`.

Requires Windows 10 or 11. Swapr's window is drawn by WebView2, the web view built into Windows (it comes with Microsoft Edge). If WebView2 can't start, Swapr opens in an Edge app window instead, with a separate profile: your usual Edge is not touched.

The `.exe` isn't code-signed yet, so Windows SmartScreen may show *“Windows protected your PC”*: click **More info** → **Run anyway**. Swapr will apply again to the [SignPath Foundation](https://signpath.org/) free signing program for open-source projects once it is better established (see [CODE_SIGNING.md](CODE_SIGNING.md)).

<img src="docs/banners/how-to-use.webp" alt="How to use" width="100%">

1. In the Riot Client, sign in with **Stay signed in** checked.
2. In Swapr, click **Save**. The Riot ID (Name#TAG) is suggested as the account name.
3. To add another account, click **Add an account**: the Riot Client reopens on the sign-in screen. Sign in (again with **Stay signed in**), then click **Save**.
4. To switch, click **Play** on an account's card (or double-click it). The bar at the bottom picks what opens next: Riot Client, VALORANT, LoL or nothing.
5. Even faster: right-click Swapr's icon next to the clock (or Swapr pinned to the taskbar) and click an account. Swapr switches in the background and opens what you picked in step 4. If a game is open, it asks before closing it. On Windows 11, drag the icon out of the **^** overflow to keep it in sight.

> **Never click “Sign out” in the Riot Client.** Riot then invalidates that account's saved session. Always switch through Swapr.

<img src="docs/banners/is-it-safe.webp" alt="Is it safe?" width="100%">

You don't have to trust us: the code is short and readable, and every release is built by GitHub Actions from the tagged source.

**What Swapr reads and writes**

- Only these files in `%LocalAppData%\Riot Games\Riot Client\`: `Data\RiotGamesPrivateSettings.yaml`, `Data\RiotClientPrivateSettings.yaml`, `Data\Cookies\`, `Data\Sessions\`, `Config\RiotClientSettings.yaml`, plus its own `Swapr-ID.txt`.
- Its own data in `%AppData%\Swapr\`: saved sessions (encrypted with DPAPI: only your Windows session, on this PC, can read them), automatic encrypted backups (last 10), account names, and cached player card images and League profile icons. If you use **Copy VALORANT settings**: the copied settings and each account's settings from before the last copy, in `reglages\`.
- Its window's data in `%LocalAppData%\Swapr\`: WebView2 keeps the window's cache in `WebView2\`, and `window.log` and `menu.log` note how the window and the clock menu opened (a few lines, replaced at each launch, handy for bug reports). If Swapr ever falls back to an Edge app window, that window's profile is in `Window\`.
- A `Swapr` shortcut in your own Start menu (`%AppData%\Microsoft\Windows\Start Menu\Programs\Swapr.lnk`), so Windows search lists Swapr as an app instead of `Swapr.exe`. No admin rights, it follows the .exe if you move it, and you can turn it off in **Settings**, which deletes it. If you stop using Swapr, turn it off first (or delete the shortcut).
- Its taskbar jump list (the accounts you see when you right-click Swapr pinned to the taskbar), written through the Windows Shell like any app's. It holds account names and Riot IDs only, never a session. Small `.ico` copies of the player cards sit next to the cached images.
- The League of Legends client's `lockfile`, in the game's folder, only while that client is open: it says on which local port the client answers.
- Only when you click **Install** on a new version: the new `Swapr.exe` in place of the old one, which stays next to it as `Swapr.exe.old` until Swapr starts again.
- Only if you turn on **Open Swapr when Windows starts** (off by default): a `Swapr` value in `HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Run`, the per-user list Task Manager shows under **Startup apps**. Turning the option off deletes it.
- It never reads browsers, Discord, passwords or any other app's data. It never reads or modifies a running game (it only closes one after you confirm), and never touches Vanguard.

**Every network connection**

| Where | Why |
| --- | --- |
| `127.0.0.1` (Swapr itself) | The interface talks to the .exe through a local server on a random port, protected by a secret token that changes at every launch. Not reachable from the network. |
| `127.0.0.1` (Riot Client local API) | To know which account is signed in (Riot ID), to read the presence list (your own VALORANT presence: player card, rank, level; what the signed-in account and its friends are doing, to spot a saved account in use elsewhere), to ask the Riot Client to close cleanly, and, when you pick VALORANT or League after a switch, to press its Play button for you once the account is signed in, only if the game is installed and at most three times (the Riot Client no longer starts the game on its own). Only when you use **Copy VALORANT settings**: to get the signed-in account's session for Riot's settings service (next line). |
| `player-preferences-euc1.pp.sgp.pvp.net`, or `playerpreferences.riotgames.com` if the first doesn't answer (Riot's settings service) | Only when you use **Copy VALORANT settings** or **Put back previous settings**: reads or writes the signed-in account's VALORANT settings, with that account's own session, like the game does. Swapr first checks the session belongs to the right account. The session is kept in memory for that request only, never saved or logged. |
| `127.0.0.1` (League of Legends client local API) | Only while the League client is open: reads the signed-in account's level, profile icon, rank and profile background, and those two pictures (served by the client itself), to show them on its card. |
| `media.valorant-api.com` | Downloads player card images (community asset service). Only the card ID is sent. |
| `tracker.gg`, `op.gg` | Opened in your browser, only when you click **Stats**. |
| `api.github.com` | Only if you turn on **Check at startup** (off by default) or click **Check now** in Settings: reads the version number of the latest Swapr release and the SHA-256 GitHub shows for its `Swapr.exe`. Nothing about you or your accounts is sent. |
| `github.com`, then GitHub's download servers (`*.githubusercontent.com`) | Only when you click **Install** on a new version: downloads that release's `Swapr.exe` and `SHA256SUMS.txt`. Swapr follows no other address. |

No telemetry, no analytics. Update checks are off unless you turn them on.

**Verify a download**

- Compare the SHA-256 of your file with `SHA256SUMS.txt` in the release: `Get-FileHash Swapr.exe` in PowerShell.
- Or check the GitHub build attestation: `gh attestation verify Swapr.exe --repo goldenarabesque/swapr`.

**Antivirus warnings and SmartScreen**

Swapr is not code-signed yet. Windows SmartScreen may therefore show "Windows protected your PC" (click **More info**, then **Run anyway**), and a few antivirus engines may flag it on heuristics alone: an unsigned program that closes another program and reads files in AppData looks suspicious to some of them. These are false positives. Swapr is never packed, encrypted or obfuscated, so the file you download is exactly what this source code compiles to.

To check for yourself, upload `Swapr.exe` to [VirusTotal](https://www.virustotal.com) and compare its SHA-256 with `SHA256SUMS.txt`. If an engine flags it, please open an issue with the VirusTotal link so the false positive can be reported to that vendor.

<img src="docs/banners/build.webp" alt="Build from source" width="100%">

Install [Go](https://go.dev/dl/), then:

```
go test ./...
go build -trimpath -ldflags="-H windowsgui" -o Swapr.exe .
```

To work on the interface without Windows: `go run -tags devui .`, then open http://127.0.0.1:8765/auth?t=dev (fake accounts; `DEV_LANG=en|fr`, `DEV_MODE=empty|unsaved`, `DEV_GAME=1`, `DEV_LOL=1`, `DEV_ELSEWHERE=1`, `DEV_SIGNEDOUT=1`, `DEV_UPDATE=1`, `DEV_SLOW=4` to slow the fake delays down for filming).

| Path | Role |
| --- | --- |
| `ui/` | Interface (HTML, CSS, JS, bundled fonts) |
| `ui.go` | Local server, interface API, live progress |
| `switcher.go` | Save, add, switch, safety checks |
| `riot.go` | Riot Client session files: read, pack, verify, restore |
| `store.go` | Accounts, encrypted sessions, backups |
| `localapi.go`, `valorant.go` | Riot Client local API, VALORANT presence, tracker.gg and op.gg links |
| `presence.go`, `signedout.go` | What accounts are doing (signed-in account and friends), saved sessions that no longer sign in |
| `lolclient.go` | League of Legends client local API: level, profile icon, rank, profile background |
| `profiles.go` | Keeps the cards up to date while VALORANT or the League client is open |
| `valsettings.go` | Copy VALORANT settings between accounts (applied at the next switch, after saving the target's own settings) |
| `play.go` | Presses the Riot Client's Play button after a switch, once the account is signed in, if the game is installed |
| `prefsapi.go` | Reads and writes an account's VALORANT settings on Riot's settings service, with the session the Riot Client gives |
| `update.go`, `selfupdate.go` | Optional update check (latest release on GitHub) and one-click install (download, SHA-256 checks, replace, restart) |
| `shortcut.go`, `shortcut_windows.go` | Start menu shortcut (Windows Shell IShellLink, no script) |
| `tray.go`, `tray_windows.go` | Icon next to the clock and its menu (Shell_NotifyIcon, plain Win32) |
| `traymenu.go`, `traymenu_windows.go`, `fontwoff.go` | The glass menu of that icon on Windows 11: laid out and painted by Swapr on the system backdrop, words drawn by Windows with the bundled Inter fonts |
| `jumplist.go`, `jumplist_windows.go`, `jumpswitch.go`, `icon.go` | Taskbar jump list (ICustomDestinationList), `--switch` handed to the running Swapr through its local API, player-card icons |
| `startup.go`, `startup_windows.go` | Open Swapr when Windows starts (per-user Run registry value) |
| `appwindow_windows.go`, `webview2_windows.go`, `window_windows.go` | Swapr's own window: WebView2 loaded and driven through COM by hand (no cgo), no title bar, its own caption buttons; the Edge app window as a fallback |
| `main_windows.go`, `system_windows.go`, `dpapi_windows.go` | Windows launcher, processes, DPAPI |
| `tools/mkwinres/`, `assets/` | Icon, version information and manifest of the .exe (`rsrc_windows_amd64.syso`, regenerated with `go run ./tools/mkwinres -version 1.0.2`) |
| `*_test.go` | Tests (also run on Linux and macOS) |

<img src="docs/banners/faq.webp" alt="FAQ" width="100%">

**Can I get banned?** Swapr only swaps the Riot Client's session files while it is closed. It does not inject anything, does not read game memory and never touches Vanguard. Use it for your own accounts: sharing or selling accounts is against Riot's Terms of Service. This is not a guarantee: use it at your own risk.

**Is copying VALORANT settings safe?** Swapr reads and writes the document VALORANT keeps for each account on Riot's settings service (`Ares.PlayerSettings`), using the session of the account signed in to the Riot Client, like the game does. The Riot Client's local API no longer hands this document to other apps, so this is the only way; open source tools such as ValorantCC work the same way. This is not an official Riot API: Riot doesn't support it and could change it, and copying would then stop working. It gives no advantage and reveals nothing hidden, it only runs when you ask for it, and the settings of the account being changed are always saved first. Other tools do the same, but as with the rest of Swapr, there's no guarantee from Riot.

**The Riot Client asks for my password after switching.** That account was saved without **Stay signed in**, or someone clicked **Sign out**. Swapr spots it: the card shows **Sign in again**. Click its **Sign in** button, sign in with **Stay signed in** checked, then click **Save**.

<img src="docs/banners/legal.webp" alt="Legal" width="100%">

Swapr isn't endorsed by Riot Games and doesn't reflect the views or opinions of Riot Games or anyone officially involved in producing or managing Riot Games properties. Riot Games and all associated properties are trademarks or registered trademarks of Riot Games, Inc.

Swapr is free and released under the [MIT License](LICENSE). Bundled fonts (Inter, Inter Display) are under the SIL Open Font License 1.1.
