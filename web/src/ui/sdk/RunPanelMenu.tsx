import { useState } from 'react'
import { Menu, MenuContent, MenuItem, MenuTrigger } from '@ui-sdk/react/menu'
import { useClipboard } from '../../lib/clipboard'
import { shareLink } from '../../lib/panelLink'
import { Button } from '../Button'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import type { PanelTools, RunPanelMenuProps } from '../RunPanelMenu'
import { Dialog } from './Dialog'
import './sdk.css'

export type { PanelTools, RunPanelMenuProps }

const json = (data: unknown): string => JSON.stringify(data ?? null, null, 2)

export const RunPanelMenu = ({
  id,
  title,
  target,
  tools,
  openOnMount = false,
}: RunPanelMenuProps & OpenOnMount) => {
  const [inspecting, setInspecting] = useState(false)
  const [aiCopied, copyAi] = useClipboard()
  const [linkCopied, copyLink] = useClipboard()
  const [jsonCopied, copyJson] = useClipboard()
  const full = document.fullscreenElement !== null && document.fullscreenElement === target.current
  const aiText = tools.ai ?? `${title}\n${json(tools.data)}`
  const copied = aiCopied || linkCopied

  const act = (value: string) => {
    if (value === 'full') {
      if (full) void document.exitFullscreen()
      else void target.current?.requestFullscreen?.().catch(() => undefined)
    } else if (value === 'inspect') setInspecting(true)
    else if (value === 'ai') void copyAi(aiText)
    else if (value === 'link') void copyLink(shareLink(id))
  }

  return (
    <span className="panel-menu">
      <Menu onAction={act} defaultOpen={openOnMount}>
        <MenuTrigger className="btn btn-ghost btn-icon panel-menu-btn" aria-label={`Panel menu: ${title}`}>
          <Icon name={copied ? 'check' : 'more'} />
        </MenuTrigger>
        <MenuContent aria-label={`${title} actions`} align="end">
          <MenuItem value="full">
            <Icon name="expand" />
            {full ? 'Exit fullscreen' : 'View fullscreen'}
          </MenuItem>
          <MenuItem value="inspect">
            <Icon name="code" />
            Inspect data
          </MenuItem>
          <MenuItem value="ai">
            <Icon name="copy" />
            Copy for AI
          </MenuItem>
          <MenuItem value="link">
            <Icon name="link" />
            Share link
          </MenuItem>
        </MenuContent>
      </Menu>
      {copied ? (
        <span className="visually-hidden" role="status">
          {aiCopied ? 'Copied for AI' : 'Link copied'}
        </span>
      ) : null}
      <Dialog open={inspecting} onClose={() => setInspecting(false)} title={`Inspect ${title}`} size="lg">
        <div data-slot="inspect-actions">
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
