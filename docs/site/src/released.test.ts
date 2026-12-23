import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { released } from './site';

const pages = ['guide/02-quick-start-local.md', 'guide/16-releases.md', 'guide/24-faq.md', 'pt-br/guide/02-quick-start-local.md', 'pt-br/guide/24-faq.md'];
const saysThereIsNone = (page: string) => /no (published )?release|until the first release|não há versão publicada/i.test(readFileSync(join(import.meta.dir, '../..', page), 'utf8'));

describe('the pages that speak about releases', () => {
  it('say that there is none exactly as long as the switch says so', () => {
    expect(pages.filter((page) => saysThereIsNone(page) === released)).toEqual([]);
  });
});
