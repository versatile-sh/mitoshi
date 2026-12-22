import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { aloneFor, aloneFrom, clock, jobs, slowest, toneOf, wall } from '../src/run';

type Card = { corner: string; title: string; description: string };
type Text = { font: 'title' | 'body'; size: number; fill: string; under?: string; x: number; y: number; words: string };

const width = 1200;
const height = 630;
const edge = 64;
const top = 372;
const pitch = 7;
const bottom = top + jobs.length * pitch;
const right = 20;

const at = (second: number) => +(edge + (second / wall) * (width - 2 * edge)).toFixed(1);
const row = (index: number) => bottom - (index + 0.5) * pitch;

function darkTokens(site: string): Record<string, string> {
  const css = readFileSync(join(site, 'app/app.css'), 'utf8');
  const dark = css.slice(css.indexOf('.dark {'));
  return Object.fromEntries([...dark.slice(0, dark.indexOf('}')).matchAll(/--([a-z-]+): (#[0-9a-f]{6});/g)].map(([, name, value]) => [name!, value!]));
}

function lines(text: string, limit: number): string[] {
  return text.split(' ').reduce<string[]>((all, word) => {
    const last = all.at(-1);
    if (last !== undefined && last.length + word.length < limit) all[all.length - 1] = `${last} ${word}`;
    else all.push(word);
    return all;
  }, []);
}

/** The picture a shared link shows: the recorded run of the landing page under the words of one part of the site. */
export function socialCard(site: string, brand: { mark: string; word: string }, card: Card): { ground: string; texts: Text[] } {
  const color = darkTokens(site);
  const bar = (index: number, from: number, to: number, fill: string, thick = 5) =>
    `<rect x="${at(from)}" y="${+(row(index) - thick / 2).toFixed(2)}" width="${+Math.max(at(to) - at(from) - 0.6, 0.5).toFixed(1)}" height="${thick}" fill="${fill}"/>`;
  const tones = { path: color.path!, prep: color['bar-prep']!, work: color.bar! };
  const minutes = Array.from({ length: Math.floor(wall / 300) + 1 }, (_, index) => index * 5);
  const y = row(slowest);
  const ground = [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}"><rect width="${width}" height="${height}" fill="${color.canvas}"/>`,
    ...minutes.map((minute) => `<rect x="${at(minute * 60)}" y="${minute < right ? top - 8 : 0}" width="1" height="${height}" fill="${color.line}"/>`),
    `<rect x="${edge}" y="${bottom + 6}" width="${width - 2 * edge}" height="1" fill="${color['line-strong']}"/>`,
    ...jobs.flatMap((job, index) => [
      job.start > job.queued ? bar(index, job.queued, job.start, color.wait!, 1) : '',
      ...(job.result === 'failure' ? [bar(index, job.end - 9, job.end, color.danger!)] : index === slowest ? [] : job.steps.map((step) => bar(index, step.start, step.end, tones[toneOf(job, step)]))),
    ]),
    bar(slowest, jobs[slowest]!.start, jobs[slowest]!.end, color.path!, 10),
    `<path d="M${at(aloneFrom)} ${y + 10}v7H${at(jobs[slowest]!.end)}v-7" fill="none" stroke="${color.path}" stroke-width="1.5"/>`,
    `<g transform="translate(${edge} 56) scale(1.75)"><path fill="${color.brand}" d="${brand.mark}"/></g><g transform="translate(${edge + 38} 56.5) scale(.0835)"><path fill="${color.fg}" d="${brand.word}"/></g></svg>`,
  ].join('');
  const beside = at(right * 60) + 14;
  const texts: Text[] = [
    { font: 'body', size: 20, fill: color.muted!, under: color.canvas, x: beside, y: 78, words: card.corner },
    ...lines(card.title, 18).map((words, index) => ({ font: 'title' as const, size: 82, fill: color.fg!, x: edge - 4, y: 172 + index * 80, words })),
    ...lines(card.description, 48).map((words, index) => ({ font: 'body' as const, size: 24, fill: color.muted!, x: edge, y: 308 + index * 32, words })),
    { font: 'title', size: 56, fill: color.fg!, under: color.canvas, x: beside - 2, y: y - 40, words: clock(wall) },
    { font: 'body', size: 22, fill: color.fg!, under: color.canvas, x: beside, y: y + 48, words: `One shard ran alone for ${clock(aloneFor)}.` },
    ...minutes.map((minute) => ({ font: 'body' as const, size: 15, fill: color.muted!, x: at(minute * 60) + 8, y: bottom + 32, words: `${minute}m` })),
  ];
  return { ground, texts };
}
