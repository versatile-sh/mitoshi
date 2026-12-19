import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { datesFile, docSources, gitDate, hasHistory } from '../src/lastmod';

const repo = join(import.meta.dir, '../../..');
if (!hasHistory(repo)) throw new Error('dates: needs the full git history');
const dates: Record<string, string> = {};
for (const source of docSources()) {
  const date = gitDate(repo, source);
  if (date) dates[source] = date;
}
writeFileSync(datesFile, `${JSON.stringify(dates, null, 2)}\n`);
console.log(`dates: ${Object.keys(dates).length} sources in content-dates.json`);
