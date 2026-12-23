const NAMES = ['popover', 'dialog', 'drawer']

const slots = (part: string): string[] => NAMES.map((name) => `[data-slot="${name}-${part}"]`)

const known = [...slots('content'), ...slots('backdrop')]

const opened = (selectors: string[]): string => selectors.map((selector) => `${selector}[popover]`).join(', ')

const reset = `@layer ui-sdk { :where(${opened(known)}) { inset: auto; width: auto; height: auto; max-width: none; max-height: none; margin: 0; padding: 0; border: 0; overflow: visible; color: inherit; background: none } :where(${opened(slots('backdrop'))}) { inset: 0 } }`

const rules: Record<string, string> = {
  'ui-sdk-popover-reset': reset,
  'ui-sdk-hidden':
    '@layer ui-sdk { :where([data-slot][hidden]:not([hidden="until-found"])) { display: none !important } }',
  'ui-sdk-scroll-guard':
    '@layer ui-sdk { [data-scroll-guard], [data-scroll-guard] * { overscroll-behavior: contain } }',
  'ui-sdk-mirror':
    '@layer ui-sdk{:where([data-mirror][aria-hidden]){display:inline-block}:where([data-mirror][aria-hidden]:dir(rtl)){scale:-1 1}}',
}

const adopt = (css: string): { sheet: CSSStyleSheet; css: string } => {
  const sheet = new CSSStyleSheet()
  sheet.replaceSync(css)
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
  return { sheet, css }
}

/** Writes the rules that the SDK writes at the first opening of each overlay, while the page is still empty, and tells it that they are there: a sheet with a layer that comes later makes the browser lay out every element of the page again. */
export const adoptOverlayStyles = (): void => {
  const sheets = new Map(Object.entries(rules).map(([id, css]) => [id, adopt(css)]))
  Reflect.set(globalThis, Symbol.for('ui-sdk.styles@1'), new WeakMap([[document, sheets]]))
  Reflect.set(
    globalThis,
    Symbol.for('ui-sdk.popover-reset@2'),
    new WeakMap([[document, { selectors: new Set(known), css: reset }]]),
  )
}
