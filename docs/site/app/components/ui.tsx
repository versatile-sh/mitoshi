import { useRef, type ReactNode } from 'react';
import { Check, Copy } from '@/components/icons';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';
import { sampleTagText } from '@/lib/sample';

type Option<T extends string> = { value: T; label: string };

/** One choice among a few: tabs when it controls panels (give ids), a radio group when it only sets a value. Arrow keys, Home and End move the choice and the focus. */
export function Segmented<T extends string>({ label, value, options, onChange, ids }: { label: string; value: T; options: Option<T>[]; onChange: (value: T) => void; ids?: string }) {
  const box = useRef<HTMLDivElement>(null);
  const tabs = ids !== undefined;
  function move(event: React.KeyboardEvent, index: number) {
    const last = options.length - 1;
    const next = event.key === 'ArrowRight' || event.key === 'ArrowDown' ? (index === last ? 0 : index + 1) : event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? (index === 0 ? last : index - 1) : event.key === 'Home' ? 0 : event.key === 'End' ? last : -1;
    if (next < 0) return;
    event.preventDefault();
    onChange(options[next]!.value);
    box.current?.querySelectorAll('button')[next]?.focus();
  }
  return (
    <div ref={box} className="segmented" role={tabs ? 'tablist' : 'radiogroup'} aria-label={label}>
      {options.map((option, index) => {
        const on = option.value === value;
        return (
          <button
            key={option.value}
            type="button"
            role={tabs ? 'tab' : 'radio'}
            id={tabs ? `${ids}-tab-${option.value}` : undefined}
            aria-controls={tabs ? `${ids}-panel-${option.value}` : undefined}
            aria-selected={tabs ? on : undefined}
            aria-checked={tabs ? undefined : on}
            tabIndex={on ? 0 : -1}
            onClick={() => onChange(option.value)}
            onKeyDown={(event) => move(event, index)}
          >
            {option.label}
          </button>
        );
      })}
    </div>
  );
}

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

/** The label that every illustrative screen carries. */
export function SampleTag() {
  return <span className="sample-tag">{sampleTagText}</span>;
}

/** The frame of one illustrative screen: a title bar with the sample label, then the content. */
export function Screen({ title, children, className = '' }: { title: ReactNode; children: ReactNode; className?: string }) {
  return (
    <div className={`screen ${className}`}>
      <div className="screen-bar">
        <span className="screen-title">{title}</span>
        <SampleTag />
      </div>
      <div className="screen-body">{children}</div>
    </div>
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

type StateKind = 'passed' | 'running' | 'failed' | 'queued';

const stateLabel: Record<StateKind, string> = { passed: 'Passed', running: 'Running', failed: 'Failed', queued: 'Queued' };

/** A check state told by shape and text, never by colour: a filled disc, a half-hatched ring, a square with a cross, a hollow ring. An empty label makes it decorative, for a place that already prints the state. */
export function StateIcon({ state, label = stateLabel[state] }: { state: StateKind; label?: string }) {
  return (
    <span className={`state state-${state}`} role={label ? 'img' : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : true}>
      <svg viewBox="0 0 16 16" aria-hidden="true">
        {state === 'passed' ? (
          <>
            <circle cx="8" cy="8" r="7" className="fill" />
            <path d="M4.6 8.2 7 10.5l4.4-5" className="cut" />
          </>
        ) : null}
        {state === 'running' ? (
          <>
            <circle cx="8" cy="8" r="6.5" className="state-ring" />
            <path d="M8 1.5a6.5 6.5 0 0 1 0 13Z" className="fill" />
          </>
        ) : null}
        {state === 'failed' ? (
          <>
            <rect x="1.5" y="1.5" width="13" height="13" className="fill" />
            <path d="m5.2 5.2 5.6 5.6m0-5.6-5.6 5.6" className="cut" />
          </>
        ) : null}
        {state === 'queued' ? <circle cx="8" cy="8" r="6.5" className="state-ring dashed" /> : null}
      </svg>
    </span>
  );
}
