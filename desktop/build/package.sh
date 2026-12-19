#!/usr/bin/env bash
# Packages the desktop Reader (ADR-0004) for one OS into build/desktop/dist/.
#
#   desktop/build/package.sh darwin    universal (arm64 + x86_64) .app in a .dmg
#   desktop/build/package.sh linux     .deb, .rpm and a .tar.gz for the host arch
#   desktop/build/package.sh windows   x86_64 setup .exe (cross-builds from any OS)
#
# Run through `make desktop-package` / `make desktop-package-windows`, which
# embed the web UI first and pin the helper tools. Expects, from the
# environment:
#   VERSION            e.g. 1.2.3 (a leading "v" is dropped); default: git describe
#   NFPM_VERSION       nfpm module version (linux)
#   GOWINRES_VERSION   go-winres module version (windows)
# Helper tools run through `go run module@version`, so the only things to
# install are the native ones: Xcode command line tools (darwin), GTK 4 +
# WebKitGTK 6.0 dev packages (linux), makensis (windows).
#
# Nothing is signed yet: macOS builds are ad-hoc signed only and Windows
# builds not at all — see the README's "Desktop app" section for what that
# means for users.
set -euo pipefail

target=${1:?usage: package.sh darwin|linux|windows}

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
version=${version#v}
# Package formats need a version that starts with a number; an untagged
# checkout's describe output is just a commit hash.
if ! [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+ ]]; then
  version="0.0.0-$version"
fi
# The x.y.z part alone, for the fields that only accept dotted integers
# (macOS bundle versions, Windows file versions).
numeric=$(grep -oE '^[0-9]+\.[0-9]+\.[0-9]+' <<<"$version")

dist=build/desktop/dist
work=build/desktop/work
rm -rf "$work"
mkdir -p "$dist" "$work"

app="Grimoire Reader"
bin=grimoire-reader
ldflags="-s -w"

# Same flags as `make desktop`: the embedded UI, reproducible paths.
build() { # build <output> [extra go build args...]
  local out=$1
  shift
  (cd desktop && go build -tags embedweb -trimpath "$@" -o "$root/$out" .)
}

package_darwin() {
  # Go's toolchain links for macOS 13, so that's the floor for everything
  # cgo compiles too (otherwise ld warns about mismatched objects).
  export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0
  export CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
  for arch in arm64 amd64; do
    GOARCH=$arch build "$work/$bin-$arch" -ldflags "$ldflags"
  done

  local bundle="$work/dmg/$app.app"
  mkdir -p "$bundle/Contents/MacOS" "$bundle/Contents/Resources"
  lipo -create -output "$bundle/Contents/MacOS/$bin" "$work/$bin-arm64" "$work/$bin-amd64"
  sed -e "s/@VERSION@/$numeric/" -e "s/@BUILD@/$numeric/" \
    desktop/build/darwin/Info.plist >"$bundle/Contents/Info.plist"
  plutil -lint "$bundle/Contents/Info.plist" >/dev/null

  local iconset="$work/icons.iconset"
  mkdir -p "$iconset"
  for size in 16 32 128 256 512; do
    sips -z $size $size desktop/build/appicon.png --out "$iconset/icon_${size}x${size}.png" >/dev/null
    sips -z $((size * 2)) $((size * 2)) desktop/build/appicon.png --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns -o "$bundle/Contents/Resources/icons.icns" "$iconset"

  # Ad-hoc signature over the whole bundle (Info.plist and resources
  # included). Not a Developer ID: Gatekeeper still asks on first open.
  codesign --force --deep --sign - "$bundle"
  codesign --verify --deep --strict "$bundle"

  ln -s /Applications "$work/dmg/Applications"
  local dmg="$dist/GrimoireReader-$version-macos-universal.dmg"
  rm -f "$dmg"
  hdiutil create -quiet -volname "$app" -srcfolder "$work/dmg" -fs HFS+ -format UDZO -ov "$dmg"
  echo "$dmg"
}

package_linux() {
  export CGO_ENABLED=1
  local goarch
  goarch=$(go env GOARCH)
  build "build/desktop/$bin" -ldflags "$ldflags"

  local archname=$goarch
  [[ $goarch == amd64 ]] && archname=x86_64
  local tree="$work/GrimoireReader-$version-linux-$archname"
  mkdir -p "$tree"
  cp "build/desktop/$bin" LICENSE "$tree/"
  cp desktop/build/linux/*.desktop "$tree/"
  cp desktop/build/appicon.svg "$tree/io.github.carloslimasis.grimoire.Reader.svg"
  tar -C "$work" -czf "$dist/$(basename "$tree").tar.gz" "$(basename "$tree")"
  echo "$dist/$(basename "$tree").tar.gz"

  for packager in deb rpm; do
    VERSION=$version ARCH=$goarch go run "github.com/goreleaser/nfpm/v2/cmd/nfpm@${NFPM_VERSION:?}" \
      package --config desktop/build/linux/nfpm.yaml --packager "$packager" --target "$dist/"
  done
}

package_windows() {
  command -v makensis >/dev/null || {
    echo "makensis not found (apt install nsis / brew install makensis)" >&2
    exit 1
  }
  local winres="go run github.com/tc-hib/go-winres@${GOWINRES_VERSION:?}"

  # Icon, version info and a manifest (per-monitor DPI awareness, common
  # controls v6) go into the exe as a .syso that `go build` links in. It's
  # generated next to main.go, so remove it whatever happens.
  trap 'rm -f "$root"/desktop/rsrc_windows_*.syso' EXIT
  $winres simply --arch amd64 --out desktop/rsrc --manifest gui \
    --icon desktop/build/appicon.png \
    --product-name "$app" --file-description "$app" \
    --product-version "$numeric.0" --file-version "$numeric.0" \
    --copyright "Copyright (c) 2026 Carlos Lima" --original-filename "$bin.exe"

  # Wails on Windows is pure Go (go-webview2), so no cgo and no Windows
  # host needed.
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 build "$work/$bin.exe" -ldflags "$ldflags -H windowsgui"

  # NSIS wants an .ico; reuse the multi-size one go-winres just built.
  $winres extract --dir "$work/res" "$work/$bin.exe"
  local icons=("$work"/res/*.ico)
  cp "${icons[0]}" "$work/app.ico"
  local setup="$dist/GrimoireReader-$version-windows-x86_64-setup.exe"
  # makensis aborts (std::bad_alloc) under an unset or "C" locale.
  LC_ALL=C.UTF-8 makensis -V2 \
    "-DVERSION=$version" "-DVIVERSION=$numeric.0" \
    "-DEXE=$root/$work/$bin.exe" "-DICON=$root/$work/app.ico" \
    "-DOUTFILE=$root/$setup" \
    desktop/build/windows/installer.nsi
  echo "$setup"
}

case $target in
darwin | linux | windows) "package_$target" ;;
*)
  echo "unknown target: $target (want darwin, linux or windows)" >&2
  exit 2
  ;;
esac
