import { useState } from 'react';
import { Copy, Check } from '@/components/icons';
import { Screen, Segmented, StateIcon } from '@/components/ui';
import { button } from '@/lib/skin';
import { useCopy } from '@/lib/use-copy';
import { diagnoses } from '@/lib/sample';

const fixCommand = 'mitoshi analyze <run-url> --format prompt';

/** Diagnosis and logs explorer: the failure, its supporting log line, the same message in earlier runs, and a fix prompt you review before you share it. */
export function DiagnosisScreen() {
  const [id, setId] = useState(diagnoses[0]!.id);
  const [line, setLine] = useState(false);
  const [history, setHistory] = useState(false);
  const [prompt, setPrompt] = useState(false);
  const d = diagnoses.find((x) => x.id === id) ?? diagnoses[0]!;
  const { state, copy } = useCopy(fixCommand);
  const pick = (next: string) => {
    setId(next);
    setLine(false);
    setHistory(false);
    setPrompt(false);
  };
  return (
    <Screen title="Failures › Diagnosis">
      <div className="diag-top">
        <Segmented label="Sample failure" value={id} options={diagnoses.map((x) => ({ value: x.id, label: x.label }))} onChange={pick} />
        <p className="diag-status">
          <StateIcon state="failed" /> Check Tests: Failed
        </p>
      </div>

      <div className="diag-card">
        <p className="diag-kind">
          <span className="chip">{d.kind}</span>
        </p>
        <h3 className="diag-title">{d.title}</h3>
        <p className="diag-hint">
          Reproduce: <code className="inline-code">{d.hint}</code>
        </p>
        <div className="diag-actions">
          <button type="button" className={button({ variant: line ? 'primary' : 'secondary', size: 'sm' })} aria-pressed={line} onClick={() => setLine((v) => !v)}>
            Open the supporting line
          </button>
          <button type="button" className={button({ variant: history ? 'primary' : 'secondary', size: 'sm' })} aria-pressed={history} onClick={() => setHistory((v) => !v)}>
            Search across runs
          </button>
          <button type="button" className={button({ variant: prompt ? 'primary' : 'quiet', size: 'sm' })} aria-pressed={prompt} onClick={() => setPrompt((v) => !v)}>
            Review the fix prompt
          </button>
        </div>
      </div>

      <div className="diag-panes">
        <div className="pane" data-open={line || undefined}>
          <p className="pane-title">Log of the failed step</p>
          <div className="pane-body">
            <pre className="log pane-content" aria-hidden={!line}>
              {d.lines.map((l) => (
                <span key={l.n} className={l.mark ? 'log-line log-mark' : 'log-line'}>
                  <span className="log-n">{l.n}</span>
                  {l.text}
                </span>
              ))}
            </pre>
            <p className="pane-empty" aria-hidden={line}>
              Open the supporting line to read it.
            </p>
          </div>
        </div>
        <div className="pane" data-open={history || undefined}>
          <p className="pane-title">Same message in earlier runs</p>
          <div className="pane-body">
            <div className="pane-content" aria-hidden={!history}>
              <ul className="earlier">
                {d.earlier.map((e) => (
                  <li key={e}>{e}</li>
                ))}
              </ul>
              <p className="verdict">{d.verdict}</p>
            </div>
            <p className="pane-empty" aria-hidden={history}>
              Search across runs to see when it appeared before.
            </p>
          </div>
        </div>
      </div>

      <div className="prompt-review" data-open={prompt || undefined}>
        <div className="pane-content prompt-content" aria-hidden={!prompt} inert={!prompt}>
          <p>
            <strong>Before you share it.</strong> The fix prompt lists the failures first, then the findings, and is capped at 12000 tokens. It can contain job and step names, file paths and log excerpts. They come from CI, so check them for anything private.
          </p>
          <div className="prompt-command">
            <code className="inline-code">{fixCommand}</code>
            <button type="button" className={button({ variant: 'primary', size: 'sm' })} onClick={copy}>
              {state === 'copied' ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
              {state === 'copied' ? 'Copied' : 'Copy command'}
            </button>
          </div>
        </div>
        <p className="pane-empty" aria-hidden={prompt}>
          Nothing is shared until you copy a prompt yourself.
        </p>
      </div>
    </Screen>
  );
}
