import type { ReactNode } from 'react';
import { Check, Copy } from '@/components/icons';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';

/** A command in a monospace box with one copy button that confirms in place. */
export function CopyCommand({ command, label = 'Copy', prompt = true }: { command: string; label?: string; prompt?: boolean }) {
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
        {command}
      </code>
      <button type="button" className={`${button({ variant: 'primary', size: 'sm' })} copy-button`} onClick={copy} data-copied={copied || undefined}>
        <span className="idle">
          <Copy aria-hidden="true" /> {label}
        </span>
        <span className="done" aria-hidden="true">
          <Check aria-hidden="true" /> Copied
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

/** The head of a landing section: one headline and one supporting paragraph. */
export function SectionHead({ id, title, lead, children }: { id: string; title: string; lead: string; children?: ReactNode }) {
  return (
    <header className="section-head">
      <h2 id={id}>{title}</h2>
      <div className="section-lead">
        <p className="lead">{lead}</p>
        {children}
      </div>
    </header>
  );
}
