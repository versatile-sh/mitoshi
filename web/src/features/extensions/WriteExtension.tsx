import { useState } from 'react'
import { CodeBlock } from '../../ui'
import { Choice } from '../settings/Choice'
import { OpenRow } from '../settings/OpenRow'
import { Fact, Setting } from '../settings/Setting'
import { kindLabel } from './words'
import type { ExtensionTemplate } from './types'

const keyOf = (t: ExtensionTemplate): string => `${t.kind}${t.program ? '-program' : ''}`

const nameOf = (t: ExtensionTemplate): string =>
  `${kindLabel[t.kind].label}${t.program ? ', with a program' : ''}`

/** The command and the files that begin an extension of each kind; open while there is none to look at. */
export const WriteExtension = ({ templates, none }: { templates: ExtensionTemplate[]; none: boolean }) => {
  const [open, setOpen] = useState(none)
  const [picked, setPicked] = useState('')
  const template = templates.find((t) => keyOf(t) === picked) ?? templates[0]
  if (!template) return null
  const { kind, program } = template
  return (
    <OpenRow
      id="write-extension"
      label="Write your own"
      help="A folder with one file. It works a few seconds after you save it."
      open={open}
      onToggle={() => setOpen((was) => !was)}
    >
      <Setting id="extension-kind" label="What it adds" mine aside={kindLabel[kind].adds}>
        <Choice
          label="What it adds"
          value={keyOf(template)}
          options={templates.map((t) => ({ value: keyOf(t), text: nameOf(t) }))}
          onSelect={setPicked}
        />
      </Setting>
      <Fact wide label="Command" help="It writes the folder with the files below.">
        <CodeBlock
          code={`mitoshi extension new ${kind} my-${kind}${program ? ' --program' : ''}`}
          label="the command that writes this folder"
        />
      </Fact>
      {template.files.map((f) => (
        <Fact
          wide
          key={f.name}
          label={<span className="mono">{f.name}</span>}
          help={f.exec ? 'It has to be executable.' : undefined}
        >
          <CodeBlock code={f.text} label={f.name} />
        </Fact>
      ))}
    </OpenRow>
  )
}
