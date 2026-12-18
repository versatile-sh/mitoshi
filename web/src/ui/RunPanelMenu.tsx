import { useEffect, useRef, useState, type RefObject } from 'react'
import { useClipboard } from '../lib/clipboard'
import { shareLink } from '../lib/panelLink'
import { Button } from './Button'
import { Icon } from './Icon'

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
      {open ? (
        <span className="menu" role="menu" aria-label={`${title} actions`}>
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
      {inspecting ? (
        <dialog
          className="inspect"
          aria-label={`Inspect ${title}`}
          ref={(el) => {
            if (el && !el.open) el.showModal()
          }}
          onClose={() => setInspecting(false)}
        >
          <header className="inspect-head">
            <h3 className="inspect-title">{title}</h3>
            <Button
              variant="secondary"
              icon={jsonCopied ? 'check' : 'copy'}
              onClick={() => void copyJson(json(tools.data))}
            >
              {jsonCopied ? 'Copied' : 'Copy JSON'}
            </Button>
            <Button variant="ghost" icon="x" aria-label="Close" onClick={() => setInspecting(false)} />
          </header>
          <pre className="inspect-body mono">{json(tools.data)}</pre>
        </dialog>
      ) : null}
    </span>
  )
}
