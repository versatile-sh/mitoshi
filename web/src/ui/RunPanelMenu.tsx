import { useEffect, useRef, useState, type RefObject } from 'react'
import { useClipboard } from '../lib/clipboard'
import { MOTION } from '../lib/motion'
import { shareLink } from '../lib/panelLink'
import { Button } from './Button'
import { Dialog } from './Dialog'
import { Icon } from './Icon'
import { useLinger } from './useLinger'

export type PanelTools = { data?: unknown; ai?: string }

export type RunPanelMenuProps = {
  id: string
  title: string
  target: RefObject<HTMLElement | null>
  tools: PanelTools
}

const json = (data: unknown): string => JSON.stringify(data ?? null, null, 2)

export const RunPanelMenu = ({ id, title, target, tools }: RunPanelMenuProps) => {
  const [open, setOpen] = useState(false)
  const menuShown = useLinger(open, MOTION.out)
  const [inspecting, setInspecting] = useState(false)
  const [aiCopied, copyAi] = useClipboard()
  const [linkCopied, copyLink] = useClipboard()
  const [jsonCopied, copyJson] = useClipboard()
  const root = useRef<HTMLSpanElement>(null)
  const full = document.fullscreenElement !== null && document.fullscreenElement === target.current

  useEffect(() => {
    if (!open) return undefined
    const away = (e: PointerEvent) => {
      if (e.target instanceof Node && !root.current?.contains(e.target)) setOpen(false)
    }
    const esc = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', away)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('pointerdown', away)
      document.removeEventListener('keydown', esc)
    }
  }, [open])

  const toggleFull = () => {
    setOpen(false)
    if (full) void document.exitFullscreen()
    else void target.current?.requestFullscreen?.().catch(() => undefined)
  }
  const aiText = tools.ai ?? `${title}\n${json(tools.data)}`

  return (
    <span className="panel-menu" ref={root}>
      <Button
        variant="ghost"
        icon="more"
        aria-label={`Panel menu: ${title}`}
        aria-haspopup="menu"
        aria-expanded={open}
        className="panel-menu-btn"
        onClick={() => setOpen((v) => !v)}
      />
      {menuShown ? (
        <span
          className="menu"
          role="menu"
          aria-label={`${title} actions`}
          {...(open ? {} : { 'data-closing': '' })}
        >
          <button type="button" role="menuitem" className="menu-item" onClick={toggleFull}>
            <Icon name="expand" />
            {full ? 'Exit fullscreen' : 'View fullscreen'}
          </button>
          <button
            type="button"
            role="menuitem"
            className="menu-item"
            onClick={() => {
              setOpen(false)
              setInspecting(true)
            }}
          >
            <Icon name="code" />
            Inspect data
          </button>
          <button type="button" role="menuitem" className="menu-item" onClick={() => void copyAi(aiText)}>
            <Icon name={aiCopied ? 'check' : 'copy'} />
            {aiCopied ? 'Copied' : 'Copy for AI'}
          </button>
          <button
            type="button"
            role="menuitem"
            className="menu-item"
            onClick={() => void copyLink(shareLink(id))}
          >
            <Icon name={linkCopied ? 'check' : 'link'} />
            {linkCopied ? 'Link copied' : 'Share link'}
          </button>
        </span>
      ) : null}
      <Dialog open={inspecting} onClose={() => setInspecting(false)} title={`Inspect: ${title}`} size="lg">
        <div className="inspect-bar">
          <Button
            variant="secondary"
            icon={jsonCopied ? 'check' : 'copy'}
            onClick={() => void copyJson(json(tools.data))}
          >
            {jsonCopied ? 'Copied' : 'Copy JSON'}
          </Button>
        </div>
        <pre className="inspect-json mono">{json(tools.data)}</pre>
      </Dialog>
    </span>
  )
}
