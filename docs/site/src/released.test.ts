import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { installCommand, released } from './site';

const pages = ['guide/02-quick-start-local.md', 'guide/16-releases.md', 'guide/24-faq.md', 'pt-br/guide/02-quick-start-local.md', 'pt-br/guide/24-faq.md'];
const textOf = (page: string) => readFileSync(join(import.meta.dir, '../..', page), 'utf8');
const saysThereIsNone = (page: string) => /no (published )?release|until the first release|não há versão publicada/i.test(textOf(page));

describe('the pages that speak about releases', () => {
  it('say that there is none exactly as long as the switch says so', () => {
    expect(pages.filter((page) => saysThereIsNone(page) === released)).toEqual([]);
  });

  it('install Mitoshi with the command of the first page', () => {
    expect(pages.filter((page) => /install \| sh/.test(textOf(page)) && !textOf(page).includes(`\n${installCommand}\n`))).toEqual([]);
  });
});
