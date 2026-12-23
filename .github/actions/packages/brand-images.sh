# shellcheck shell=bash disable=SC2034
needs='convert rsvg-convert'

install() {
  sudo apt-get update
  sudo apt-get install -y --no-install-recommends imagemagick librsvg2-bin
}
