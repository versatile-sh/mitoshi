import { describe, expect, it } from 'bun:test';
import { columnsOf, tableWidths } from './table-widths';

const text = (value: string) => ({ type: 'text', value });
const element = (tagName: string, ...children: object[]) => ({ type: 'element', tagName, properties: {}, children });
const row = (cell: 'th' | 'td', ...cells: object[]) => element('tr', ...cells.map((content) => element(cell, content)));
const table = (head: object, ...body: object[]) => element('table', element('thead', head), element('tbody', ...body)) as Parameters<typeof columnsOf>[0];

const prose = 'Reads every completed run in full for its findings and sends each event once per sink and run attempt';

describe('columnsOf', () => {
  it('gives a column of code its longest name and the rest to the text beside it', () => {
    const columns = columnsOf(table(row('th', text('Key'), text('Meaning')), row('td', element('code', text('exports.prometheus.enabled')), text(prose))));
    expect(columns).toEqual([
      { least: 30, grow: 0 },
      { least: 18, grow: 1 },
    ]);
  });

  it('gives what no column wants to the last one', () => {
    const columns = columnsOf(table(row('th', text('Kind'), text('Days')), row('td', text('Runs'), text('365'))));
    expect(columns.map((column) => column.grow)).toEqual([0, 1]);
  });

  it('divides the pane between two long texts by what each one needs', () => {
    const [first, second] = columnsOf(table(row('th', text('What'), text('Why')), row('td', text(prose.slice(0, 50)), text(prose))));
    expect(first!.grow).toBeGreaterThan(0.2);
    expect(second!.grow).toBeGreaterThan(first!.grow);
    expect(first!.grow + second!.grow).toBeCloseTo(1, 2);
  });
});

describe('tableWidths', () => {
  it('declares the columns before the first row', () => {
    const page = element('root', table(row('th', text('Kind'), text('Days')), row('td', text('Runs'), text('365')))) as Parameters<ReturnType<typeof tableWidths>>[0];
    tableWidths()(page);
    const found = page.children![0]!;
    expect(found.children![0]!.tagName).toBe('colgroup');
    expect(found.children![0]!.children).toHaveLength(2);
    expect(String(found.properties!.style)).toStartWith('--sum:');
  });
});
