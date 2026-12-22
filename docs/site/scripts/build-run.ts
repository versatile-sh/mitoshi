import { join } from 'node:path';

type Stamped = { name: string; started_at?: string; completed_at?: string; conclusion?: string };
type Fixture = { created_at: string; jobs: (Stamped & { id: number; created_at: string; steps: Stamped[] })[] };
type Reading = { t: string; cpu_pct: number; mem_used: number; mem_total: number };

const root = join(import.meta.dir, '../../..');
const demo = join(root, 'web/public/demo');
const fixture: Fixture = await Bun.file(join(root, 'internal/model/testdata/vtc-675-attempt1.run.json')).json();
const zero = Date.parse(fixture.created_at);
const at = (stamp: string) => Math.round((Date.parse(stamp) - zero) / 1000);
const short = (name: string) => (/@[0-9a-f]{40}|Run \.\/action\//.test(name) ? name.replace('Run ', '').replace(/@[0-9a-f]{40}.*$/, '') : name);

const names: string[] = [];
const index = (name: string) => {
  const known = names.indexOf(name);
  return known < 0 ? names.push(name) - 1 : known;
};

const jobs = fixture.jobs
  .map((job) => ({ job, queued: at(job.created_at), start: at(job.started_at!), end: at(job.completed_at!) }))
  .sort((a, b) => a.start - b.start || a.end - b.end)
  .map(({ job, queued, start, end }) => [
    job.name,
    queued,
    start,
    end,
    job.conclusion,
    job.steps
      .filter((step) => step.started_at && step.completed_at && step.conclusion !== 'skipped')
      .map((step) => ({ name: short(step.name), from: at(step.started_at!), to: at(step.completed_at!) }))
      .filter((step) => step.to > step.from)
      .map((step) => [index(step.name), step.from, step.to]),
  ]);

const slowest = fixture.jobs.reduce((a, b) => (at(b.completed_at!) - at(b.started_at!) > at(a.completed_at!) - at(a.started_at!) ? b : a));
const samples: Reading[] = await Bun.file(join(demo, `samples/${slowest.id}.json`)).json();
const readings = samples
  .filter((_, i) => i % 2 === 0)
  .map((sample, i) => {
    const pair = [sample, samples[i * 2 + 1] ?? sample];
    const mean = (of: (reading: Reading) => number) => Math.round((of(pair[0]!) + of(pair[1]!)) / 2);
    return [at(sample.t), mean((r) => r.cpu_pct), mean((r) => (r.mem_used / r.mem_total) * 100)];
  });

const rows = (list: unknown[]) => list.map((item) => `    ${JSON.stringify(item)}`).join(',\n');
await Bun.write(join(import.meta.dir, '../src/run.json'), `{\n  "names": ${JSON.stringify(names)},\n  "jobs": [\n${rows(jobs)}\n  ]\n}\n`);
await Bun.write(join(import.meta.dir, '../src/readings.json'), `${JSON.stringify(readings)}\n`);


console.log(`${jobs.length} jobs, ${readings.length} readings`);
