import { useState } from 'react'
import type { RunKey } from '../../api/api'
import { Cell, ImageCompare, Note, Picker, type CompareImage, type PanelAction } from '../../ui'
import { saveFile } from './csv'
import { whyUnavailable, type Comparison } from './derive'
import { mediaUrl } from './e2eApi'
import type { E2EMedia } from './types'
import { pictureName, type Visual } from './visual'

const SEARCH_FROM = 9

const compareImage = (run: RunKey, m: E2EMedia | null): CompareImage | null =>
  m === null
    ? null
    : {
        name: m.name,
        src: mediaUrl(run, m),
        composite: m.composite,
        ...(m.available ? {} : { off: whyUnavailable(m) }),
      }

/** The picture the test made, or the whole file when it holds all three. */
const original = (run: RunKey, c: Comparison): PanelAction[] => {
  const file = c.actual ?? (c.diff?.composite ? c.diff : null)
  return file?.available
    ? [
        {
          label: c.actual ? 'Save the actual image' : 'Save the whole picture',
          icon: 'download',
          run: () => saveFile(mediaUrl(run, file), file.name),
        },
      ]
    : []
}

const TITLE = {
  id: 'e2e-compare',
  size: 'flow',
  reason: 'The two images of a comparison stay whole, also one above the other on a phone.',
  title: 'Screenshot comparison',
} as const

/** The pictures that a visual check compared, one comparison at a time when there are several, or one line that says how to get them. */
export const Comparisons = ({
  run,
  titles,
  visual: { list, note },
}: {
  run: RunKey
  titles: readonly string[]
  visual: Visual
}) => {
  const [picked, setPicked] = useState('')
  const c = list.find((x) => x.id === picked) ?? list[0]
  const said = note ? <Note icon="info">{note}</Note> : null
  if (!c) return said && <Cell {...TITLE}>{said}</Cell>
  const name = list.length === 1 ? pictureName(c.id, titles) : ''
  const picker =
    list.length > 1 ? (
      <Picker
        label="Picture to compare"
        triggerClassName="chip-btn"
        trigger={
          <>
            <span className="chip-key">Picture</span>
            <span className="chip-value">{c.id}</span>
          </>
        }
        options={list.map((x) => ({ value: x.id, text: x.id }))}
        value={c.id}
        onSelect={setPicked}
        searchable={list.length >= SEARCH_FROM}
      />
    ) : null
  return (
    <ImageCompare
      label={`Screenshot comparison ${c.id}`}
      expected={compareImage(run, c.expected)}
      actual={compareImage(run, c.actual)}
      diff={compareImage(run, c.diff)}
    >
      {(views, pictures) => (
        <Cell
          {...TITLE}
          {...(name ? { meta: name } : {})}
          more={original(run, c)}
          actions={
            picker || views ? (
              <>
                {picker}
                {views}
              </>
            ) : null
          }
        >
          <div className="e2e-media">
            {said}
            {pictures}
          </div>
        </Cell>
      )}
    </ImageCompare>
  )
}
