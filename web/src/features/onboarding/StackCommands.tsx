import { useState } from 'react'
import { CodeBlock, Picker, type PickerOption } from '../../ui'
import { STACKS, noteOf, stackOf } from './stacks'

const OPTIONS: PickerOption[] = STACKS.map((s) => ({ value: s.id, text: s.label }))

type StackCommandsProps = { mode: 'sampler' | 'local' }

/** A stack picker with the native test command of that stack: the command that writes the file for the sampler, or the command to record through `mitoshi run`. */
export const StackCommands = ({ mode }: StackCommandsProps) => {
  const [id, setId] = useState<string>(STACKS[0]?.id ?? 'go')
  const stack = stackOf(id)
  const note = noteOf(stack.id)
  return (
    <div className="stacks">
      <Picker
        label="Test stack"
        triggerClassName="chip-btn is-set"
        trigger={
          <>
            <span className="chip-key">Stack</span>
            <span className="chip-value">{stack.label}</span>
          </>
        }
        options={OPTIONS}
        value={stack.id}
        onSelect={setId}
      />
      <CodeBlock
        code={mode === 'local' ? `mitoshi run -- ${stack.run}` : stack.record}
        label={`${stack.label} test command`}
      />
      {mode === 'sampler' ? (
        <p className="muted stacks-note">
          Set <code>progress-file</code> to the file it writes and <code>progress-format: {stack.format}</code>{' '}
          in the sampler action. {note}
        </p>
      ) : note ? (
        <p className="muted stacks-note">{note}</p>
      ) : null}
    </div>
  )
}
