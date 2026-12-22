import { memo, useEffect, useRef, useState, type PointerEvent } from 'react';
import { Pause, Play, Replay } from '@/components/icons';
import { RunPicture, RunShape } from '@/components/run-picture';
import { clock, jobs, runUrl, stepAt, tallyAt, wall, type Job } from '../../src/run';

type Mode = 'playing' | 'held' | 'over';
type Pick = { index: number; second: number };

const minutes = Array.from({ length: Math.floor(wall / 300) + 1 }, (_, i) => i * 5);
const Picture = memo(RunPicture);
const Shape = memo(RunShape);

function place(film: Animation, share: number) {
  const { delay = 0, duration } = film.effect!.getTiming();
  film.pause();
  film.currentTime = delay + share * Number(duration);
}

function tallyText(second: number): string {
  const { waiting, running, passed, stopped, failed } = tallyAt(second);
  const over = [[passed, 'passed'], [stopped, 'stopped'], [failed, 'failed']] as const;
  const live = [[running, 'running'], [waiting, 'waiting'], [passed + stopped + failed, 'done']] as const;
  return (second >= wall ? over : live)
    .filter(([count]) => count > 0)
    .map(([count, word]) => `${count}\u00a0${word}`)
    .join(', ');
}

function jobText(job: Job, second: number): string {
  if (second < job.queued) return `starts at ${clock(job.start)}`;
  if (second < job.start) return `waiting for a runner, ${clock(second - job.queued)} so far`;
  if (second < job.end) {
    const step = stepAt(job, second);
    return step ? `${step.name}, ${clock(step.end - step.start)}` : 'between two steps';
  }
  const word = job.result === 'success' ? 'passed' : job.result === 'failure' ? 'failed' : 'stopped at its limit';
  return `${word} after ${clock(job.end - job.start)}`;
}

/** One real run that plays once and then follows the pointer: the horizontal axis is time, every line is a job. */
export function LiveRun({ children }: { children: React.ReactNode }) {
  const stage = useRef<HTMLElement>(null);
  const plot = useRef<HTMLDivElement>(null);
  const slider = useRef<HTMLInputElement>(null);
  const [mode, setMode] = useState<Mode>('playing');
  const [tally, setTally] = useState(() => tallyText(wall));
  const [pick, setPick] = useState<Pick | null>(null);

  const films = () => stage.current?.getAnimations({ subtree: true }).filter((film) => film instanceof CSSAnimation) ?? [];

  const wake = () => {
    if (stage.current) stage.current.dataset.live = '';
    return films();
  };

  const show = (second: number) => {
    setTally(tallyText(second));
    if (!slider.current) return;
    slider.current.value = String(Math.round(second));
    slider.current.setAttribute('aria-valuetext', `${clock(second)}: ${tallyText(second)}`);
  };

  const seek = (second: number) => {
    for (const film of wake()) place(film, second / wall);
    setMode('held');
    show(second);
  };

  const play = () => {
    for (const film of wake()) film.play();
    setMode('playing');
  };

  useEffect(
    function followTheFilm() {
      if (mode !== 'playing') return;
      let frame = 0;
      const tick = () => {
        const second = (films()[0]?.effect?.getComputedTiming().progress ?? 1) * wall;
        show(second);
        if (second >= wall) setMode('over');
        else frame = requestAnimationFrame(tick);
      };
      tick();
      return () => cancelAnimationFrame(frame);
    },
    [mode],
  );

  const scrub = (event: PointerEvent<HTMLDivElement>) => {
    const box = plot.current!.getBoundingClientRect();
    const second = Math.min(Math.max((event.clientX - box.left) / box.width, 0), 1) * wall;
    const index = Math.min(Math.max(Math.floor(((box.bottom - event.clientY) / box.height) * jobs.length), 0), jobs.length - 1);
    seek(second);
    setPick({ index, second });
  };

  const release = () => {
    if (!pick) return;
    setPick(null);
    if (pick.second >= wall) setMode('over');
    else play();
  };

  const picked = pick && jobs[pick.index]!;
  const step = pick && picked && stepAt(picked, pick.second);
  const Icon = mode === 'playing' ? Pause : mode === 'held' ? Play : Replay;

  return (
    <figure className="run" ref={stage} data-mode={mode}>
      <figcaption className="sr-only">
        A real run of <a href={runUrl}>versatile-sh/vtc on GitHub Actions</a>: {jobs.length} jobs in {clock(wall)}.
      </figcaption>
      <div className="run-plot" ref={plot}>
        <div
          className="run-touch"
          onPointerDown={(event) => {
            event.currentTarget.setPointerCapture(event.pointerId);
            scrub(event);
          }}
          onPointerMove={(event) => {
            if (event.pointerType === 'mouse' || event.buttons) scrub(event);
          }}
          onPointerUp={(event) => {
            if (event.pointerType !== 'mouse') release();
          }}
          onPointerCancel={release}
          onPointerLeave={release}
        />
        <Shape />
        <div className="run-wipe">
          <div className="run-under">
            <Picture />
          </div>
        </div>
        {pick && picked && (
          <div className="run-pick" aria-hidden="true" style={{ bottom: `${(pick.index / jobs.length) * 100}%`, height: `${100 / jobs.length}%` }}>
            <i style={{ left: `${(picked.start / wall) * 100}%`, width: `${(Math.max(Math.min(picked.end, pick.second) - picked.start, 0) / wall) * 100}%` }} />
            {step && <b style={{ left: `${(step.start / wall) * 100}%`, width: `${((pick.second - step.start) / wall) * 100}%` }} />}
          </div>
        )}
        <div className="run-head" aria-hidden="true" />
        <div className="run-read">
          <p className="run-clock">
            <span>{clock(wall)}</span>
          </p>
          <button
            type="button"
            className="icon-button run-button"
            aria-label={mode === 'playing' ? 'Pause' : mode === 'held' ? 'Play' : 'Play the run again'}
            onClick={() => {
              if (mode !== 'playing') return play();
              for (const film of films()) film.pause();
              setMode('held');
            }}
          >
            <Icon />
          </button>
          <p className="run-tally" aria-hidden="true">
            {tally}
          </p>
          <p className="run-now" aria-hidden="true">
            {pick && picked ? (
              <>
                <span>{picked.name}</span> {jobText(picked, pick.second)}
              </>
            ) : null}
          </p>
        </div>
        <div className="run-found">{children}</div>
      </div>
      <div className="run-axis">
        {minutes.map((minute) => (
          <span key={minute} aria-hidden="true" style={{ left: `${+((minute * 60 * 100) / wall).toFixed(2)}%` }}>
            {minute}m
          </span>
        ))}
        <input
          ref={slider}
          type="range"
          min={0}
          max={wall}
          step={5}
          defaultValue={wall}
          aria-label="Time in the run"
          aria-valuetext={`${clock(wall)}: ${tallyText(wall)}`}
          onInput={(event) => seek(Number(event.currentTarget.value))}
        />
      </div>
    </figure>
  );
}
