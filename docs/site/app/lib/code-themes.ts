type Palette = { name: string; type: 'light' | 'dark'; fg: string; soft: string; quiet: string; command: string };

const theme = ({ name, type, fg, soft, quiet, command }: Palette) => ({
  name,
  type,
  colors: { 'editor.background': 'transparent', 'editor.foreground': fg },
  tokenColors: [
    { scope: ['comment', 'punctuation', 'meta.brace', 'keyword.operator'], settings: { foreground: quiet } },
    { scope: ['string', 'constant', 'markup.inline.raw', 'variable.parameter', 'variable.other.normal.shell'], settings: { foreground: soft } },
    { scope: ['support.type.property-name', 'entity.name.tag', 'meta.object-literal.key', 'keyword', 'storage', 'entity.name.type'], settings: { foreground: fg } },
    { scope: ['entity.name.function', 'entity.name.command', 'support.function'], settings: { foreground: command } },
  ],
});

/** The code themes of the site: greys of the page, with the accent only on what is run or called. */
export const codeThemes = {
  light: theme({ name: 'mitoshi-light', type: 'light', fg: '#151517', soft: '#4b4c54', quiet: '#62636b', command: '#6234ce' }),
  dark: theme({ name: 'mitoshi-dark', type: 'dark', fg: '#f0f0f2', soft: '#b6b7bf', quiet: '#95969d', command: '#baa1ff' }),
};
