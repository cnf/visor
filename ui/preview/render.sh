#!/usr/bin/env bash
# Render the real Panel.qml headlessly, one column per state JSON.
#   ui/preview/render.sh out.png ui/preview/sample.json [more.json ...]
# Needs qml, qtbase plugins and Inter:
#   devenv --option packages:pkgs "kdePackages.qtdeclarative kdePackages.qtbase inter fontconfig" \
#     shell -- ui/preview/render.sh ...
set -euo pipefail
out=$(realpath -m "$1"); shift
files=(); for f in "$@"; do files+=("$(realpath "$f")"); done
QD=$(dirname "$(dirname "$(readlink -f "$(which qml)")")")
QB=$(ls -d /nix/store/*-qtbase-6* | grep -v -- '-dev$' | head -1)
export QML_IMPORT_PATH=$QD/lib/qt-6/qml QT_PLUGIN_PATH=$QB/lib/qt-6/plugins
export QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1
timeout 30 qml "$(dirname "$0")/Preview.qml" -- "$out" "${files[@]}"
