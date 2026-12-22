/** One figure of a tool result with its name; the views set several side by side. */
export const Fact = ({ label, value }: { label: string; value: string }) => (
  <div className="genui-fact">
    <dt className="muted">{label}</dt>
    <dd className="mono">{value}</dd>
  </div>
)
