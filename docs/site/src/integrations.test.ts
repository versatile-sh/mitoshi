import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { groups } from '../app/components/works-with';
import { slowJob } from './run';

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');
const headings = { runs: 'Runs', tests: 'Tests', team: 'Alerts', numbers: 'Metrics and logs', people: 'Sign-in', agents: 'Agents' };

const marksIn = (path: string) => new Set([...read(path).matchAll(/ id="([^"]+)"/g)].map((match) => match[1]!));

function tableUnder(heading: string): string {
  const part = read('../guide/32-integrations.md').split('\n## ').find((text) => text.startsWith(`${heading}\n`));
  return part?.split('\n').filter((line) => line.startsWith('| ')).slice(1).map((line) => line.split('|')[1]).join('\n') ?? '';
}

describe('the tools of "Works with"', () => {
  it('stand in the table of the integrations page for their group', () => {
    const missing = groups.flatMap(({ id, tools }) => Object.values(tools).filter((name) => !tableUnder(headings[id]).includes(name)));
    expect(missing).toEqual([]);
  });

  it('have a mark each', () => {
    const marks = marksIn('public/marks.svg');
    expect(groups.flatMap(({ tools }) => Object.keys(tools)).filter((mark) => !marks.has(mark))).toEqual([]);
  });
});

describe('the steps of the job that the page opens', () => {
  it('have a glyph each', () => {
    const glyphs = marksIn('public/steps.svg');
    expect(slowJob.steps.map(({ id }) => id).filter((id) => !glyphs.has(id))).toEqual([]);
  });
});
