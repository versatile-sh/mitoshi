import { useEffect } from 'react'

/** Publishes the room a scrollbar takes beside its content as --scrollbar, so chrome and panels line up with what scrolls. */
export const useScrollbarSize = (): void => {
  useEffect(() => {
    const probe = document.createElement('div')
    probe.style.cssText =
      'position:absolute;inset-block-start:-9999px;inline-size:100px;block-size:100px;overflow:auto;scrollbar-gutter:stable'
    document.body.append(probe)
    const width = probe.offsetWidth - probe.clientWidth
    probe.remove()
    document.documentElement.style.setProperty('--scrollbar', `${width}px`)
  }, [])
}
