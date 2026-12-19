<p align="center">
  <img src="assets/mark.svg" width="82" height="82" alt="">
</p>

# Velox

[Français](README.md)

Velox is a portable desktop app for Windows 10 and 11 x64. It measures latency when the line is idle and during transfers, shows where a problem comes from, and lets you test the effect of a network priority on an open application.

**[Download Velox.exe for Windows 10 and 11 x64](https://github.com/axl01mng/Velox/releases/latest/download/Velox.exe)** · [SHA-256 checksum](https://github.com/axl01mng/Velox/releases/latest/download/SHA256.txt) · [Release notes (French)](https://github.com/axl01mng/Velox/releases/latest)

![Velox dashboard: speeds, ping, jitter and live latency](docs/accueil-en.png)

| Focus on a game | Session report | Difficult hours |
| --- | --- | --- |
| ![Choosing the priority game and the uploads to limit](docs/focus-en.png) | ![Chart, spikes and likely cause after a game](docs/session-en.png) | ![One week of measurements, hour by hour](docs/heures-en.png) |

These pictures show demo data.

Velox follows the display language of Windows: French, or English for every other language. To change it, open **Settings → Application**.

## Getting started

1. Start `Velox.exe` from a personal folder. Velox uses Microsoft Edge WebView2, usually already present, and offers to install it if needed.
2. Choose **Run a test**. The results compare your ping when idle, downloading and uploading, with a grade from A to F.
3. In **Focus**, select an open application, choose a duration and check which programs will have their uploads limited.
4. Click **Turn on Focus** and approve the Windows prompt.
5. To measure the effect of a boost, open **History → Compare**. Start the upload that usually bothers you first.

Velox can reduce ping spikes when other uploads fill the line. The gain depends on your traffic and on the network, and Velox does not guarantee any.

## What Velox shows

- **Where the problem comes from.** Velox also pings your router. If it slows down together with the Internet, the problem is at home, often the Wi-Fi. If it stays fast, the problem is the line or the provider.
- **Difficult hours.** Once you turn it on in **History → Hours**, Velox measures the connection every minute and shows when it gets worse over several days.
- **Session reports.** Median, spikes, losses and worst moment of each boost or Focus. **Worst moments** compares each spike with the traffic of this PC and the reply of the router, then gives a likely cause: a large upload, a large download, the Wi-Fi or the line. This remains an estimate.
- **Wi-Fi.** Live signal, band and advice, from **Optimization → Network advice** or from the result of a test. Move around with the PC to compare places.
- **Report for your provider.** **History → Export** creates a page to print or save as a PDF: speeds compared with your plan, ping, difficult hours and outages. It names no program.
- **Traffic analysis.** Which programs use the line during 10 seconds, whether Windows marks the packets of the priority app, and the delay to the game server when it answers pings.
- **Icon near the clock.** Live latency, a way to stop the session, and a suggestion to turn on Focus when a known game starts. Nothing turns on without your approval.
- **Your own games.** Velox knows 49 games. Pick any other program in **Focus** and turn on **Suggest at launch** to add it. Velox remembers the duration and the limit you chose for each one.
- **Start with Windows.** Off by default. Velox then starts hidden near the clock and runs no test until you open the window.

## Privacy

Measurements go to Cloudflare (`1.1.1.1` and `speed.cloudflare.com`), which receives your IP address. A full test uses up to 270 MB, or less than 20 MB with **Limit data** in the settings. A quick test of up to 2.5 MB runs at startup. The live chart sends about one ping every 2 seconds while you look at it, the icon near the clock one every 5 seconds, a session one per second, and the difficult hours five per minute. The traffic analysis may send up to five pings to the server of your game. The Wi-Fi window pings your router once per second while it is open. It reads the signal, the band and the link speed, never the name of the network. During a session, Velox also reads the total upload and download counters of Windows to explain spikes. The update check contacts GitHub once a day. Each of these can be turned off in Velox.

Your history, reports and settings stay in `%LOCALAPPDATA%\Velox`. The names of open programs and the traffic analysis never leave your PC.

## Unknown publisher warning

`Velox.exe` has no Authenticode certificate, so Windows may show "Unknown publisher". GitHub Actions builds each release from the public code of this repository, and [axl01mng](https://github.com/axl01mng) publishes it by hand. To check a download with [GitHub CLI](https://cli.github.com/):

```powershell
gh attestation verify Velox.exe --repo axl01mng/Velox --signer-workflow axl01mng/Velox/.github/workflows/windows-release.yml
```

## Uninstall

If you turned on **Start with Windows**, turn it off first in **Settings → Application**. Quit Velox, delete `Velox.exe` and its older `.bak` copies, then the `%LOCALAPPDATA%\Velox` folder. Velox installs no service.

## Build from source

Install [Go](https://go.dev/dl/) 1.27.3 or later and [Node.js](https://nodejs.org/) 22 or later, then run:

```sh
npm ci
npm test
npm run windows
```

The result is `dist/Velox.exe`. The source texts are in French and their translations in `web/en.json`. The [French README](README.md) describes the code and the tests in detail.
