/** A text with its first letter as a capital, to stand alone as a sentence. */
export const sentence = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)
