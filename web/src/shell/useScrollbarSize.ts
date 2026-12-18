import { useEffect } from 'react'

/** Publishes the width of the page scrollbar as --scrollbar so fixed chrome lines up with the scrolling region. */
export const useScrollbarSize = (): void => {
  useEffect(() => {
    const probe = document.createElement('div')
    probe.style.cssText =
      'position:absolute;inset-block-start:-9999px;inline-size:100px;block-size:100px;overflow:scroll'
    document.body.append(probe)
    const width = probe.offsetWidth - probe.clientWidth
    probe.remove()
    document.documentElement.style.setProperty('--scrollbar', `${width}px`)
  }, [])
}
