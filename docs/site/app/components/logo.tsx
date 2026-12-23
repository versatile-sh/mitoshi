import markSvg from '../../../assets/brand/mark.svg?raw';
import wordSvg from '../../../assets/brand/wordmark.svg?raw';

const pathOf = (svg: string): string[] => [...svg.matchAll(/<path[^>]*\sd="([^"]+)"/g)].map((m) => m[1]!);
const boxOf = (svg: string): string => /viewBox="([^"]+)"/.exec(svg)![1]!;

const markPaths = pathOf(markSvg);
const markBox = boxOf(markSvg);
const wordPaths = pathOf(wordSvg);
const wordBox = boxOf(wordSvg);

/** The three-bar mark of the brand kit, drawn in the current text colour. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox={markBox} aria-hidden="true" fill="currentColor">
      {markPaths.map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}

/** The wordmark of the brand kit, drawn in the current text colour. */
export function Wordmark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox={wordBox} aria-hidden="true" fill="currentColor">
      {wordPaths.map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}

/** The mark and the wordmark side by side, the brand lockup of the header and the footer. */
export function Logo() {
  return (
    <span className="logo" role="img" aria-label="Mitoshi">
      <Mark className="logo-mark" />
      <Wordmark className="logo-word" />
    </span>
  );
}

export function GitHubMark() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
      <path d="M12 .3c-6.6 0-12 5.4-12 12 0 5.3 3.4 9.8 8.2 11.4.6.1.8-.3.8-.6 0-.3 0-1 0-2-3.3.7-4-1.6-4-1.6-.6-1.4-1.4-1.8-1.4-1.8-1.1-.7.1-.7.1-.7 1.2.1 1.9 1.2 1.9 1.2 1 1.8 2.8 1.3 3.5 1 .1-.8.4-1.3.7-1.6-2.7-.3-5.5-1.3-5.5-5.9 0-1.3.5-2.4 1.3-3.2-.2-.4-.6-1.6.1-3.2 0 0 1-.3 3.3 1.2.9-.3 2-.4 3-.4 1 0 2 .1 3 .4 2.3-1.5 3.3-1.2 3.3-1.2.6 1.6.2 2.8.1 3.2.8.8 1.2 1.9 1.2 3.2 0 4.6-2.8 5.6-5.5 5.9.5.4.9 1.1.9 2.2 0 1.6-.1 2.9-.1 3.3 0 .3.2.7.9.6 4.8-1.6 8.2-6.1 8.2-11.4 0-6.6-5.4-12-12-12z" />
    </svg>
  );
}
