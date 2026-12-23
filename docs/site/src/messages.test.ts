import { Glob } from 'bun';
import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { en, type Messages } from '../app/messages/en';
import { ptBr } from '../app/messages/pt-br';
import { languages, type Language } from './languages';
import { tradeWords } from './plain-words';
import { changes, clock, everyTest, jobOf, lengthOf, slowJob, slowShare, wall, type JobId, type StepId } from './run';

type Said = { at: string; text: string; needs: number };

const translations = { 'pt-br': ptBr } satisfies Record<Exclude<Language['id'], 'en'>, Messages>;

const names = new Set(['versatile.sh', 'Versatile', 'Docs', 'Blog', 'Menu', 'Lint', 'Build', 'Checklist', '5 jobs:']);

function said(value: unknown, at = ''): Said[] {
  if (typeof value === 'string') return [{ at, text: value, needs: 0 }];
  if (typeof value === 'function') return said(value(...Array(value.length).fill('5')), at).map((one) => ({ ...one, needs: value.length }));
  return Object.entries(value as object).flatMap(([key, inner]) => (key === 'id' ? [] : said(inner, at ? `${at}.${key}` : key)));
}

const timesIn = (text: string): string[] => [...(text.match(/\d+m \d+s|\d+s/g) ?? [])];
const timeOf = (job: JobId, step: StepId) => clock(lengthOf(jobOf(job).steps.find(({ id }) => id === step)!)).replace('\u00a0', ' ');

describe('the sentences of the site in English', () => {
  it('use no word that only an expert knows', () => {
    expect(said(en).length).toBeGreaterThan(100);
    expect(said(en).flatMap(({ text }) => tradeWords(text))).toEqual([]);
  });

  it('are caught when they do, in both languages', () => {
    expect(tradeWords('The sampler reads each shard.')).toEqual(['shard', 'sampler']);
    expect(tradeWords('O detector acha o caminho crítico.')).toEqual(['detector', 'caminho crítico']);
    expect(tradeWords('It works with OpenTelemetry and navigates.')).toEqual([]);
  });

  it('name the times of the example run', () => {
    const { cache, image, machine } = en.first.changes;
    const api = jobOf('api');
    expect(timesIn(cache.text)).toEqual([timeOf('browser', 'install'), timeOf('build', 'restore')]);
    expect(timesIn(image.text)).toEqual([timeOf('image', 'image')]);
    expect(timesIn(machine.text)).toEqual([clock(api.start - api.free)]);
  });

  it('name the share of the slow step as the picture of its insight does', () => {
    const says = `“One step takes ${slowShare(lengthOf(slowJob))}% of its job”`;
    for (const { system } of [en, ptBr]) expect(system.views.insights).toContain(says);
  });

  it('count as many runs of the broken test as its picture shows', () => {
    for (const { system } of [en, ptBr]) expect(system.views.tests).toContain(` ${everyTest.before + 1} `);
  });

  it('say that the first change nearly halves the run and that two save nothing', () => {
    expect(changes[0]!.saved / wall).toBeGreaterThan(0.45);
    expect(changes.filter(({ saved }) => saved === 0).length).toBe(2);
    expect(slowJob.id).toBe('browser');
  });
});

for (const { id, name } of languages.slice(1)) {
  describe(`the sentences of the site in ${name}`, () => {
    const pairs = said(translations[id as keyof typeof translations]).map((one, index) => ({ ...one, source: said(en)[index]! }));

    it('are the same ones, in the same places, with the same gaps to fill', () => {
      expect(pairs.map(({ at, needs }) => [at, needs])).toEqual(said(en).map(({ at, needs }) => [at, needs]));
    });

    it('leave none in English', () => {
      expect(pairs.filter(({ text, source }) => text === source.text && /[a-z]{2}/i.test(text.replaceAll('5', '')) && !names.has(text)).map(({ at, text }) => `${at}: ${text}`)).toEqual([]);
    });

    it('name the same times, stress as many words and write as much code', () => {
      const marks = (text: string) => [timesIn(text), text.split('*').length, text.split('`').length];
      expect(pairs.map(({ at, text }) => [at, ...marks(text)])).toEqual(pairs.map(({ at, source }) => [at, ...marks(source.text)]));
    });

    it('use no word that only an expert knows', () => {
      expect(pairs.flatMap(({ text }) => tradeWords(text))).toEqual([]);
    });
  });
}

describe('the count of the jobs in the example run', () => {
  it('agrees with its word in Portuguese', () => {
    expect([1, 7].map(ptBr.run.states.done)).toEqual(['concluído', 'concluídos']);
  });
});

describe('the components and pages of the site', () => {
  const app = join(import.meta.dir, '../app');
  const own = /^(GitHub|Mitoshi|web-shop|payments, refunds)$/;
  const inTags = />([^<>{}]*[A-Za-z]{2,}[^<>{}]*)<\//g;
  const inNames = /\s(?:aria-label|title|alt|placeholder)="([^"]*[A-Za-z]{2,}[^"]*)"/g;

  it('write no sentence of their own', () => {
    const files = [...new Glob('{components,routes}/*.tsx').scanSync(app)].filter((file) => !/^routes\/(blog|blog-post|docs)\.tsx$/.test(file));
    const found = files.flatMap((file) => {
      const code = readFileSync(join(app, file), 'utf8');
      return [...code.matchAll(inTags), ...code.matchAll(inNames)].map(([, text]) => text!.trim()).filter((text) => text && !own.test(text) && !/[;=()|&]/.test(text)).map((text) => `${file}: ${text}`);
    });
    expect(found).toEqual([]);
  });
});
