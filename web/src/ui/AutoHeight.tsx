import { useEffect, useRef, type ReactNode } from 'react'

export type AutoHeightProps = { className?: string; children: ReactNode }

/** Follows the height of whatever it holds; it reads the layout height, because the box around it opens at a smaller scale. */
export const AutoHeight = ({ className, children }: AutoHeightProps) => {
  const outer = useRef<HTMLDivElement>(null)
  const inner = useRef<HTMLDivElement>(null)
  useEffect(function trackHeight() {
    const shell = outer.current
    const body = inner.current
    if (!shell || !body) return undefined
    const apply = () => {
      const h = body.offsetHeight
      if (h > 0) shell.style.blockSize = `${h}px`
    }
    apply()
    const frame = requestAnimationFrame(() => shell.setAttribute('data-ready', ''))
    const watch = new ResizeObserver(apply)
    watch.observe(body)
    return () => {
      cancelAnimationFrame(frame)
      watch.disconnect()
    }
  }, [])
  return (
    <div ref={outer} className={['auto-height', className ?? ''].filter(Boolean).join(' ')}>
      <div ref={inner} className="auto-height-inner">
        {children}
      </div>
    </div>
  )
}
