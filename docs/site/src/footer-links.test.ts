import { expect, it } from 'bun:test';
import { footerLinks } from '../app/lib/footer-links';

it('gives the links of one column of the footer different addresses, because the footer tells them apart by address', () => {
  const twice = Object.entries(footerLinks).filter(([, links]) => new Set(Object.values(links)).size !== Object.values(links).length);
  expect(twice.map(([column]) => column)).toEqual([]);
});
