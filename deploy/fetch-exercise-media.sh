#!/usr/bin/env bash
# Pobiera zdjęcia ćwiczeń (free-exercise-db, domena publiczna) do <katalog>/ex/<id>/{0,1}.jpg.
# Użycie: fetch-exercise-media.sh [katalog]   (domyślnie ./data/media)
set -euo pipefail
DEST="${1:-./data/media}"
URL="https://codeload.github.com/yuhonas/free-exercise-db/tar.gz/refs/heads/main"
mkdir -p "$DEST/ex"
if tar --version 2>/dev/null | grep -q "GNU tar"; then
  curl -fsSL -4 "$URL" | tar -xzf - -C "$DEST/ex" --strip-components=2 --wildcards 'free-exercise-db-main/exercises/*/*.jpg'
else
  curl -fsSL "$URL" | tar -xzf - -C "$DEST/ex" --strip-components=2 'free-exercise-db-main/exercises/*/*.jpg'
fi
echo "zdjęć: $(find "$DEST/ex" -name '*.jpg' | wc -l) w $DEST/ex"
