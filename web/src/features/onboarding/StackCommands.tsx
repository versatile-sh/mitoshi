import { useState } from 'react'
import { CodeBlock, Picker } from '../../ui'
import { STACKS, noteOf, stackOf, type Stack, type StackId } from './stacks'

type StackPickerProps = { stacks: readonly Stack[]; value: StackId; onSelect: (id: string) => void }

/** The choice of a test stack, whose command stands beside or under it. */
export const StackPicker = ({ stacks, value, onSelect }: StackPickerProps) => (
  <Picker
    label="Test stack"
    triggerClassName="chip-btn"
    trigger={
      <>
        <span className="chip-key">Stack</span>
        <span className="chip-value">{stackOf(value).label}</span>
      </>
    }
    options={stacks.map((s) => ({ value: s.id, text: s.label }))}
    value={value}
    onSelect={onSelect}
  />
)

/** A stack picker with the command that records the tests of that stack through `mitoshi run`. */
export const StackCommands = () => {
  const [id, setId] = useState<string>('go')
  const stack = stackOf(id)
  const note = noteOf(stack.id)
  return (
    <div className="stacks">
      <StackPicker stacks={STACKS} value={stack.id} onSelect={setId} />
      <CodeBlock code={`mitoshi run -- ${stack.run}`} label={`${stack.label} test command`} />
      {note ? <p className="muted stacks-note">{note}</p> : null}
    </div>
  )
}
