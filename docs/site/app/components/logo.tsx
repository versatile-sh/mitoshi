import markSvg from '../../../assets/brand/mark.svg?raw';
import wordSvg from '../../../assets/brand/wordmark.svg?raw';

const pathOf = (svg: string): string[] => [...svg.matchAll(/<path[^>]*\sd="([^"]+)"/g)].map((m) => m[1]!);
const boxOf = (svg: string): string => /viewBox="([^"]+)"/.exec(svg)![1]!;

const markPaths = pathOf(markSvg);
const markBox = boxOf(markSvg);
const wordPaths = pathOf(wordSvg);
const wordBox = boxOf(wordSvg);

/** The three-bar mark of the brand kit, drawn in the current text colour. */
function Mark({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox={markBox} aria-hidden="true" fill="currentColor">
      {markPaths.map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}

/** The wordmark of the brand kit, drawn in the current text colour. */
function Wordmark({ className }: { className?: string }) {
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
