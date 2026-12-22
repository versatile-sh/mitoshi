#!/usr/bin/env bash
# Installs system packages and keeps their files, or puts the kept files back.
set -euo pipefail

file=$HOME/.cache/packages/$NAME.tar.zst

fits() {
  local need found
  for need in $NEEDS; do
    case "$need" in
      /* | "~"/*) found=$(compgen -G "${need/#\~/$HOME}" | head -n 1 || true) ;;
      *) found=$(command -v "$need" || true) ;;
    esac
    if [ -z "$found" ] || ldd "$found" 2>/dev/null | grep 'not found'; then
      echo "$need does not work on this machine"
      return 1
    fi
  done
}

installed() {
  dpkg-query --show --showformat '${binary:Package} ${Version}\n' | sort
}

if [ "$HIT" = true ]; then
  sudo tar --zstd -xf "$file" -C /
  sudo ldconfig
  if fits; then
    echo "$NAME: put back from the cache, $(du -h "$file" | cut -f1)"
    exit 0
  fi
  echo "::warning::the kept files of $NAME do not fit this machine, so the packages are installed again"
fi

start=$(mktemp)
before=$(installed)
bash -euo pipefail -c "$INSTALL"
fits
mkdir -p "$(dirname "$file")"
{
  comm -13 <(echo "$before") <(installed) | cut -d ' ' -f 1 | xargs -r dpkg --listfiles
  find /etc/alternatives /etc/fonts /usr/bin -cnewer "$start" 2>/dev/null || true
} | sort -u | grep '^/[^.]' | grep -v '^/usr/share/\(doc\|info\|locale\|man\)/' | tr '\n' '\0' |
  sudo find -files0-from - -maxdepth 0 \( -type f -o -type l \) -print0 |
  sudo tar --zstd --null --no-recursion --files-from=- -cf "$file"
sudo chown "$(id -u)" "$file"
echo "$NAME: installed, $(du -h "$file" | cut -f1) kept for the next run"
