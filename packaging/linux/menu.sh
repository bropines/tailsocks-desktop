#!/bin/sh
# Show TailSocks, from the folder of this script, in the menu of the desktop
# and in the menus of the file managers, for this user only:
#
#   ./menu.sh add      also after the folder was moved, or after another file
#                      manager was installed
#   ./menu.sh remove
#
# A desktop on Wayland finds the icon of the window here too, and all of them
# find here who opens tailsocks:// links. After --link the app takes nothing
# for an option or a file. It changes two files in the user's own data folder.
# The desktop's own tool may also write its small list there, mimeinfo.cache,
# which stays.
#
# Each file manager that is installed gets one more file, for "Send with
# TailSocks" in its menu:
#
#   Nautilus, Nemo, Caja  a script in their folder for scripts, which their
#                         menu "Scripts" shows
#   Dolphin               a service menu, as KDE describes it
#   Thunar                an entry in "Send To", as Xfce describes it
#
# It only opens the window for sending with the files. Nothing is sent before
# the user has chosen a device there and clicked. After --send the app takes
# everything for a file, whatever it is called, and no name of a file is ever
# read as a command. Folders cannot be sent, and the window says so.
#
# A file that is not from this script is never changed or removed. Remove the
# entries before you delete the folder. Settings, accounts and empty folders
# stay.
set -eu
fail() { echo "menu.sh: $*" >&2; exit 1; }

id=io.github.bropines.tailsocks-desktop # the same as APP_ID in main.rs
here="$(cd "$(dirname "$0")" && pwd -P)"
# A relative path does not count, says the specification.
folder() {
  case "$1" in
    /*) echo "$1" ;;
    *)
      [ -n "${HOME:-}" ] || fail "HOME is not set"
      echo "$HOME/$2"
      ;;
  esac
}
data="$(folder "${XDG_DATA_HOME:-}" .local/share)"
config="$(folder "${XDG_CONFIG_HOME:-}" .config)"
entry="$data/applications/$id.desktop"
icon="$data/icons/hicolor/256x256/apps/$id.png"
dolphin="$data/kio/servicemenus/$id.desktop"
thunar="$data/Thunar/sendto/$id.desktop"
english="Send with TailSocks"
russian="Отправить через TailSocks"
# The menu shows the name of a script's file, so there is only one language.
case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in
  ru*) script="$russian" ;;
  *) script="$english" ;;
esac
nautilus="$data/nautilus/scripts"
nemo="$data/nemo/scripts"
caja="$config/caja/scripts"

# Whether there is something that is not from this script.
foreign() {
  [ -e "$1" ] || [ -L "$1" ] || return 1
  [ -L "$1" ] || [ ! -f "$1" ] || ! grep -qF "$id" "$1"
}

# Does something with each file for a file manager, in both languages.
each() {
  for scripts in "$nautilus" "$nemo" "$caja"; do
    "$1" "$scripts/$english"
    "$1" "$scripts/$russian"
  done
  "$1" "$dolphin"
  "$1" "$thunar"
}
check() { ! foreign "$1" || fail "this file is not from menu.sh, so nothing was changed: $1"; }
remove() {
  if foreign "$1"; then
    echo "This file is not from menu.sh, so it stays: $1" >&2
  else
    rm -f "$1"
  fi
}

# write FILE MODE: writes the input.
write() {
  mkdir -p "${1%/*}"
  rm -f "$1.new"
  cat > "$1.new"
  chmod "$2" "$1.new"
  mv "$1.new" "$1"
  echo "Added: $1"
}

# script COMMAND FOLDER: these file managers give the names of the files as
# arguments, and run the script in their folder.
script() {
  command -v "$1" > /dev/null 2>&1 || return 0
  write "$2/$script" 755 << EOF
#!/bin/sh
# From menu.sh of TailSocks ($id), which can remove it.
# It only opens the window for sending. Everything after --send is a file.
exec "$program" --send "\$@"
EOF
}

case "${1:-}" in
  add)
    program="$here/tailsocks-desktop"
    [ -x "$program" ] || fail "$program is missing"
    [ -f "$here/icon.png" ] || fail "$here/icon.png is missing"
    # In Exec, these would need to be escaped twice. All others are fine, such
    # as those of ~/Загрузки. In a script they would be commands.
    case "$program" in
      *[\"\`\$\\%[:cntrl:]]*) fail "the path has characters that a menu entry cannot hold safely. Move the folder: $here" ;;
    esac
    each check
    mkdir -p "${entry%/*}" "${icon%/*}"
    cp "$here/icon.png" "$icon"
    cat > "$entry.new" << EOF
[Desktop Entry]
Type=Application
Name=TailSocks
Comment=Tailscale client
Comment[ru]=Клиент Tailscale
Exec="$program" --link %u
MimeType=x-scheme-handler/tailsocks;
Icon=$id
Terminal=false
Categories=Network;
StartupWMClass=$id
EOF
    mv "$entry.new" "$entry"
    echo "TailSocks is in the menu: $entry"
    each remove # also the one in the other language
    script nautilus "$nautilus"
    script nemo "$nemo"
    script caja "$caja"
    if command -v dolphin > /dev/null 2>&1; then
      # KDE only uses one that may be executed. "allfiles" is no folder.
      write "$dolphin" 755 << EOF
[Desktop Entry]
Type=Service
MimeType=all/allfiles;
Actions=send
X-KDE-Priority=TopLevel

[Desktop Action send]
Name=$english
Name[ru]=$russian
Icon=$id
Exec="$program" --send %F
EOF
    fi
    if command -v thunar > /dev/null 2>&1; then
      write "$thunar" 644 << EOF
[Desktop Entry]
Type=Application
Name=TailSocks
Icon=$id
Exec="$program" --send %F
EOF
    fi
    command -v update-desktop-database > /dev/null 2>&1 ||
      echo "If tailsocks:// links do not open, install desktop-file-utils and run this again."
    ;;
  remove)
    rm -f "$entry" "$icon"
    each remove
    echo "TailSocks is not in the menus any more. Its folder stays: $here"
    ;;
  *) fail "usage: menu.sh add or menu.sh remove" ;;
esac
# Most desktops notice it by themselves.
if command -v update-desktop-database > /dev/null 2>&1; then
  update-desktop-database "$data/applications" 2> /dev/null || true
fi
