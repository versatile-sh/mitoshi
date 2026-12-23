import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { datesFile, gitDate, hasHistory } from '../src/lastmod';
import { documents } from '../src/translations';

const repo = join(import.meta.dir, '../../..');
if (!hasHistory(repo)) throw new Error('dates: needs the full git history');
const dates: Record<string, string> = {};
for (const source of documents()) {
  const date = gitDate(repo, source);
  if (date) dates[source] = date;
}
writeFileSync(datesFile, `${JSON.stringify(dates, null, 2)}\n`);
console.log(`dates: ${Object.keys(dates).length} sources in content-dates.json`);
