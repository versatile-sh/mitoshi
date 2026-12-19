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
    quiet: '#5a6270',
    keyword: '#673cc3',
    fn: '#0b62b8',
    string: '#2f7a48',
    number: '#9a5408',
    property: '#913183',
    type_: '#0b6f6b',
  }),
  dark: theme({
    name: 'mitoshi-dark',
    type: 'dark',
    fg: '#e8eaed',
    quiet: '#8a919c',
    keyword: '#b9a2f5',
    fn: '#7cc8ff',
    string: '#8fd6a3',
    number: '#f0b35e',
    property: '#e9a0d4',
    type_: '#6fd6d0',
  }),
};
