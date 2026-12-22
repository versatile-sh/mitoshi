import { wall } from '../../src/run';

const marks = Array.from({ length: Math.floor(wall / 300) + 1 }, (_, i) => i * 5);

/** The labels of the five minute lines that run through the page. */
export function Minutes() {
  return marks.map((minute) => (
    <span key={minute} aria-hidden="true" style={{ left: `${+((minute * 60 * 100) / wall).toFixed(2)}%` }}>
      {minute}m
    </span>
  ));
}
