import { Check, Copy } from '@/components/icons';
import { useText } from '@/lib/text';
import { useCopy } from '@/lib/use-copy';

/** A command that breaks only between its words: a flag keeps its dashes, a pipe stays with the program behind it. */
export function Command({ text }: { text: string }) {
  return text.split(/(?<!\|) /).flatMap((word, i) => [
    i ? ' ' : '',
    <span key={i} className="word">
      {word}
    </span>,
  ]);
}

/** A command as plain text with a small copy key behind it, for a place where a box would ask for too much. */
export function CopyLine({ command, label }: { command: string; label: string }) {
  const { copied: done, copyFailed } = useText().page;
  const { state, copy } = useCopy(command);
  const copied = state === 'copied';
  return (
    <div className="copy-line">
      <code>
        <Command text={command} />
      </code>
      <button type="button" className="icon-button" aria-label={label} title={label} onClick={copy}>
        {copied ? <Check /> : <Copy />}
      </button>
      <span className="sr-only" role="status">
        {copied ? done : state === 'failed' ? copyFailed : ''}
      </span>
    </div>
  );
}

/** Text with `code` spans: each backtick pair becomes an inline code element. */
export function Inline({ text }: { text: string }) {
  return (
    <>
      {text.split('`').map((part, i) =>
        i % 2 ? (
          <code key={i} className="inline-code">
            {part}
          </code>
        ) : (
          part
        ),
      )}
    </>
  );
}
