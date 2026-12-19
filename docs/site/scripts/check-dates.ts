import { join } from 'node:path';
import { committedDates, docSources, gitDate, hasHistory } from '../src/lastmod';

const repo = join(import.meta.dir, '../../..');
if (!hasHistory(repo)) {
  console.log('check-dates: skipped, no full git history');
  process.exit(0);
}
const recorded = committedDates();
const stale = docSources().filter((source) => {
  const date = gitDate(repo, source);
  return date !== undefined && recorded[source] !== date;
});
if (stale.length) {
  console.error(`check-dates: content-dates.json is stale for ${stale.length} sources, run "bun run dates":\n${stale.map((s) => `  ${s}`).join('\n')}`);
  process.exit(1);
}
console.log(`check-dates: ${docSources().length} sources match git`);
