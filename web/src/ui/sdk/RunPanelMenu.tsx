import { useState } from 'react'
import { createMenuController, Menu, MenuContent, MenuItem, MenuTrigger } from '@ui-sdk/react/menu'
import { useClipboard } from '../../lib/clipboard'
import { shareLink, useLarge } from '../../lib/panelLink'
import { Button } from '../Button'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import { usePanelPlace } from '../PanelPlace'
import type { PanelTools, RunPanelMenuProps } from '../RunPanelMenu'
import { SaveItems, TableItem, useChartTools, useNote } from './chartTools'
import { Dialog } from './Dialog'
import { actOnPlace, PlaceItems } from './PlaceItems'
import { usePressed } from './pressed'
import { actOnSize, SizeItem } from './SizeItem'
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
  const place = usePanelPlace()
  const [menu] = useState(() => createMenuController())
  const [close] = useState(() => () => void menu.close())
  const pressed = usePressed(close, target)
  const [inspecting, setInspecting] = useState(false)
  const [aiCopied, copyAi] = useClipboard()
  const [linkCopied, copyLink] = useClipboard()
  const [jsonCopied, copyJson] = useClipboard()
  const [saved, say] = useNote()
  const charts = useChartTools(title, target, say)
  const large = useLarge(id)
  const aiText = tools.ai ?? `${title}\n${json(tools.data)}`
  const note = saved || (aiCopied ? 'Copied for AI' : linkCopied ? 'Link copied' : '')

  const act = (value: string) => {
    if (actOnPlace(place, value) || actOnSize(id, large, value)) return
    if (value === 'inspect') setInspecting(true)
    else if (value === 'ai') void copyAi(aiText)
    else if (value === 'link') void copyLink(shareLink(id))
    else charts.act(value)
  }

  return (
    <span className="panel-menu">
      <Menu controller={menu} onAction={act} defaultOpen={openOnMount} onOpenChange={pressed.onOpenChange}>
        <MenuTrigger className="btn btn-ghost btn-icon" aria-label={`Panel menu: ${title}`}>
          <Icon name={note ? 'check' : 'more'} />
        </MenuTrigger>
        <MenuContent aria-label={`${title} actions`} align="end" {...pressed.place}>
          <PlaceItems place={place} />
          {place ? null : <SizeItem id={id} panel={target} />}
          <TableItem panel={target} />
          <MenuItem value="inspect">
            <Icon name="code" />
            Inspect data
          </MenuItem>
          <MenuItem value="ai">
            <Icon name="copy" />
            Copy for AI
          </MenuItem>
          {place ? null : (
            <MenuItem value="link">
              <Icon name="link" />
              Share link
            </MenuItem>
          )}
          <SaveItems panel={target} />
        </MenuContent>
      </Menu>
      {note ? (
        <span className="visually-hidden" role="status">
          {note}
        </span>
      ) : null}
      {charts.table}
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
