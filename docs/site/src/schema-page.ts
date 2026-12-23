type Schema = {
  type?: string | string[];
  enum?: unknown[];
  default?: unknown;
  description?: string;
  pattern?: string;
  minimum?: number;
  maximum?: number;
  exclusiveMinimum?: number;
  exclusiveMaximum?: number;
  minLength?: number;
  maxLength?: number;
  minItems?: number;
  maxItems?: number;
  minProperties?: number;
  uniqueItems?: boolean;
  required?: string[];
  properties?: Record<string, Schema>;
  items?: Schema;
  anyOf?: Schema[];
  oneOf?: Schema[];
  $ref?: string;
  $defs?: Record<string, Schema>;
  title?: string;
};

type Root = Schema & { $id?: string };

type Row = { path: string; type: string; required: boolean; default: string; limits: string; description: string; names: unknown[] };

const few = 24;
const cell = (value: string) => value.replace(/\|/g, '\\|').replace(/\n+/g, ' ').trim();
const code = (value: string) => `\`${value.replace(/`/g, "'")}\``;

function resolve(schema: Schema, root: Root): Schema {
  if (!schema.$ref) return schema;
  const name = schema.$ref.replace('#/$defs/', '');
  const target = root.$defs?.[name];
  if (!target) throw new Error(`schema: unresolved ${schema.$ref}`);
  return { ...target, ...schema, $ref: undefined };
}

const choices = (schema: Schema, root: Root) => (schema.type ? [] : (schema.anyOf ?? schema.oneOf ?? [])).map((choice) => resolve(choice, root));
const either = (kinds: string[]) => [kinds.slice(0, -1).join(', '), kinds.at(-1)].filter(Boolean).join(' or ');
const names = (values: unknown[]) => values.map((value) => code(String(value))).join(', ');

function typeOf(schema: Schema, root: Root): string {
  if (schema.enum) return 'enum';
  const each = choices(schema, root);
  if (each.length) {
    const kinds = [...new Set(each.map((choice) => typeOf(choice, root)))];
    const one = either(kinds.filter((kind) => !kind.startsWith('array of ')));
    return kinds.includes(`array of ${one}`) ? `${one}, or an array of them` : either(kinds);
  }
  const type = Array.isArray(schema.type) ? either(schema.type) : (schema.type ?? 'any');
  return type === 'array' && schema.items ? `array of ${typeOf(resolve(schema.items, root), root)}` : type;
}

const listOf = (schema: Schema, root: Root): unknown[] => [schema, ...choices(schema, root)].find((choice) => (choice.enum?.length ?? 0) > few)?.enum ?? [];

function limits(schema: Schema, root: Root): string {
  const each = choices(schema, root);
  if (each.length) return [...new Set(each.map((choice) => limits(choice, root)).filter(Boolean))].join(' or ');
  const parts: string[] = [];
  if (schema.enum) parts.push(schema.enum.length > few ? `one of the ${schema.enum.length} names below` : names(schema.enum));
  if (schema.minimum !== undefined) parts.push(`>= ${schema.minimum}`);
  if (schema.exclusiveMinimum !== undefined) parts.push(`> ${schema.exclusiveMinimum}`);
  if (schema.maximum !== undefined) parts.push(`<= ${schema.maximum}`);
  if (schema.exclusiveMaximum !== undefined) parts.push(`< ${schema.exclusiveMaximum}`);
  if (schema.minLength !== undefined) parts.push(`length >= ${schema.minLength}`);
  if (schema.maxLength !== undefined) parts.push(`length <= ${schema.maxLength}`);
  if (schema.minItems !== undefined) parts.push(`items >= ${schema.minItems}`);
  if (schema.maxItems !== undefined) parts.push(`items <= ${schema.maxItems}`);
  if (schema.uniqueItems) parts.push('unique items');
  if (schema.pattern) parts.push(`pattern ${code(schema.pattern)}`);
  return parts.join('; ');
}

function walk(path: string, raw: Schema, root: Root, required: boolean, rows: Row[], open: Record<string, string> = {}): void {
  const schema = resolve(raw, root);
  const list = schema.items !== undefined;
  const ref = list ? schema.items!.$ref : raw.$ref;
  const inner = list ? resolve(schema.items!, root) : schema;
  const at = list ? `${path}[]` : path;
  const same = ref && open[ref];
  if (path) {
    rows.push({
      path,
      type: typeOf(schema, root),
      required,
      default: schema.default === undefined ? '' : code(JSON.stringify(schema.default)),
      limits: limits(schema, root),
      description: [schema.description, same && `${list ? 'Each item' : 'It'} has the fields of ${code(same)}.`].filter(Boolean).join(' '),
      names: listOf(schema, root),
    });
  }
  if (same) return;
  for (const [name, child] of Object.entries(inner.properties ?? {})) {
    walk(at ? `${at}.${name}` : name, child, root, inner.required?.includes(name) ?? false, rows, ref ? { ...open, [ref]: at } : open);
  }
}

/** Renders a JSON Schema as a reference page: one row per field with type, default, limits and meaning. The first sentence says which file it describes. */
export function schemaPage(root: Root, file: string): { title: string; description: string; text: string } {
  const rows: Row[] = [];
  walk('', root, root, false, rows);
  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const top = row.path.split(/[.[]/)[0]!;
    groups.set(top, [...(groups.get(top) ?? []), row]);
  }
  const lines: string[] = [
    `${file} The schema follows JSON Schema draft 2020-12, and unknown keys are rejected at every level.`,
    '',
    'A path with `[]` is a field of each item of the list before it.',
    '',
  ];
  for (const [top, group] of groups) {
    lines.push(`## ${top}`, '');
    lines.push('| Path | Type | Default | Allowed values | Meaning |', '| --- | --- | --- | --- | --- |');
    for (const row of group) lines.push(`| ${code(row.path)} | ${cell(row.type)}${row.required ? ', required' : ''} | ${row.default || '-'} | ${cell(row.limits) || '-'} | ${cell(row.description) || '-'} |`);
    lines.push('');
    for (const row of group.filter((each) => each.names.length)) lines.push(`The names for ${code(row.path)}: ${names(row.names)}.`, '');
  }
  if (root.$defs) {
    lines.push('## Shared definitions', '');
    for (const [name, def] of Object.entries(root.$defs)) lines.push(`- ${code(name)}: ${[typeOf(def, root), limits(def, root), def.description ?? ''].filter(Boolean).join('; ')}`);
    lines.push('');
  }
  return {
    title: 'Configuration schema',
    description: 'Every key of mitoshi.yaml with its type, default, allowed values and meaning, generated from the published JSON Schema.',
    text: lines.join('\n'),
  };
}
