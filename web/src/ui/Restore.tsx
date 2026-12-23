import { useEffect, useLayoutEffect, type RefObject } from 'react'
import { closeLarge } from '../lib/panelLink'
import { Button } from './Button'
import { fadeIn } from './fade'
import { isModalOpen } from './modalOpen'

type Key = Pick<KeyboardEvent, 'key' | 'defaultPrevented' | 'preventDefault' | 'stopPropagation'>

/** Puts a maximised panel back on Escape, unless something in it or a dialog over it took the key. */
export const restoreOnEscape = (e: Key): void => {
  if (e.key !== 'Escape' || e.defaultPrevented || isModalOpen()) return
  e.preventDefault()
  e.stopPropagation()
  closeLarge()
}

/** The way back of a maximised panel, in its head. It stands there only while the panel has the whole page, and says so on the document, which hides the rest. */
export const Restore = ({ panel }: { panel: RefObject<HTMLElement | null> }) => {
  useLayoutEffect(function hideTheRestOfThePage() {
    const { dataset } = document.documentElement
    dataset.large = ''
    return () => {
      delete dataset.large
    }
  }, [])
  useLayoutEffect(
    function showThePanelThenThePage() {
      const el = panel.current
      if (!el) return undefined
      fadeIn(el)
      return () => {
        const page = el.closest('.page')
        if (!page) return
        fadeIn(page)
        el.querySelector<HTMLElement>('.panel-menu button')?.focus({ preventScroll: true })
      }
    },
    [panel],
  )
  useEffect(function hearEscapeWhereverTheFocusIs() {
    document.addEventListener('keydown', restoreOnEscape)
    return () => document.removeEventListener('keydown', restoreOnEscape)
  }, [])
  return (
    <Button icon="fit" onClick={closeLarge}>
      Restore
    </Button>
  )
}
