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
  $ref?: string;
  $defs?: Record<string, Schema>;
  title?: string;
};

type Root = Schema & { $id?: string };

type Row = { path: string; type: string; required: boolean; default: string; limits: string; description: string };

const cell = (value: string) => value.replace(/\|/g, '\\|').replace(/\n+/g, ' ').trim();
const code = (value: string) => `\`${value.replace(/`/g, "'")}\``;

function resolve(schema: Schema, root: Root): Schema {
  if (!schema.$ref) return schema;
  const name = schema.$ref.replace('#/$defs/', '');
  const target = root.$defs?.[name];
  if (!target) throw new Error(`schema: unresolved ${schema.$ref}`);
  return { ...target, ...schema, $ref: undefined };
}

function typeOf(schema: Schema): string {
  if (schema.enum) return 'enum';
  const type = Array.isArray(schema.type) ? schema.type.join(' or ') : (schema.type ?? 'any');
  if (type === 'array' && schema.items) {
    const item = typeOf(schema.items);
    return `array of ${item}`;
  }
  return type;
}

function limits(schema: Schema): string {
  const parts: string[] = [];
  if (schema.enum) parts.push(schema.enum.map((value) => code(String(value))).join(', '));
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

function walk(path: string, raw: Schema, root: Root, required: boolean, rows: Row[]): void {
  const schema = resolve(raw, root);
  if (path) {
    rows.push({
      path,
      type: typeOf(schema),
      required,
      default: schema.default === undefined ? '' : code(JSON.stringify(schema.default)),
      limits: limits(schema),
      description: schema.description ?? '',
    });
  }
  const children = schema.properties;
  if (children) {
    for (const [name, child] of Object.entries(children)) walk(path ? `${path}.${name}` : name, child, root, schema.required?.includes(name) ?? false, rows);
  }
  const item = schema.items ? resolve(schema.items, root) : undefined;
  if (item?.properties) {
    for (const [name, child] of Object.entries(item.properties)) walk(`${path}[].${name}`, child, root, item.required?.includes(name) ?? false, rows);
  }
}

/** Renders the configuration schema as a reference page: one row per field with type, default, limits and meaning. */
export function schemaPage(root: Root): { title: string; description: string; text: string } {
  const rows: Row[] = [];
  walk('', root, root, false, rows);
  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const top = row.path.split(/[.[]/)[0]!;
    groups.set(top, [...(groups.get(top) ?? []), row]);
  }
  const lines: string[] = [
    'The file is `mitoshi.yaml` or `mitoshi.json` at the repository root, or the file given to `--config`. The schema follows JSON Schema draft 2020-12, and unknown keys are rejected at every level.',
    '',
    'A path with `[]` is a field of each item of the list before it.',
    '',
  ];
  for (const [top, group] of groups) {
    lines.push(`## ${top}`, '');
    lines.push('| Path | Type | Required | Default | Allowed values | Meaning |', '| --- | --- | --- | --- | --- | --- |');
    for (const row of group) lines.push(`| ${code(row.path)} | ${cell(row.type)} | ${row.required ? 'yes' : 'no'} | ${row.default || '-'} | ${cell(row.limits) || '-'} | ${cell(row.description) || '-'} |`);
    lines.push('');
  }
  if (root.$defs) {
    lines.push('## Shared definitions', '');
    for (const [name, def] of Object.entries(root.$defs)) lines.push(`- ${code(name)}: ${[typeOf(def), limits(def), def.description ?? ''].filter(Boolean).join('; ')}`);
    lines.push('');
  }
  return {
    title: 'Configuration schema',
    description: 'Every key of mitoshi.yaml with its type, default, allowed values and meaning, generated from the published JSON Schema.',
    text: lines.join('\n'),
  };
}
