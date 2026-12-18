import { useEffect } from 'react'

/** Marks the document with the last input device so focus rings show for the keyboard only. */
export const useInputModality = (): void => {
  useEffect(() => {
    const root = document.documentElement
    const mark = (v: 'keyboard' | 'pointer') => {
      if (root.dataset['input'] !== v) root.dataset['input'] = v
    }
    const onKey = (e: KeyboardEvent) => {
      if (!e.metaKey && !e.ctrlKey && !e.altKey) mark('keyboard')
    }
    const onPointer = () => mark('pointer')
    addEventListener('keydown', onKey, true)
    addEventListener('pointerdown', onPointer, true)
    return () => {
      removeEventListener('keydown', onKey, true)
      removeEventListener('pointerdown', onPointer, true)
    }
  }, [])
}
