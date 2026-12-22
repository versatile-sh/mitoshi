#!/usr/bin/env bash
set -euo pipefail

fits() {
  local need file
  for need in $NEEDS; do
    case "$need" in
      /* | "~"/*) file=$(compgen -G "${need/#\~/$HOME}" | head -n 1) ;;
      *) file=$(command -v "$need" || true) ;;
    esac
    if [ -z "$file" ] || ldd "$file" 2>/dev/null | grep 'not found'; then
      echo "$need does not work on this machine"
      return 1
    fi
  done
}

if [ "$HIT" = true ]; then
  sudo tar --zstd -xf "$FILE" -C /
  sudo ldconfig
  if fits; then
    echo "from the cache, $(du -h "$FILE" | cut -f1)"
    exit 0
  fi
  echo "::warning::the cached packages do not fit this machine, so they are installed again"
fi

start=$(mktemp)
sleep 0.01
bash -euo pipefail -c "$INSTALL"
fits
mkdir -p "$(dirname "$FILE")"
sudo find /etc /usr /opt -xdev \( -path /usr/share/doc -o -path /usr/share/man -o -path /etc/ld.so.cache \) -prune \
  -o \( -type f -o -type l \) -cnewer "$start" -print0 |
  sudo tar --zstd --null --no-recursion -cf "$FILE" --files-from=-
sudo chown "$(id -u)" "$FILE"
echo "installed, $(du -h "$FILE" | cut -f1) kept for the next run"
