const ink = '#0e1116';
const muted = '#5a6270';

const monochrome = (foreground: string, quiet: string) => ({
  name: foreground === ink ? 'mitoshi-light' : 'mitoshi-dark',
  type: foreground === ink ? ('light' as const) : ('dark' as const),
  colors: { 'editor.background': 'transparent', 'editor.foreground': foreground },
  tokenColors: [
    { scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: quiet, fontStyle: 'italic' } },
    { scope: ['keyword', 'storage', 'entity.name.tag', 'support.type.property-name', 'entity.name.function'], settings: { foreground, fontStyle: 'bold' } },
    { scope: ['punctuation', 'meta.brace'], settings: { foreground: quiet } },
  ],
});

export const codeThemes = { light: monochrome(ink, muted), dark: monochrome('#f4f5f6', '#8a919c') };
