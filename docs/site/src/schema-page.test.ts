import { describe, expect, it } from 'bun:test';
import { schemaPage } from './schema-page';

const many = Array.from({ length: 30 }, (_, index) => `name-${index}`);
const page = (properties: object, $defs = {}) => schemaPage({ type: 'object', properties, $defs } as Parameters<typeof schemaPage>[0], 'A file.').text;

describe('the page of a schema', () => {
  it('ends where a part holds more of its own kind, and says so', () => {
    const text = page({ panels: { type: 'array', items: { $ref: '#/$defs/panel' } } }, { panel: { type: 'object', properties: { id: { type: 'string' }, stack: { type: 'array', items: { $ref: '#/$defs/panel' } } } } });
    expect(text).toContain('| `panels` | array of object |');
    expect(text).toContain('| `panels[].id` | string |');
    expect(text).toContain('| `panels[].stack` | array of object | - | - | Each item has the fields of `panels[]`. |');
    expect(text).not.toContain('stack[]');
  });

  it('names every kind of value that a key takes, and its limits', () => {
    const text = page({
      when: { oneOf: [{ enum: ['red', 'green'] }, { type: 'array', items: { type: 'string' } }] },
      words: { oneOf: [{ type: 'string' }, { type: 'number' }, { type: 'array', items: { type: ['string', 'number'] } }] },
    });
    expect(text).toContain('| `when` | enum or array of string | - | `red`, `green` | - |');
    expect(text).toContain('| `words` | string or number, or an array of them | - | - | - |');
  });

  it('puts a long list of names below the table', () => {
    const text = page({ type: { anyOf: [{ enum: many }, { type: 'string', pattern: '^x:' }] } });
    expect(text).toContain('| one of the 30 names below or pattern `^x:` |');
    expect(text).toContain(`The names for \`type\`: ${many.map((name) => `\`${name}\``).join(', ')}.`);
  });
});
