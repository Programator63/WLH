#!/bin/sh
# Пересобирает assets/dmg/DS_Store — вид окна установочного образа. Нужен только после правки раскладки; обычная сборка (build.sh) Finder не трогает.
# Запуск: assets/dmg/layout.sh путь/к/WLH.app [Y значков]. Других томов «WLH Installer» в это время быть не должно: Finder различает тома по имени.
set -eu
APP=$(cd "$1" && pwd); cd "$(dirname "$0")"
Y=${2:-190}
T=$(mktemp -d)
mkdir -p "$T/src/.background"; cp -R "$APP" "$T/src/WLH.app"; ln -s /Applications "$T/src/Applications"; cp background.tiff "$T/src/.background/"
# с запасом места: в образ без свободного места Finder раскладку молча не сохраняет
hdiutil create -quiet -size 60m -fs HFS+ -volname "WLH Installer" -srcfolder "$T/src" -format UDRW "$T/t.dmg"
M=$(hdiutil attach "$T/t.dmg" 2>/dev/null | grep -o '/Volumes/.*$')
osascript <<OSA
tell application "Finder"
  tell disk "WLH Installer"
    open
    delay 1
    set w to container window
    set current view of w to icon view
    try
      set toolbar visible of w to false
      set statusbar visible of w to false
    end try
    -- закрыть и открыть заново: иначе места значков иногда пишутся со сдвигом на высоту ещё не убранной панели
    close w
    delay 1
    open
    delay 1
    set w to container window
    set bounds of w to {200, 140, 860, 568}
    set vo to icon view options of w
    set arrangement of vo to not arranged
    set icon size of vo to 112
    set text size of vo to 13
    set background picture of vo to file ".background:background.tiff"
    set position of item "WLH.app" to {170, $Y}
    set position of item "Applications" to {490, $Y}
    try -- папку фона видят те, у кого Finder показывает скрытые файлы: уводим её за край окна
      set position of item ".background" to {330, 900}
    end try
    update without registering applications
    delay 3
    try
      close w
    end try
  end tell
end tell
OSA
sync; sleep 3; hdiutil detach -quiet "$M"; sleep 1
M=$(hdiutil attach -nobrowse "$T/t.dmg" 2>/dev/null | grep -o '/Volumes/.*$')
cp "$M/.DS_Store" DS_Store; hdiutil detach -quiet "$M"; rm -rf "$T"
echo "assets/dmg/DS_Store обновлён"
