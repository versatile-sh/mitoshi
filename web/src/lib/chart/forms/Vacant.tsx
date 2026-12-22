/** What a chart says in place of its marks when nothing was measured, so an empty plot never looks like a broken one. */
export const Vacant = ({ when, children }: { when: boolean; children: string }) =>
  when ? (
    <p className="ch-none">
      <span>{children}</span>
    </p>
  ) : null
