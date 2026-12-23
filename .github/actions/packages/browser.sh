# shellcheck shell=bash disable=SC2034
needs="$HOME/.cache/ms-playwright/chromium_headless_shell-*/*/*headless*shell /usr/share/fonts/truetype/wqy/wqy-zenhei.ttc"

install() {
  (cd web && pnpm exec playwright install-deps chromium)
}
