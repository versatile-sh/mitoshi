import { memo, useEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react';
import { Pause, Play, Replay } from '@/components/icons';
import { Minutes } from '@/components/minutes';
import { Legend, percent, RunRows } from '@/components/run-rows';
import { button } from '@/lib/skin';
import { useText } from '@/lib/text';
import { clock, jobs, stepAt, tallyAt, wall, type Job } from '../../src/run';
import type { Messages } from '@/messages/en';

type Mode = 'playing' | 'held' | 'over';
type Pick = { index: number; second: number };
type Text = Messages['run'];

const Rows = memo(RunRows);

function place(film: Animation, share: number) {
  const { delay = 0, duration } = film.effect!.getTiming();
  film.pause();
  film.currentTime = delay + share * Number(duration);
}

function secondOf(film?: AnimationEffect | null): number {
  return (film?.getComputedTiming().progress ?? 1) * wall;
}

function tallyText(second: number, text: Text['states']): string {
  const { waiting, running, passed, failed, skipped } = tallyAt(second);
  const ended = passed + failed + skipped;
  const over = [[passed, text.passed], [failed, text.failed], [skipped, text.skipped]] as const;
  const live = [[running, text.running], [waiting, text.waiting], [ended, text.done(ended)]] as const;
  return (second >= wall ? over : live)
    .filter(([count]) => count > 0)
    .map(([count, word]) => `${count}\u00a0${word}`)
    .join(', ');
}

function jobText(job: Job, second: number, text: Text): string {
  if (job.result === 'skipped') return text.states.skipped;
  if (second < job.free) return text.startsAt(clock(job.start));
  if (second < job.start) return text.waits(clock(job.start - job.free));
  const step = stepAt(job, second);
  return step ? text.step(text.steps[step.id], clock(step.end - step.start)) : text.after(text.states[job.result], clock(job.end - job.start));
}

/** The example run, which plays once and can be moved along its clock; a row says what it was doing where the pointer stands. */
export function LiveRun({ children }: { children: ReactNode }) {
  const text = useText().run;
  const stage = useRef<HTMLElement>(null);
  const track = useRef<HTMLDivElement>(null);
  const face = useRef<HTMLParagraphElement>(null);
  const slider = useRef<HTMLInputElement>(null);
  const [mode, setMode] = useState<Mode>('playing');
  const [tally, setTally] = useState(() => tallyText(wall, text.states));
  const [pick, setPick] = useState<Pick | null>(null);

  const films = () => stage.current?.getAnimations({ subtree: true }).filter((film) => film instanceof CSSAnimation) ?? [];
  const cover = () => films().find(({ animationName }) => animationName === 'run-cover')?.effect;

  const wake = () => {
    if (stage.current) stage.current.dataset.live = '';
    return films();
  };

  const show = (second: number) => {
    const now = tallyText(second, text.states);
    setTally(now);
    face.current?.style.setProperty('--second', String(Math.round(second)));
    if (!slider.current) return;
    slider.current.value = String(Math.round(second));
    slider.current.setAttribute('aria-valuetext', `${clock(second)}: ${now}`);
  };

  const seek = (second: number) => {
    for (const film of wake()) place(film, second / wall);
    setMode(second < wall ? 'held' : 'over');
    show(second);
  };

  const play = () => {
    for (const film of wake()) film.play();
    setMode('playing');
  };

  useEffect(
    function followTheFilm() {
      if (mode !== 'playing') return;
      const film = cover();
      const tick = () => {
        const second = secondOf(film);
        show(second);
        if (second >= wall) setMode('over');
      };
      tick();
      const beat = setInterval(tick, 100);
      return () => clearInterval(beat);
    },
    [mode],
  );

  const point = (event: PointerEvent<HTMLDivElement>) => {
    const box = track.current!.getBoundingClientRect();
    const second = Math.min(Math.max((event.clientX - box.left) / box.width, 0), 1) * wall;
    const index = Math.min(Math.max(Math.floor(((event.clientY - box.top) / box.height) * jobs.length), 0), jobs.length - 1);
    setPick({ index, second });
  };

  const picked = pick && jobs[pick.index]!;
  const step = pick && picked && stepAt(picked, pick.second);
  const [Icon, name] = ({ playing: [Pause, text.pause], held: [Play, text.play], over: [Replay, text.again] } as const)[mode];

  return (
    <figure className="run" ref={stage} data-mode={mode}>
      <figcaption className="sr-only">
        {text.what} {text.all(jobs.length)} {tallyText(wall, text.states)}, {clock(wall)}.
      </figcaption>
      <div className="run-over">
        <div className="run-read">
          <p className="run-clock" ref={face}>
            <span>{clock(wall)}</span>
          </p>
          <button
            type="button"
            className={`${button({ variant: 'secondary', size: 'sm' })} run-button`}
            onClick={() => (mode === 'playing' ? seek(secondOf(cover())) : play())}
          >
            <Icon /> {name}
          </button>
          <p className="run-what" aria-hidden="true">
            {text.what}{' '}
            <span>
              {text.all(jobs.length)} {tally}
            </span>
          </p>
          <p className="run-now" aria-hidden="true">
            {pick && picked && (
              <>
                <b>{text.jobs[picked.id]}</b> {jobText(picked, pick.second, text)}
              </>
            )}
          </p>
        </div>
        <div className="run-why">{children}</div>
      </div>
      <div className="run-plot" onPointerDown={point} onPointerMove={point} onPointerLeave={() => setPick(null)} onPointerCancel={() => setPick(null)}>
        <Rows jobs={jobs} />
        <div className="run-track" ref={track} aria-hidden="true">
          {pick && step && <i className="run-pick" style={{ top: `${pick.index * 10}%`, left: percent(step.start), width: percent(step.end - step.start) }} />}
          <div className="run-cover" />
        </div>
      </div>
      <div className="run-axis">
        <Minutes />
        <input
          ref={slider}
          type="range"
          min={0}
          max={wall}
          step={4}
          defaultValue={wall}
          aria-label={text.time}
          aria-valuetext={`${clock(wall)}: ${tallyText(wall, text.states)}`}
          onInput={(event) => seek(Number(event.currentTarget.value))}
        />
      </div>
      <Legend />
    </figure>
  );
}
