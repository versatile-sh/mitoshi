import { useRef, useState } from 'react';
import { jobIcons } from '@/components/run-icons';
import { Clay, Count, playAgain, Swap, vars, type ClayPiece } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { Segmented } from '@/kit/segmented';
import { useText } from '@/lib/text';
import { changes, clock, jobOf, lengthOf, share, wall } from '../../src/run';

type Finding = 'slow' | 'wait' | 'broke';

const install = jobOf('install');
const build = jobOf('build');
const api = jobOf('api');
const browser = jobOf('browser');
const split = changes.find(({ id }) => id === 'split')!;
const machine = changes.find(({ id }) => id === 'machine')!;

const findings: Record<Finding, { mark: ClayPiece; at: number; figure: string }> = {
  slow: { mark: clay.stopwatchVioletTiny, at: share((browser.start + browser.end) / 2), figure: clock(split.saved) },
  wait: { mark: clay.hourglassTiny, at: share(api.start), figure: clock(machine.saved) },
  broke: { mark: clay.unpluggedVioletTiny, at: share(browser.end), figure: '1' },
};
const ids = Object.keys(findings) as Finding[];

const place = (from: number, to: number) => vars({ '--from': share(from), '--long': share(to - from) });

function Name({ id, from, to }: { id: keyof typeof jobIcons; from: number; to: number }) {
  const { jobs } = useText().run;
  const Glyph = jobIcons[id];
  const job = jobOf(id);
  return (
    <li data-job={id} style={place(from, to)}>
      <Glyph />
      {jobs[id]} <small>{clock(lengthOf(job))}</small>
    </li>
  );
}

/** One run as a line of clay: the binoculars walk along it to what the reader asks about, and the piece under them turns violet. */
export function Look() {
  const { look: text, run } = useText();
  const [asked, setAsked] = useState<Finding>();
  const finding = asked ?? 'slow';
  const steps = useRef<HTMLSpanElement>(null);
  const lit = (id: Finding) => finding === id || undefined;
  const said: Record<Finding, [string, string]> = {
    slow: [text.slow.say(split.machines!), text.slow.why(clock(split.end), clock(wall))],
    wait: [text.wait.say, text.wait.why(clock(api.start - api.free))],
    broke: [text.broke.say, text.broke.why],
  };
  return (
    <div className="k-stage look" data-finding={finding} data-asked={asked && true}>
      <div className="look-run">
        <div className="look-lane" data-lane="side" aria-hidden="true">
          <span className="k-groove" style={place(api.free, api.end)} />
          <span className="look-piece" style={place(api.start, api.end)}>
            <span className="k-roll" />
          </span>
          <span className="look-piece" data-lit={lit('wait')} style={place(api.free, api.start)}>
            <span className="k-tile" data-tone="pigment" />
          </span>
        </div>
        <div className="look-lane" data-lane="line" aria-hidden="true">
          <span className="k-groove" style={place(0, wall)} />
          <span className="look-piece" data-job="install" style={place(install.start, install.end)}>
            <span className="k-roll" />
          </span>
          <span className="look-piece" data-job="build" style={place(build.start, build.end)}>
            <span className="k-roll" />
          </span>
          <span className="look-piece" data-job="browser" data-lit={lit('slow')} style={place(browser.start, browser.end)}>
            <span className="k-roll" />
            <span className="k-roll" data-tone="pigment" />
          </span>
          <span className="look-piece" data-job="broken" data-lit={lit('broke')} style={place(browser.start, browser.end)}>
            <span className="k-tile" />
            <span className="k-tile" data-tone="pigment" />
          </span>
        </div>
        <ol className="look-names" aria-label={run.rows}>
          <Name id="install" from={0} to={build.start} />
          <Name id="build" from={build.start} to={browser.start} />
          <Name id="api" from={api.free} to={api.end} />
          <Name id="browser" from={browser.start} to={browser.end} />
        </ol>
        <span className="look-at" aria-hidden="true" style={vars({ '--at': findings[finding].at })}>
          <span>
            <span ref={steps}>
              <Clay piece={clay.binoculars} size="100%" shown="(width < 48rem) 5rem, 10rem" first />
            </span>
          </span>
        </span>
      </div>
      <div className="look-says">
        <div className="look-pick">
          <p>{text.example(clock(wall))}</p>
          <Segmented
            label={text.choose}
            value={finding}
            onChange={(next) => {
              setAsked(next);
              playAgain(steps.current);
            }}
            choices={ids.map((id) => ({
              value: id,
              label: (
                <>
                  <Clay piece={findings[id].mark} size="1.5rem" lies square />
                  {text[id].name}
                </>
              ),
            }))}
          />
        </div>
        <div className="look-words" aria-live="polite">
          <Count className="look-figure">{findings[finding].figure}</Count>
          <Swap
            value={finding}
            of={ids.map((id) => ({
              value: id,
              show: (
                <>
                  <b>{said[id][0]}</b>
                  <small>{said[id][1]}</small>
                </>
              ),
            }))}
          />
        </div>
      </div>
    </div>
  );
}
