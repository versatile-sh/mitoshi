import { useState } from 'react'
import { CodeBlock } from '../../ui'
import { OpenRow } from '../settings/OpenRow'

/** The lines of the configuration file that say the same as the panel, closed until somebody asks. */
export const AsYaml = ({ code, label }: { code: string; label: string }) => {
  const [open, setOpen] = useState(false)
  return (
    <OpenRow
      id="alerting-yaml"
      label="As YAML"
      help="The same in mitoshi.yaml."
      open={open}
      onToggle={() => setOpen((v) => !v)}
    >
      <div className="al-file">
        <CodeBlock code={code} label={label} />
      </div>
    </OpenRow>
  )
}
