#!/bin/sh
# Собирает dist/WLH.app, установочный образ dist/WLH.dmg и архив dist/WLH-macos.zip (его скачивает само обновление). Версия — из git-тега или первым аргументом: ./build.sh 1.2.0
# UNIVERSAL=1 — сборка сразу под Apple Silicon и Intel (нужна для релиза).
set -eu
cd "$(dirname "$0")"
VERSION=${1:-$(git describe --tags --abbrev=0 2>/dev/null || echo 0.0.0)}
VERSION=${VERSION#v}
APP=dist/WLH.app
FLAGS="-s -w -X github.com/Programator63/WLH/internal/core.Version=$VERSION"

rm -rf dist && mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
if [ "${UNIVERSAL:-}" = 1 ]; then
  CGO_ENABLED=1 GOARCH=arm64 go build -ldflags "$FLAGS" -o dist/wlh-arm64 ./cmd/wlh
  CGO_ENABLED=1 GOARCH=amd64 go build -ldflags "$FLAGS" -o dist/wlh-amd64 ./cmd/wlh
  lipo -create -output "$APP/Contents/MacOS/wlh" dist/wlh-arm64 dist/wlh-amd64
  rm dist/wlh-arm64 dist/wlh-amd64
else
  go build -ldflags "$FLAGS" -o "$APP/Contents/MacOS/wlh" ./cmd/wlh
fi
cp assets/icon.icns "$APP/Contents/Resources/icon.icns"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>WLH</string>
  <key>CFBundleDisplayName</key><string>WLH</string>
  <key>CFBundleIdentifier</key><string>com.programator63.wlh</string>
  <key>CFBundleExecutable</key><string>wlh</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST
codesign --force --deep -s - "$APP" # подпись без сертификата: без неё Apple Silicon программу не запустит
(cd dist && ditto -c -k --keepParent WLH.app WLH-macos.zip)
# образ для скачивания: открыл — перетащил программу в «Программы»
# Вид окна (фон, размер, места значков) лежит готовым в assets/dmg/DS_Store: он привязан к имени тома и к файлу .background/background.tiff.
# Как пересобрать — agents/gotchas.md, раздел про образ.
mkdir -p dist/dmg/.background && cp -R "$APP" dist/dmg/ && ln -s /Applications dist/dmg/Applications
cp assets/dmg/background.tiff dist/dmg/.background/ && cp assets/dmg/DS_Store dist/dmg/.DS_Store
hdiutil create -quiet -volname "WLH Installer" -srcfolder dist/dmg -ov -format UDZO dist/WLH.dmg
rm -rf dist/dmg
echo "Готово: $APP (версия $VERSION), dist/WLH.dmg, dist/WLH-macos.zip"
