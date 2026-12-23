const held = [
  /\bshards?\b/i,
  /\bsamplers?\b/i,
  /\bmatri(x|ces|z|zes)\b/i,
  /\bgates?\b/i,
  /portab/i,
  /\bpercenti(les?|l|s)\b/i,
  /\bp(50|75|90|95|99)\b/i,
  /\bdetector(s|es)?\b/i,
  /\bfindings?\b/i,
  /\battempts?\b/i,
  /\btelemetr(y|ia)\b/i,
  /critical path/i,
  /caminho crítico/i,
  /\bvtc\b/i,
];

/** The words of the trade in a text, English or Portuguese, that the landing page must not use; it says what the thing does instead. */
export const tradeWords = (text: string): string[] => held.flatMap((word) => text.match(word)?.[0] ?? []);
