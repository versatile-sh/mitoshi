import { shownValue, thresholdText, type Threshold } from './model'
import { NumberBox, Setting, Standing } from './Setting'

export type ThresholdRowProps = {
  /** The id of the detector it belongs to. */
  of: string
  t: Threshold
  /** What was typed and is not saved. */
  text: string | undefined
  error: string | undefined
  disabled?: boolean
  /** Takes what is typed; nothing goes back to the saved value, an empty text to the default. */
  onText: (text: string | undefined) => void
}

/** What stands where the numbers of a detector would be when it has none: what it goes by, in the words of the server. */
export const NothingToSet = ({ fixed }: { fixed: string }) => (
  <p className="st-row muted">{['There is nothing to set.', fixed].filter(Boolean).join(' ')}</p>
)

/** One number of a detector with its unit, its default and the values that make sense. */
export const ThresholdRow = ({ of, t, text, error, disabled = false, onText }: ThresholdRowProps) => {
  const { unit, range } = thresholdText(t)
  const saved = shownValue(t, t.value)
  const standard = shownValue(t, t.default)
  const shown = text ?? saved
  const moved = text !== undefined && (text.trim() === '' ? standard : text.trim()) !== saved
  const box = `number-${of}-${t.key}`
  return (
    <Setting
      id={`${of}.${t.key}`}
      label={t.label}
      help={t.help}
      htmlFor={box}
      aside={
        <Standing
          error={error}
          was={moved ? saved : undefined}
          facts={`Default ${standard}, usual ${range}`}
          custom={t.custom}
          disabled={disabled}
          onReset={() => onText(moved ? undefined : '')}
        />
      }
    >
      <NumberBox
        id={box}
        value={shown}
        unit={unit}
        step={t.integer ? 1 : 'any'}
        invalid={Boolean(error)}
        disabled={disabled}
        onChange={onText}
      />
    </Setting>
  )
}
