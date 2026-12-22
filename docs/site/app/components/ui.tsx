import { Check, Copy } from '@/components/icons';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';

/** A command that breaks only between its words, so that a flag keeps its dashes. */
export function Command({ text }: { text: string }) {
  return text.split(' ').flatMap((word, i) => [
    i ? ' ' : '',
    <span key={i} className="word">
      {word}
    </span>,
  ]);
}

/** A command in a monospace box with one copy button that confirms in place. */
export function CopyCommand({ command, label = 'Copy', prompt = false }: { command: string; label?: string; prompt?: boolean }) {
  const { state, copy } = useCopy(command);
  const copied = state === 'copied';
  return (
    <div className="command">
      <code>
        {prompt ? (
          <span className="command-prompt" aria-hidden="true">
            ${' '}
          </span>
        ) : null}
        <Command text={command} />
      </code>
      <button type="button" className={`${button({ variant: 'primary', size: 'sm' })} copy-button`} aria-label={label} onClick={copy} data-copied={copied || undefined}>
        <span className="idle">
          <Copy aria-hidden="true" /> <span>{label}</span>
        </span>
        <span className="done" aria-hidden="true">
          <Check aria-hidden="true" /> <span>Copied</span>
        </span>
      </button>
      <span className="sr-only" role="status">
        {copied ? 'Copied' : state === 'failed' ? 'Copy failed: select the command and copy it by hand' : ''}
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
