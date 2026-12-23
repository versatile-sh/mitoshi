import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Messages } from '../app/messages/en';
import { aloneFor, aloneFrom, clock, jobs, partsOf, slowJob, wall, type Part } from '../src/run';

type Card = { corner: string; title: string; description: string };
/** A text of the card, at its place, with the width it may take there. */
export type CardText = { font: 'title' | 'body'; size: number; fill: string; x: number; y: number; room: number; words: string };

const width = 1200;
const height = 630;
const edge = 64;
const names = 152;
const top = 340;
const pitch = 22;
const thick = 11;
const bottom = top + jobs.length * pitch;
const beside = 672;
const headlines = [
  { size: 70, letters: 18 },
  { size: 62, letters: 20 },
];

const at = (second: number) => +(edge + names + (second / wall) * (width - 2 * edge - names)).toFixed(1);
const row = (index: number) => top + (index + 0.5) * pitch;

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

/** The picture a shared link shows: the example run of the landing page under the words of one part of the site. */
export function socialCard(site: string, brand: { mark: string; word: string }, card: Card, said: Messages): { ground: string; texts: CardText[] } {
  const color = darkTokens(site);
  const rect = (x: number, y: number, wide: number, high: number, fill: string) => `<rect x="${x}" y="${+y.toFixed(2)}" width="${+wide.toFixed(1)}" height="${high}" fill="${fill}"/>`;
  const bar = (index: number, { kind, from, to }: Part) => {
    const wide = Math.max(at(to) - at(from), kind === 'bad' ? 6 : 1);
    const high = kind === 'wait' ? 3 : thick;
    return rect(at(to) - wide, row(index) - high / 2, wide, high, color[`bar-${kind}`]!);
  };
  const minutes = Array.from({ length: Math.floor(wall / 300) + 1 }, (_, index) => index * 5);
  const y = row(jobs.indexOf(slowJob)) - thick;
  const ground = [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}"><rect width="${width}" height="${height}" fill="${color.canvas}"/>`,
    rect(at(0), bottom + 4, width - edge - at(0), 1, color['line-strong']!),
    ...minutes.map((minute) => rect(at(minute * 60), bottom + 4, 1, 7, color['line-strong']!)),
    ...jobs.flatMap((job, index) => partsOf(job).map((part) => bar(index, part))),
    `<path d="M${at(aloneFrom)} ${y}v-6H${at(slowJob.end)}v6" fill="none" stroke="${color['bar-work']}" stroke-width="1.5"/>`,
    `<g transform="translate(${edge} 56) scale(1.75)"><path fill="${color.brand}" d="${brand.mark}"/></g><g transform="translate(${edge + 38} 56.5) scale(.0835)"><path fill="${color.fg}" d="${brand.word}"/></g></svg>`,
  ].join('');
  const { size, letters } = headlines.find((one) => lines(card.title, one.letters).length < 4) ?? headlines.at(-1)!;
  const title = lines(card.title, letters);
  const description = lines(card.description, 32);
  const alone = lines(said.meta.alone(clock(aloneFor)), 40);
  const [left, right] = [beside - edge - 24, width - edge - beside];
  const plain = (words: string) => words.replaceAll('\u00a0', ' ');
  const texts: CardText[] = [
    { font: 'body', size: 20, fill: color.muted!, x: beside, y: 78, room: right, words: card.corner },
    ...title.map((words, index) => ({ font: 'title' as const, size, fill: color.fg!, x: edge - 3, y: 296 - (title.length - 1 - index) * (size - 1), room: left, words })),
    ...description.map((words, index) => ({ font: 'body' as const, size: 24, fill: color['fg-soft']!, x: beside, y: 294 - (description.length - 1 - index) * 34, room: right, words })),
    { font: 'title', size: 54, fill: color.fg!, x: beside - 2, y: 396, room: right, words: plain(clock(wall)) },
    ...alone.map((words, index) => ({ font: 'body' as const, size: 22, fill: color.muted!, x: beside, y: 434 + index * 30, room: right, words: plain(words) })),
    ...jobs.map((job, index) => ({ font: 'body' as const, size: 15, fill: color['fg-soft']!, x: edge, y: row(index) + 5, room: names - 4, words: said.run.jobs[job.id] })),
    ...minutes.map((minute) => ({ font: 'body' as const, size: 15, fill: color.muted!, x: at(minute * 60), y: bottom + 28, room: edge, words: `${minute}m` })),
  ];
  return { ground, texts };
}
