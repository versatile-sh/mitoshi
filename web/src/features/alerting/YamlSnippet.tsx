import { useId, useState } from 'react'
import { Button, Collapse } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'

/** A copyable YAML snippet behind a disclosure button that opens it with an animated height. */
export const YamlSnippet = ({ code, label }: { code: string; label: string }) => {
  const [open, setOpen] = useState(false)
  const id = useId()
  return (
    <div className="al-yaml">
      <Button
        variant="ghost"
        icon="chevron-right"
        className="al-yaml-toggle"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen((v) => !v)}
      >
        YAML snippet
      </Button>
      <Collapse open={open} id={id}>
        <CodeBlock code={code} label={label} />
      </Collapse>
    </div>
  )
}
