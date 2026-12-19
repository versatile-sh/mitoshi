type Palette = {
  name: string;
  type: 'light' | 'dark';
  fg: string;
  quiet: string;
  keyword: string;
  fn: string;
  string: string;
  number: string;
  property: string;
  type_: string;
};

const theme = (p: Palette) => ({
  name: p.name,
  type: p.type,
  colors: { 'editor.background': 'transparent', 'editor.foreground': p.fg },
  tokenColors: [
    { scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: p.quiet, fontStyle: 'italic' } },
    { scope: ['keyword', 'storage', 'keyword.control', 'keyword.operator.new', 'constant.language'], settings: { foreground: p.keyword } },
    { scope: ['entity.name.function', 'support.function', 'meta.function-call', 'entity.name.command', 'support.function.builtin.shell'], settings: { foreground: p.fn } },
    { scope: ['string', 'string.quoted', 'string.unquoted.plain', 'markup.inline.raw'], settings: { foreground: p.string } },
    { scope: ['constant.numeric', 'constant.character', 'constant.other', 'variable.other.constant'], settings: { foreground: p.number } },
    { scope: ['support.type.property-name', 'entity.name.tag', 'entity.name.tag.yaml', 'variable.other.object.property', 'meta.object-literal.key'], settings: { foreground: p.property } },
    { scope: ['entity.name.type', 'support.type', 'storage.type', 'entity.other.attribute-name'], settings: { foreground: p.type_ } },
    { scope: ['variable.parameter', 'variable.other.normal.shell', 'punctuation.definition.variable.shell'], settings: { foreground: p.number } },
    { scope: ['punctuation', 'meta.brace', 'keyword.operator'], settings: { foreground: p.quiet } },
  ],
});

/** The code highlighting themes of the site, drawn from the site palette and AA on the code surfaces of each theme. */
export const codeThemes = {
  light: theme({
    name: 'mitoshi-light',
    type: 'light',
    fg: '#0e1116',
    quiet: '#525a6c',
    keyword: '#6234ce',
    fn: '#1264ba',
    string: '#08795b',
    number: '#865000',
    property: '#913183',
    type_: '#0b6f6b',
  }),
  dark: theme({
    name: 'mitoshi-dark',
    type: 'dark',
    fg: '#f5f5f2',
    quiet: '#adb5c5',
    keyword: '#baa1ff',
    fn: '#6eb9ff',
    string: '#49dfb0',
    number: '#ffc569',
    property: '#e9a0d4',
    type_: '#6fd6d0',
  }),
};
