import { useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { MenuItem, MenuSeparator } from '@ui-sdk/react/menu'
import { bring } from '../../lib/bring'
import { csvOf } from '../../lib/chart/csv'
import { chartsIn, type ChartSource } from '../../lib/chart/source'
import { fileName, saveFile } from '../../lib/save'
import { Button } from '../Button'
import { Icon, type IconName } from '../Icon'
import { ChartTable } from './ChartTable'
import { Dialog } from './Dialog'

const NOTE_MS = 1600

type Panel = RefObject<Element | null>

/** A short note about what a menu just did, gone by itself. */
export const useNote = (): [string, (text: string) => void] => {
  const [note, setNote] = useState('')
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const say = (text: string): void => {
    clearTimeout(timer.current)
    setNote(text)
    timer.current = setTimeout(() => setNote(''), NOTE_MS)
  }
  return [note, say]
}

const Item = ({ value, icon, children }: { value: string; icon: IconName; children: ReactNode }) => (
  <MenuItem value={value}>
    <Icon name={icon} />
    <span>{children}</span>
  </MenuItem>
)

/** The menu item that shows the charts of a panel as a table; nothing in a panel without a chart. */
export const TableItem = ({ panel }: { panel: Panel }) =>
  chartsIn(panel.current).length > 0 ? (
    <Item value="table" icon="table">
      Show as table
    </Item>
  ) : null

/** The menu items that save the charts of a panel as files; nothing in a panel without a chart. */
export const SaveItems = ({ panel }: { panel: Panel }) =>
  chartsIn(panel.current).length > 0 ? (
    <>
      <MenuSeparator />
      <Item value="png" icon="image">
        Download picture (PNG)
      </Item>
      <Item value="svg" icon="image">
        Download picture (SVG)
      </Item>
      <Item value="csv" icon="download">
        Download CSV
      </Item>
    </>
  ) : null

/** What the menu of a panel does with its charts: `act` answers the items above and `table` is the dialog with their data. */
export const useChartTools = (
  title: string,
  panel: Panel,
  say: (text: string) => void,
): { act: (value: string) => void; table: ReactNode } => {
  const [open, setOpen] = useState(false)
  const [sources, setSources] = useState<ChartSource[]>([])
  const saveCsv = (list: readonly ChartSource[]): void => {
    saveFile(fileName(title, 'csv', Date.now()), new Blob([csvOf(list)], { type: 'text/csv;charset=utf-8' }))
    say('CSV saved')
  }
  const savePicture = async (form: 'png' | 'svg'): Promise<void> => {
    try {
      const { pictureFile } = await bring(() => import('../../lib/chart/draw'))
      const file = await pictureFile(form, panel.current, title)
      saveFile(fileName(title, form, Date.now()), file)
      say('Picture saved')
    } catch {
      say('The picture could not be made')
    }
  }
  const act = (value: string): void => {
    if (value === 'png' || value === 'svg') void savePicture(value)
    else if (value === 'csv') saveCsv(chartsIn(panel.current).map((c) => c.source()))
    else if (value === 'table') {
      setSources(chartsIn(panel.current).map((c) => c.source()))
      setOpen(true)
    }
  }
  return {
    act,
    table: (
      <Dialog open={open} onClose={() => setOpen(false)} title={`${title} as a table`} size="lg">
        <div data-slot="inspect-actions">
          <Button variant="secondary" icon="download" onClick={() => saveCsv(sources)}>
            Download CSV
          </Button>
        </div>
        {sources.map((s, i) => (
          <ChartTable key={i} source={s} titled={sources.length > 1} />
        ))}
      </Dialog>
    ),
  }
}
