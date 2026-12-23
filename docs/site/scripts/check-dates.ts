import { join } from 'node:path';
import { committedDates, gitDate, hasHistory, newerOriginal } from '../src/lastmod';
import { documents } from '../src/translations';

const repo = join(import.meta.dir, '../../..');
if (!hasHistory(repo)) {
  console.log('check-dates: skipped, no full git history');
  process.exit(0);
}
const recorded = committedDates();
const stale = documents().filter((source) => {
  const date = gitDate(repo, source);
  return date !== undefined && recorded[source] !== date;
});
if (stale.length) {
  console.error(`check-dates: content-dates.json is stale for ${stale.length} sources, run "bun run dates":\n${stale.map((s) => `  ${s}`).join('\n')}`);
  process.exit(1);
}
console.log(`check-dates: ${documents().length} sources match git`);
const older = documents().filter((source) => newerOriginal((path) => recorded[path], source));
if (older.length) console.log(`check-dates: the English page of ${older.length} translations changed later, and each of them says so:\n${older.map((source) => `  ${source}`).join('\n')}`);
