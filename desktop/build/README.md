# desktop/build — packaging the desktop Reader

Everything `make desktop-package` / `make desktop-package-windows` need to
turn the `grimoire-reader` binary into installers. The why is in
[ADR-0004](../../docs/adr/0004-desktop-reader-app.md); the release workflow
(`.github/workflows/release.yml`, jobs `desktop` and `desktop-publish`) runs
the same targets and attaches the results to the GitHub Release.

| File | Used for |
|---|---|
| `package.sh` | The packaging script, one function per OS. Output goes to `build/desktop/dist/`. |
| `appicon.svg` | The app icon's source: installed as-is on Linux (hicolor `scalable`). |
| `appicon.png` | 1024×1024 render of `appicon.svg`, with a transparent background: the source for the macOS `.icns` and the Windows `.ico`. |
| `darwin/Info.plist` | The `.app` bundle's plist; `@VERSION@`/`@BUILD@` are filled in by `package.sh`. |
| `linux/io.github.carloslimasis.grimoire.Reader.desktop` | Launcher entry. The file name is the app id (`appID` in `../main.go`), which GTK uses as the Wayland `app_id` — rename one, rename both. |
| `linux/nfpm.yaml` | `.deb` and `.rpm` definition (nfpm, pinned as `NFPM_VERSION` in the Makefile). |
| `windows/installer.nsi` | NSIS setup: per-user install, Start menu shortcut, uninstaller, WebView2 check. |

## Changing the icon

The icon is hand-drawn from the motif study (`assets/art/source/A-motif.jpeg`,
see `docs/ASSETS.md`): the leather grimoire and its violet sigil. To change it, edit
`appicon.svg` and re-render `appicon.png` with a transparent background —
for example with the Chromium Playwright already installs for the e2e suite
(Quick Look's `qlmanage` fills the background white, so don't use that):

```sh
cd web && node -e '
const { chromium } = require("playwright");
(async () => {
  const b = await chromium.launch();
  const p = await b.newPage({ viewport: { width: 1024, height: 1024 } });
  await p.goto("file://" + require("path").resolve("../desktop/build/appicon.svg"));
  await p.screenshot({ path: "../desktop/build/appicon.png", omitBackground: true });
  await b.close();
})();'
```

## Signing

Nothing is signed yet: the `.app` carries an ad-hoc signature (enough for
Apple Silicon to run it) and the Windows binaries none, so Gatekeeper and
SmartScreen warn on first launch (the README explains the steps).
Developer ID signing + notarization and Authenticode would slot in at the
end of `package_darwin` and `package_windows`.
