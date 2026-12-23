import { percent } from '@/components/run-rows';
import { wall } from '../../src/run';

const marks = Array.from({ length: Math.floor(wall / 300) + 1 }, (_, i) => i * 5);

/** The minutes under a drawing of the run, one mark every five. */
export function Minutes() {
  return marks.map((minute) => (
    <span key={minute} aria-hidden="true" style={{ left: percent(minute * 60) }}>
      {minute}m
    </span>
  ));
}
