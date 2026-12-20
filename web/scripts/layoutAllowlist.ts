import type { Allow } from './layoutRules.ts'

export const allowlist: Allow[] = [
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
    selector: ":is(.fill-host, .fill-last) .cell[data-panel-size='fill']",
    reason:
      'On a page of several panels that scrolls, a fill panel is capped at the screen so its head and body stay in view together.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.run-page:has(> .run-panel > .pane-summary)',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.run-panel:has(> .pane-summary)',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.pane-summary',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'row-squeeze',
    selector: '.pane-summary > .overview-row',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.pane-summary .overview',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'row-squeeze',
    selector: '.pane-summary .overview',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.pane-summary .overview > .cell',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.pane-summary .overview > .cell > .cell-body',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'unbounded-panel',
    selector: '.pane-summary .overview > .cell > .cell-body',
    reason:
      'On a wide run summary the page is the screen tall: Jobs and Top insights sit side by side in the height left under the stats and each scrolls inside.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.run-page:has(> .run-panel > .pane-graph)',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.run-panel:has(> .pane-graph)',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.run-panel:has(> .pane-graph) > .pane-graph',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'row-squeeze',
    selector: '.run-panel:has(> .pane-graph) > .pane-graph',
    reason:
      'The one row is the height left under the run head; the timeline and the job detail scroll inside it.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.pane-graph > .cell, .pane-graph > .job-detail, .pane-graph > .job-detail > .cell',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.pane-graph > .job-detail > .cell > .cell-body',
    reason: 'The job detail body is the scroller of the detail panel.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'unbounded-panel',
    selector: '.pane-graph > .job-detail > .cell > .cell-body',
    reason: 'The detail panel is bounded by the graph pane, which the page bounds to the screen.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.pane-graph > #timeline > .cell-body',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.pane-graph .tl-frame',
    reason:
      'The page with one filling panel is exactly the screen tall: each box of the chain shrinks to what is left so the panel scrolls inside and the page never scrolls.',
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
    file: 'src/features/run/run.css',
    rule: 'viewport-unit',
    selector: '.page.run-page',
    reason:
      'The timeline and the job steps grow to the bottom of the screen, never below their 11-row floor; both scroll inside.',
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
    file: 'src/features/assistant/assistant.css',
    rule: 'viewport-unit',
    selector: '.as',
    reason: 'The assistant is a drawer exactly as tall as the screen; its body scrolls inside.',
  },
  {
    file: 'src/features/assistant/assistant.css',
    rule: 'min-height-zero',
    selector: '.as-body',
    reason: 'The assistant thread is the scroller of a drawer exactly as tall as the screen.',
  },
  {
    file: 'src/features/help/help.css',
    rule: 'viewport-unit',
    selector: '.help',
    reason: 'The help panel is a drawer exactly as tall as the screen; its body scrolls inside.',
  },
  {
    file: 'src/features/help/help.css',
    rule: 'min-height-zero',
    selector: '.help-body',
    reason: 'The help body is the scroller of a drawer exactly as tall as the screen.',
  },
  {
    file: 'src/features/flaky/flaky.css',
    rule: 'viewport-unit',
    selector: '.fk-history',
    reason: 'The test history is a drawer exactly as tall as the screen; its body scrolls inside.',
  },
  {
    file: 'src/features/flaky/flaky.css',
    rule: 'min-height-zero',
    selector: '.fk-history > .fk-history-body',
    reason: 'The history body is the scroller of a drawer exactly as tall as the screen.',
  },
  {
    file: 'src/features/joblog/logs.css',
    rule: 'negative-margin',
    selector: '.logs',
    reason:
      'The log viewer runs edge to edge: it cancels the padding of the panel body it sits in and is bounded by its own scroller.',
  },
  {
    file: 'src/features/logs/logs.css',
    rule: 'min-height-zero',
    selector: '.logs-pane',
    reason:
      'The Lines and Fields cards are capped by max-block-size; the pane must shrink so its inner list scrolls.',
  },
  {
    file: 'src/features/logs/logs.css',
    rule: 'min-height-zero',
    selector: '.logs-scroll',
    reason:
      'The internal scroller of a card capped by max-block-size; it scrolls instead of growing the page.',
  },
  {
    file: 'src/features/logs/logs.css',
    rule: 'contain-size',
    selector: '.lg-row',
    reason:
      'Up to 1000 log rows render lazily; contain-intrinsic-block-size auto keeps the measured height after first paint.',
  },
  {
    file: 'src/features/prs/prs.css',
    rule: 'negative-margin',
    selector: '.pr-compact',
    reason: 'A compact list that runs edge to edge inside a padded card; rows carry the padding back.',
  },
  {
    file: 'src/features/repos/repos.css',
    rule: 'negative-margin',
    selector: '.rp-pin',
    reason:
      'Optical alignment of the pin button inside the cell padding; the row gap keeps it off the next item.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'viewport-unit',
    selector: '.pane-jobs .log-scroll, .pane-failures .log-scroll',
    reason:
      'The log viewer is the content of its tab: its scroller is tied to the screen height so the toolbar and the first lines stay in view.',
  },
  {
    file: 'src/features/run/workflow.css',
    rule: 'viewport-unit',
    selector: '.pane-workflow .wf-scroll',
    reason:
      'The workflow file is the content of its tab: its scroller is tied to the screen height so the header and the first lines stay in view.',
  },
  {
    file: 'src/features/run/run.css',
    rule: 'min-height-zero',
    selector: '.job-steps th, .job-steps td',
    reason:
      'A folded step row is a card sized by its content; the control height holds only for the table form.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'clip-fixed-size',
    selector: '.bar-read',
    reason:
      'A one-line readout pill over a timeline bar; its text ends in an ellipsis instead of growing the row.',
  },
  {
    file: 'src/features/run/timeline.css',
    rule: 'min-height-zero',
    selector: '.tl-pick',
    reason:
      'In the stacked timeline row the label sits above its bar and takes the height of its text, not a control height.',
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
    rule: 'clip-fixed-size',
    selector: '.shell-side',
    reason: 'The app frame: the sidebar column is exactly the viewport height and scrolls inside.',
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
    rule: 'negative-margin',
    selector: '.section-nav',
    reason:
      'The sticky section bar runs edge to edge inside a padded panel body, so rows scrolling under it never show beside it; the same inline padding is added back.',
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
    rule: 'viewport-unit',
    selector: "[data-slot='dialog-content'][data-size='lg'] [data-slot='sheet-body']",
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
    selector: "[data-slot='dialog-content'][data-variant='palette'] [data-slot='command']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'row-squeeze',
    selector: "[data-slot='dialog-content'][data-variant='palette'] [data-slot='command']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector:
      ":is([data-slot='dialog-content'], [data-slot='popover-content'])[data-variant='palette'] [data-slot='command-list']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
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
    file: 'src/ui/sdk/sdk.css',
    rule: 'min-height-zero',
    selector: "[data-slot='popover-content'][data-variant='palette'] [data-slot='command']",
    reason: 'The dialog, drawer or popup of the ui-sdk is sized to the screen and scrolls inside by design.',
  },
  {
    file: 'src/features/policy/policy.css',
    rule: 'ragged-grid',
    selector: '.pol-form',
    reason: 'Form fields, not panels: a short last row of fields is the rhythm of a form.',
  },
]
