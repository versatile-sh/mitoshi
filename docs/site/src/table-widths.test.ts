import { describe, expect, it } from 'bun:test';
import { columnsOf, panes, tableWidths } from './table-widths';

const text = (value: string) => ({ type: 'text', value });
const element = (tagName: string, ...children: object[]) => ({ type: 'element', tagName, properties: {}, children });
const row = (cell: 'th' | 'td', ...cells: object[]) => element('tr', ...cells.map((content) => element(cell, content)));
const table = (head: object, ...body: object[]) => element('table', element('thead', head), element('tbody', ...body)) as Parameters<typeof columnsOf>[0];

const prose = 'Reads every completed run in full for its findings and sends each event once per sink and run attempt';

type Column = ReturnType<typeof columnsOf>[number];

const widthsAt = (columns: Column[], pane: number) => {
  const sum = columns.reduce((all, column) => all + column.least, 0);
  return columns.map(({ least, grow }) => least + grow * (pane - sum));
};

describe('columnsOf', () => {
  it('keeps the names of a column whole and gives the rest to the text beside them', () => {
    const names = ['alerts.slack', 'exports.enabled', 'retention.days'];
    const [first, second] = widthsAt(columnsOf(table(row('th', text('Key'), text('Meaning')), ...names.map((name) => row('td', element('code', text(name)), text(prose))))), panes.narrow);
    expect(first!).toBeGreaterThanOrEqual('exports.enabled'.length);
    expect(second!).toBeGreaterThan(first! * 2);
  });

  it('gives what no column wants to the last one', () => {
    const columns = columnsOf(table(row('th', text('Kind'), text('Days kept')), row('td', text('Runs of a branch'), text('365'))));
    expect(widthsAt(columns, panes.narrow)[0]!).toBeLessThanOrEqual('Runs of a branch'.length + 4);
    expect(columns.map((column) => column.grow)).toEqual([0, 1]);
  });

  it('divides one long name when it would make every other row higher', () => {
    const short = ['go', 'vtc', 'jest', 'tap', 'junit'].map((name) => row('td', element('code', text(name)), element('code', text('auto')), text(prose)));
    const long = row('td', element('code', text('suffix')), element('code', text('<job>-<attempt>-<runner name>')), text('The end of the name'));
    const [, second] = widthsAt(columnsOf(table(row('th', text('Input'), text('Default'), text('Meaning')), ...short, long)), panes.narrow);
    expect(second!).toBeLessThan('<job>-<attempt>-<runner name>'.length);
  });

  it('gives a word with wide letters the room that it takes in the text font', () => {
    const cells = ['Control', 'Place', 'Test', 'State', 'Risk'].map(text);
    const columns = columnsOf(table(row('th', ...cells), row('td', text(prose), text(prose), text(prose), text('Implementado'), text(prose))));
    const [implementado, gap] = [(6.97 * 14) / 8, 2];
    expect(widthsAt(columns, panes.narrow)[3]!).toBeGreaterThanOrEqual(implementado + gap);
  });

  it('gives each column at least as much where the pane is wide, and fills it', () => {
    const command = 'cargo test -- -Z unstable-options --format json | tee test.jsonl';
    const columns = columnsOf(
      table(row('th', text('Stack'), text('Command'), text('Meaning')), row('td', text('Rust'), element('code', text(command)), text(prose)), row('td', text('Go'), element('code', text('go test -json')), text('One line'))),
    );
    const [near, wide] = [widthsAt(columns, panes.narrow), widthsAt(columns, panes.wide)];
    expect(columns.reduce((sum, column) => sum + column.least, 0)).toBe(panes.narrow);
    expect(wide.every((width, index) => width >= near[index]!)).toBe(true);
    expect(wide.reduce((sum, width) => sum + width, 0)).toBeCloseTo(panes.wide, 0);
  });
});

describe('tableWidths', () => {
  it('carries the names of the columns for the phone, where each value stands beside its name', () => {
    const page = element('root', table(row('th', text('Input'), text('Default'), text('Meaning "of" it')), row('td', text('a'), text('b'), text('c')))) as Parameters<ReturnType<typeof tableWidths>>[0];
    tableWidths()(page);
    expect(page.children![0]!.properties).toMatchObject({ dataRows: '', style: expect.stringContaining('--name-2:"Default";--name-3:"Meaning of it"') });
  });

  it('declares the columns before the first row', () => {
    const page = element('root', table(row('th', text('Kind'), text('Days')), row('td', text('Runs'), text('365')))) as Parameters<ReturnType<typeof tableWidths>>[0];
    tableWidths()(page);
    const found = page.children![0]!;
    expect(found.children![0]!.tagName).toBe('colgroup');
    expect(found.children![0]!.children).toHaveLength(2);
    expect(String(found.properties!.style)).toStartWith('--sum:');
  });
});
