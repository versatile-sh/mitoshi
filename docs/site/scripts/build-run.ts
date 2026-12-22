import { join } from 'node:path';

type Stamped = { name: string; started_at?: string; completed_at?: string; conclusion?: string };
type Fixture = { created_at: string; jobs: (Stamped & { created_at: string; steps: Stamped[] })[] };

const root = join(import.meta.dir, '../../..');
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

const out = join(import.meta.dir, '../src/run.json');
const rows = jobs.map((job) => `    ${JSON.stringify(job)}`).join(',\n');
await Bun.write(out, `{\n  "names": ${JSON.stringify(names)},\n  "jobs": [\n${rows}\n  ]\n}\n`);
console.log(`${jobs.length} jobs, ${names.length} step names -> ${out}`);
