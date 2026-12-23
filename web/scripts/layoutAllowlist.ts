import type { Allow } from './layoutRules.ts'

export const allowlist: Allow[] = [
  {
    file: 'src/ui/parts.css',
    rule: 'row-squeeze',
    selector: '.page .panel-frame:not(.is-whole)',
    reason:
      'The panels of a frame share what is left of the screen, never less than --panel-floor, and scroll inside, so the page does not.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: '.panel-frame:not(.is-whole) > :not(.cell)',
    reason:
      'The panels of a frame share what is left of the screen, never less than --panel-floor, and scroll inside, so the page does not.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: ".page .panel-frame:not(.is-whole) .cell[data-panel-size='fill']",
    reason:
      'The panels of a frame share what is left of the screen, never less than --panel-floor, and scroll inside, so the page does not.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'unbounded-panel',
    selector: ".cell[data-panel-size='grow'] > .cell-body",
    reason:
      'A grow panel ends a page that scrolls: it has all of its content, and a scroll of its own would be the second one of that page.',
  },
  {
    file: 'src/features/joblog/logs.css',
    rule: 'min-height-zero',
    selector: '.logs',
    reason:
      'The log viewer is the body of its panel: it shrinks to what the panel was given so its rows scroll and the toolbar stays in view.',
  },
  {
    file: 'src/features/joblog/logs.css',
    rule: 'min-height-zero',
    selector: '.log-frame',
    reason:
      'The log viewer is the body of its panel: it shrinks to what the panel was given so its rows scroll and the toolbar stays in view.',
  },
  {
    file: 'src/features/joblog/logs.css',
    rule: 'min-height-zero',
    selector: '.log-scroll',
    reason:
      'The log viewer is the body of its panel: it shrinks to what the panel was given so its rows scroll and the toolbar stays in view.',
  },
  {
    file: 'src/features/run/workflow.css',
    rule: 'min-height-zero',
    selector: '.wf-scroll',
    reason:
      'The workflow file is the body of its panel: it scrolls both ways inside it and the head stays in view.',
  },
  {
    file: 'src/features/run/workflow.css',
    rule: 'contain-size',
    selector: '.wf-lines',
    reason:
      'A block of 60 lines of a workflow file is not drawn while it is off screen. A line never wraps, so the height that stands in for the block is its own.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector:
      ".page:has( > .page-body > .cell[data-panel-size='fill'], > .page-body > .fill-grid > .cell[data-panel-size='fill'] ):not(:has(.fill-host, .fill-last)), .page-body:has(> .cell[data-panel-size='fill'], > .fill-grid > .cell[data-panel-size='fill']):not( :has(.fill-host, .fill-last) )",
    reason:
      'A page whose main panel fills is exactly the screen tall: the page and its body shrink to the viewport so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'viewport-unit',
    selector: ":is(.page, .fill-host, .fill-last) .cell[data-panel-size='fill']",
    reason:
      'A fill panel takes the height its page gives it and is never taller than the screen, so its head and body stay in view together when the page scrolls.',
  },
  {
    file: 'src/features/prs/files.css',
    rule: 'min-height-zero',
    selector: '.files-split',
    reason:
      'The file tree and the diffs share the height of the Files changed panel and each scrolls on its own; the split must not grow to the length of every diff.',
  },
  {
    file: 'src/features/prs/files.css',
    rule: 'row-squeeze',
    selector: '.files-split',
    reason: 'The one row is the panel height; the tree pane and the diffs pane scroll inside it.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'min-height-zero',
    selector: ".cell[data-panel-size='fill'] > .cell-body",
    reason: 'The body is the one scroller of a fill panel, so it shrinks to the space the panel was given.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector:
      "[data-slot='popover-content'] :is([data-slot='command'], [data-slot='pick']):has([data-slot='command-list'])",
    reason:
      'A picker popover is capped to the space beside its trigger; its body must shrink so only the list scrolls, not the popover too.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector: "[data-slot='popover-content'] [data-slot='command-list']",
    reason: 'The list is the one scroller of a capped picker popover.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'row-squeeze',
    selector: '.shell',
    reason:
      'The app frame is exactly as tall as the screen; its one row must not grow with the sidebar, whose own list scrolls.',
  },
  {
    file: 'src/features/logs/logs.css',
    rule: 'contain-size',
    selector: '.lg-row',
    reason:
      'Up to 1000 log rows render lazily; contain-intrinsic-block-size auto keeps the measured height after first paint.',
  },
  {
    file: 'src/features/fleet/pick.css',
    rule: 'contain-size',
    selector: '.pick-list > li',
    reason:
      'Up to 300 rows beside a panel render lazily; contain-intrinsic-block-size auto keeps the measured height after first paint.',
  },
  {
    file: 'src/features/repos/fleetRepos.css',
    rule: 'clip-fixed-size',
    selector: '.rl-reason',
    reason:
      'One line of text: a part of the reason that has no room wraps to a second line, which is cut off whole, so that no word is cut; the tooltip says all of it.',
  },
  {
    file: 'src/features/runs/runs.css',
    rule: 'negative-margin',
    selector: '.dt.is-stack.runs-table td.col-main',
    reason:
      'The status of a run stands in the inset of its row, so the lines of facts start under the title and not under the icon.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'negative-margin',
    selector: '.cell-body > :is(.jobs, .brief, .path, .splits)',
    reason:
      'The rows carry their own inset for the highlight; taking it back puts their text under the panel title.',
  },
  {
    file: 'src/features/run/detail.css',
    rule: 'negative-margin',
    selector: '.job-why ul',
    reason:
      'The rows carry their own inset for the highlight; taking it back puts their text under the text around them.',
  },
  {
    file: 'src/features/run/detail.css',
    rule: 'negative-margin',
    selector: '.job-steps > .jobs',
    reason:
      'The rows carry their own inset for the highlight; taking it back puts their text under the text around them.',
  },
  {
    file: 'src/features/run/findings.css',
    rule: 'negative-margin',
    selector: '.finding-list',
    reason:
      'The rows carry their own inset for the highlight; taking it back puts their text under the text around them.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.shell',
    reason: 'The app frame: the shell is exactly the viewport and #content is the one page scroller.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'row-squeeze',
    selector: '.shell-main',
    reason: 'The app frame: the content row takes the space under the top bar so #content can scroll.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'min-height-zero',
    selector: '.shell-main',
    reason:
      'The app frame: lets the content row shrink to the viewport so #content scrolls instead of the document.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'min-height-zero',
    selector: '.shell-content',
    reason: 'The app frame: #content is the page scroller and must be able to be shorter than its pages.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'min-height-zero',
    selector: '.sidebar',
    reason: 'The app frame: the sidebar scrolls its own list inside the viewport.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'min-height-zero',
    selector: '.side-scroll',
    reason: 'The app frame: the navigation list is the sidebar scroller.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.vars > .popover .chip-btn.is-set > .chip-key:has(+ .chip-value)',
    reason:
      'With little room the name of a filter that is set is for a screen reader; its value says which it is, and its tooltip says both.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'clip-fixed-size',
    selector: '.board-pane .stat-delta-unit',
    reason:
      'In a narrow figure of a dashboard the unit of its change is for a screen reader; its sign and its number stay.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.vars.has-folded > .popover .chip-btn.is-set > .chip-key:has(+ .chip-value)',
    reason:
      'Three filters that are set beside many tabs show their values alone from less room on; the names stay for a screen reader and in the tooltips.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.vars.has-folded > .popover:nth-last-child(2) .chip-key',
    reason:
      'Beside the chips of folded filters and with the least room the Filters button is its icon; the word stays for a screen reader and in the tooltip.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.vars > .btn > .btn-label, .vars > .popover:last-of-type .chip-key',
    reason:
      'Beside many tabs Clear and the saved views are their icons; the word stays for a screen reader and in the tooltip.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'clip-fixed-size',
    selector: '.nav-heading',
    reason:
      'A group heading as tall as a control that collapses to a divider in the rail; it holds one line of text.',
  },
  {
    file: 'src/ui/base.css',
    rule: 'clip-fixed-size',
    selector: 'html, body, #root',
    reason: 'The app frame: the document never scrolls; #content inside the shell is the one page scroller.',
  },
  {
    file: 'src/ui/base.css',
    rule: 'negative-margin',
    selector: '.fade-end::after',
    reason: 'The scroll fade overlays the last rows of the scroller by design and takes no pointer events.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'negative-margin',
    selector: '.tabs::after',
    reason:
      'The scroll fade overlays the last tab of a strip that goes on, takes no room and no pointer events.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'clip-fixed-size',
    selector: '.head-name',
    reason: 'The heading of a page is for a screen reader while its path line shows the same name.',
  },
  {
    file: 'src/ui/base.css',
    rule: 'clip-fixed-size',
    selector: '.visually-hidden',
    reason: 'The screen-reader-only utility is meant to be a clipped 1px box.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'min-height-zero',
    selector: '.cell-body',
    reason:
      'Inert in flowing pages (no definite height); lets a cell body shrink inside the bounded run and log panes.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'clip-fixed-size',
    selector: '.meter',
    reason: 'A 6px progress track with no text; the fill is clipped to the track on purpose.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'unbounded-panel',
    selector: ".cell[data-panel-size='flow'] > .cell-body",
    reason:
      'A flow panel lifts the cap on purpose: it is the content of its page, which scrolls, and it must carry the reason in data-panel-reason.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'min-height-zero',
    selector: '.cell-scroll',
    reason: 'A scroll cell scrolls inside by design; its page bounds it with a max-block-size or a fit row.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'clip-fixed-size',
    selector: '.share-track',
    reason: 'A 4px share bar with no text; the fill is clipped to the track on purpose.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'negative-margin',
    selector: '.stat-head',
    reason: 'Pulls the head to the tile edge; the same inline padding is added back so no content moves.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'clip-fixed-size',
    selector: '.stat-gauge',
    reason: 'A 4px gauge with no text; the fill is clipped to the track on purpose.',
  },
  {
    file: 'src/ui/motion.css',
    rule: 'row-squeeze',
    selector: '.collapse',
    reason: 'A closed row must take no space while its inner box is hidden.',
  },
  {
    file: 'src/ui/motion.css',
    rule: 'min-height-zero',
    selector: '.collapse-inner',
    reason: 'The collapse inner box must shrink to 0 while closed; it is visible again once open.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'clip-fixed-size',
    selector: '.rollup',
    reason: 'A 0.5rem rollup bar with no text; the segments are clipped to the track on purpose.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'negative-margin',
    selector: '.dt-wrap',
    reason:
      'A table wrapper that runs edge to edge inside a padded card; it scrolls sideways when the table is wide.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'clip-fixed-size',
    selector: '.dt.is-stack thead',
    reason: 'The stacked table hides its header row visually while keeping it for screen readers.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'viewport-unit',
    selector: "[data-slot='dialog-content']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector: "[data-slot='sheet-body']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'viewport-unit',
    selector: "[data-slot='sheet-body']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector: "[data-slot='dialog-content'] > .auto-height",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'viewport-unit',
    selector: "[data-slot='dialog-content'][data-size]:not([data-variant='palette'])",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'viewport-unit',
    selector: "[data-slot='popover-content'], [data-slot='combobox-content'], [data-slot='menu-content']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'clip-fixed-size',
    selector: "[data-slot='pick-search'][data-hidden]",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector: "[data-variant='palette'] > [data-slot='command']",
    reason: 'The search is capped to the screen; its body must shrink so that only the results scroll.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'clip-fixed-size',
    selector: "[data-slot='popover-content'][data-variant='palette']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'viewport-unit',
    selector: "[data-slot='popover-content'][data-variant='palette']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: '.page[data-holds-large]:not(.cell), .page [data-holds-large]:not(.cell)',
    reason:
      'A maximised panel has the whole page for itself: it takes what is left under the top bar and scrolls inside.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: '.page .cell[data-large]',
    reason:
      'A maximised panel has the whole page for itself: it takes what is left under the top bar and scrolls inside.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: '.page .cell[data-large] > .cell-body',
    reason:
      'A maximised panel has the whole page for itself: it takes what is left under the top bar and scrolls inside.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'unbounded-panel',
    selector: ".page .cell[data-panel-size='fill']",
    reason: 'On a phone every panel shows all it has and only the page scrolls.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'unbounded-panel',
    selector: '.page .cell > .cell-body',
    reason: 'On a phone every panel shows all it has and only the page scrolls.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'min-height-zero',
    selector: '.drawer-body',
    reason: 'The body is the one scroller of a drawer as tall as the screen; its head stays in view.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'negative-margin',
    selector: '.page-views > .tabs',
    reason:
      'The first tab starts at the left edge of the page: its own padding is taken back and nothing stands before it.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'contain-size',
    selector: '.dt.is-stack tbody tr',
    reason:
      'A row off the screen keeps the height it had when it was last drawn (contain-intrinsic-block-size), so nothing moves.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'negative-margin',
    selector: '.toast > .btn',
    reason:
      'The button of a message is taller than the first line it stands beside; it takes back the padding of the message, not the room of its text.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'clip-fixed-size',
    selector:
      ':is(.is-short > .section-tools, .is-short + .head-bar > .head-actions, .page-head > .page-actions) .icon + .btn-label:last-child',
    reason: 'On a phone the button shows its icon and the label stays for a screen reader.',
  },
  {
    file: 'src/ui/kit.css',
    rule: 'clip-fixed-size',
    selector: '.is-short > .section-tools > .popover > .chip-btn > .icon + .chip-key:has(+ .icon:last-child)',
    reason:
      'On a phone the filter button is its icon; its name stays for a screen reader in a clipped 1px box.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'negative-margin',
    selector: '.dialog-actions',
    reason: 'The row of actions reaches the edges of the dialog; the same padding is added back inside it.',
  },
  {
    file: 'src/shell/shell.css',
    rule: 'min-height-zero',
    selector: '.side-card',
    reason: 'The menu scrolls inside its card on a low window, so the card below it stays in view.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'negative-margin',
    selector: '.joined > .popover > .popover-trigger',
    reason: 'The two halves of one split button share the border between them.',
  },
  {
    file: 'src/features/follow/follow.css',
    rule: 'clip-fixed-size',
    selector: '.follow-word',
    reason: 'On a phone the button shows its icon and the word stays for a screen reader.',
  },
  {
    file: 'src/ui/media.css',
    rule: 'viewport-unit',
    selector: '.ic-large',
    reason:
      'The width of the large picture follows the height of the screen, so a picture of its shape is seen whole; one that is much taller has no such limit and scrolls.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'viewport-unit',
    selector: '.e2e-history .e2e-strip:not(.is-timeless)',
    reason:
      'The drawing has the height that the window leaves between two limits, and holds no text; the lists beside it scroll.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'viewport-unit',
    selector: '.e2e-history.is-compared .e2e-strip:not(.is-timeless)',
    reason:
      'The drawing has the height that the window leaves between two limits, and holds no text; the lists beside it scroll.',
  },
  {
    file: 'src/features/e2e/e2e.css',
    rule: 'clip-fixed-size',
    selector: '.e2e-tiles .stat-delta-unit',
    reason:
      'A narrow tile shows how far its figure moved; the unit stays for a screen reader in a clipped 1px box.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'min-height-zero',
    selector: '.page .e2e-history.has-room > .cell',
    reason:
      'The runs under the past of a test take what the sheet leaves them, never less than --panel-floor, and scroll inside, so the sheet does not.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'viewport-unit',
    selector: '.page .e2e-history.has-room > .cell',
    reason:
      'The runs under the past of a test take what the sheet leaves them, never less than --panel-floor, and scroll inside, so the sheet does not.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'min-height-zero',
    selector: '.page .e2e-history.has-room > .cell > .cell-body',
    reason:
      'The runs under the past of a test take what the sheet leaves them, never less than --panel-floor, and scroll inside, so the sheet does not.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'min-height-zero',
    selector: '#e2e-projects > .cell-body',
    reason:
      'A table of two or three projects is as high as its rows; the height that a list keeps for many rows would leave an empty band under it.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'min-height-zero',
    selector: ".page .e2e-history.is-compared .cell[data-panel-size='grow']",
    reason:
      'The runs beside the projects of a test are as high as the sheet and scroll inside, so that no list grows past the window.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'viewport-unit',
    selector: ".page .e2e-history.is-compared .cell[data-panel-size='grow']",
    reason:
      'The runs beside the projects of a test are as high as the sheet and scroll inside, so that no list grows past the window.',
  },
  {
    file: 'src/features/e2e/history.css',
    rule: 'min-height-zero',
    selector: ".page .e2e-history.is-compared .cell[data-panel-size='grow'] > .cell-body",
    reason:
      'The runs beside the projects of a test are as high as the sheet and scroll inside, so that no list grows past the window.',
  },
  {
    file: 'src/features/e2e/opened.css',
    rule: 'min-height-zero',
    selector: '.e2e-one',
    reason: 'The test that is open takes the height of the window: its head stays and its body scrolls.',
  },
  {
    file: 'src/features/interface/interface.css',
    rule: 'min-height-zero',
    selector: '.ui-view',
    reason: 'The two halves of an opened view share the height of the window, and each one scrolls.',
  },
  {
    file: 'src/features/interface/interface.css',
    rule: 'row-squeeze',
    selector: '.ui-view',
    reason: 'The two halves of an opened view share the height of the window, and each one scrolls.',
  },
  {
    file: 'src/features/help/help.css',
    rule: 'clip-fixed-size',
    selector: '.help > .section-tabs .btn-label',
    reason: 'In a narrow drawer the button shows its icon and the label stays for a screen reader.',
  },
  {
    file: 'src/features/help/help.css',
    rule: 'negative-margin',
    selector: '.md .dt-wrap',
    reason:
      'The rows carry their own inset for the light on a place that was led to; taking it back puts their text under the text around them.',
  },
  {
    file: 'src/features/settings/sheet.css',
    rule: 'min-height-zero',
    selector: '.page:has(> .st-body), .st-body, .st-body > .st-sheet',
    reason:
      'A section of Settings is as tall as the screen: its rows scroll inside their panel, so the head and the bar that saves stay in view.',
  },
  {
    file: 'src/features/settings/sheet.css',
    rule: 'contain-size',
    selector: '.st-list > li',
    reason:
      'A list may hold a thousand repositories: a row off the screen is not drawn and keeps the height it had (contain-intrinsic-block-size), so nothing moves.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'min-height-zero',
    selector: '.board',
    reason:
      'The board is what is left of the window: its panels share that room and scroll inside, so the page does not.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'min-height-zero',
    selector: '.board:not([data-column]) .board-content :is(.cell, .stat)',
    reason:
      'A panel of the board is exactly as tall as its place, which never gets smaller than the least room of its kind; its body scrolls.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'min-height-zero',
    selector: '.board-pane .cell > .cell-body',
    reason:
      'A panel of the board is exactly as tall as its place, which never gets smaller than the least room of its kind; its body scrolls.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'min-height-zero',
    selector: '.board-pane .stat',
    reason: 'A figure in a low place leaves out its curve and then its second line, so nothing of it is cut.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'min-height-zero',
    selector: '.board-pane .stat > .spark',
    reason: 'The curve of a figure is a drawing without text that takes the height that is left.',
  },
  {
    file: 'src/features/board/board.css',
    rule: 'clip-fixed-size',
    selector: '.board:not([data-column]) .cell-head > .cell-meta',
    reason:
      'What is said beside the title of a panel is left out whole when it has no room there: it moves to a second line, which is not shown.',
  },
  {
    file: 'src/features/board/gallery.css',
    rule: 'negative-margin',
    selector: '.gallery-head',
    reason:
      'The search and the groups are the first line of the dialog: they reach its edges, and the same inset is added back, so no word moves.',
  },
  {
    file: 'src/features/board/gallery.css',
    rule: 'negative-margin',
    selector: '.gallery-list',
    reason:
      'The list scrolls from edge to edge of the dialog, so its scrollbar stands there; the same inset is added back, so no picture moves.',
  },
  {
    file: 'src/features/board/gallery.css',
    rule: 'ragged-grid',
    selector: '.gallery-grid',
    reason:
      'The pictures of the gallery have one size, so that panels can be compared; a short last row must not make two of them wider.',
  },
  {
    file: 'src/features/board/gallery.css',
    rule: 'clip-fixed-size',
    selector: '.gallery-view.board',
    reason:
      'A small picture of a panel, cut like a picture; its name and its question stand below it in full.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'clip-fixed-size',
    selector: '.page-head:has(.page-views > .tabs) > .page-actions .icon + .btn-label:last-child',
    reason:
      'With little room the action beside the tabs is its icon; its word stays for a screen reader and in the tooltip.',
  },
  {
    file: 'src/ui/parts.css',
    rule: 'negative-margin',
    selector: '.cell-head .cell-meta:not(.is-beside)',
    reason:
      'On a phone the count has a line of its own under the title and stands closer to it than two rows of a head; it covers nothing.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'clip-fixed-size',
    selector: '.tl-name:not([data-two]) .strip-figure',
    reason:
      'A cache note is one line high: where the name of the job needs the room, its number wraps out of sight and the icon stays.',
  },
]
