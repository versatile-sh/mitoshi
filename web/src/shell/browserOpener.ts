import { useAppDispatch, useAppSelector } from '../app/hooks'
import { closeBrowser, openBrowser, type BrowserOpener } from '../app/workspaceSlice'

/** The CSS selector of the element an opener marks, so the repository browser can hang from it. */
export const openerSelector = (opener: BrowserOpener): string => `[data-browser-opener="${opener}"]`

/** What a button spreads to toggle the repository browser from where it sits; `before` runs only when it opens. */
export const useBrowserTrigger = (opener: BrowserOpener, before?: () => void) => {
  const dispatch = useAppDispatch()
  const open = useAppSelector((s) => s.workspace.browserOpen && s.workspace.browserFrom === opener)
  return {
    'data-browser-opener': opener,
    'aria-haspopup': 'dialog' as const,
    'aria-expanded': open,
    onClick: () => {
      if (open) {
        dispatch(closeBrowser())
        return
      }
      before?.()
      dispatch(openBrowser(opener))
    },
  }
}
