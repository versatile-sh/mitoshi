/** A quiet line about the language or the age of the text that follows. */
export function AsWritten({ children, lang }: { children: React.ReactNode; lang?: string }) {
  return (
    <p className="as-written" lang={lang}>
      {children}
    </p>
  );
}

/** Text with `code` spans: each backtick pair becomes an inline code element. */
export function Inline({ text }: { text: string }) {
  return (
    <>
      {text.split('`').map((part, i) =>
        i % 2 ? (
          <code key={i} className="inline-code">
            {part}
          </code>
        ) : (
          part
        ),
      )}
    </>
  );
}
