import { Cpu } from '@/components/marks';

const steps = [
  ['Checkout', '12%', '0.3 GB', '15 17 8 16 16 14 17 12 15 17 16 17', '18 17 17 17 16 17 17 16 16 16 16 16'],
  ['Install packages', '47%', '1.1 GB', '17 15 9 12 5 13 12 7 8 14 8 12', '17 17 16 16 16 14 14 13 13 13 12 12'],
  ['Compile', '96%', '2.6 GB', '16 8 3 7 2 5 2 7 2 3 5 15', '15 14 13 12 11 10 11 10 8 8 7 7'],
  ['Run tests', '74%', '3.2 GB', '14 7 11 9 4 6 11 4 6 9 4 6', '14 12 13 10 11 8 8 6 5 4 5 3'],
] as const;

function Spark({ values }: { values: string }) {
  return (
    <svg viewBox="0 0 88 20" aria-hidden="true">
      <polyline
        points={values
          .split(' ')
          .map((y, i) => `${i * 8},${y}`)
          .join(' ')}
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/** Resource peaks alongside their traces for the selected job. */
export function Resources() {
  return (
    <figure className="resources panel">
      <figcaption>
        <Cpu /> Unit tests <span>ubuntu-latest</span>
      </figcaption>
      <table>
        <thead>
          <tr>
            <th>Step</th>
            <th>Peak CPU</th>
            <th>Peak RAM</th>
          </tr>
        </thead>
        <tbody>
          {steps.map(([name, cpu, ram, cpuLine, ramLine]) => (
            <tr key={name}>
              <th scope="row">{name}</th>
              <td>
                <Spark values={cpuLine} />
                {cpu}
              </td>
              <td>
                <Spark values={ramLine} />
                {ram}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
