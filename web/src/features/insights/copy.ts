import { runHref } from "../../app/route";
import { approx, plural, usd } from "../../lib/format";
import type { Finding } from "../../model/types";
import { detailsOf, plainTitle } from "../run/insight";
import { costOf, fixOf, happenedOf, matterOf } from "./explain";
import { detectorNames, type Insight } from "./types";

/** Where the prompt points: `base` is the absolute address of the app page that run links hang from. */
export type CopyContext = { base: string; repo?: string; runs?: number };

type RunPointer = { repo: string; id: number; attempt: number };

type Subject = {
  repo: string;
  detector: string;
  title: string;
  severity: string;
  confidence: string;
  happened: string;
  evidence: string[];
  seen: string;
  run: RunPointer | null;
  finding: Finding | null;
  yields: string;
  cost: string;
};

const INSTRUCTION =
  "Apply the fix in this repository's workflows or code and explain the change.";

/** The address of the current page without its hash, the base of every absolute run link. */
export const pageBase = (): string =>
  `${location.origin}${location.pathname}${location.search}`;

const line = (label: string, value: string | undefined | null): string =>
  value ? `${label}: ${value}` : "";

const bullets = (items: string[]): string =>
  items.map((s) => `- ${s}`).join("\n");

const section = (head: string, body: string): string =>
  body.trim() ? `${head}\n${body.trim()}` : "";

const runLinks = (s: Subject, base: string): string[] => {
  if (!s.run) return [];
  const f = s.finding;
  const job = f?.job_id;
  const at = (extra: { job?: number; step?: number }): string =>
    `${base}${runHref(s.run as RunPointer, extra)}`;
  return [
    `Worst run: #${s.run.id} ${at({})}`,
    ...(job ? [`Job: ${at({ job })}`] : []),
    ...(job && f?.step ? [`Step ${f.step}: ${at({ job, step: f.step })}`] : []),
  ];
};

const render = (s: Subject, ctx: CopyContext): string => {
  const f = s.finding;
  const fix = f ? fixOf(f, { repo: s.repo }) : null;
  const names = detectorNames[s.detector];
  const head = `## ${s.detector}${names ? ` (${names})` : ""}: ${s.title}`;
  const facts = [
    line("Repository", s.repo || ctx.repo),
    line("Severity", s.severity),
    line("Confidence", s.confidence),
  ].filter(Boolean);
  const evidence = [...s.evidence, s.seen, ...runLinks(s, ctx.base)].filter(
    Boolean,
  );
  const matter = f ? matterOf(f) : "";
  const why = [matter, s.cost, s.yields].filter(Boolean).join(" ");
  const fixBody = [
    f?.action.text ?? "",
    fix ? `${fix.note}\n\`\`\`${fix.lang}\n${fix.code}\n\`\`\`` : "",
  ]
    .filter(Boolean)
    .join("\n\n");
  return [
    head,
    bullets(facts),
    section("What happened:", s.happened),
    section("Evidence:", bullets(evidence)),
    section("Why it matters:", why),
    section("Fix:", fixBody),
    INSTRUCTION,
  ]
    .filter(Boolean)
    .join("\n\n");
};

const yieldOf = (i: Insight): string => {
  if (i.perWeekS !== null && i.perWeekS > 0)
    return `Estimated savings: about ${approx(i.perWeekS)} per week${i.perWeekUsd ? ` (${usd(i.perWeekUsd)})` : ""}.`;
  if (i.savingS > 0)
    return `Estimated savings: about ${approx(i.savingS)} across ${plural(i.runs, "run")}.`;
  return "";
};

const evidenceOf = (f: Finding): string[] => detailsOf(f).map((d) => `${d.label}: ${d.value}`.trim())

const subjectOfInsight = (i: Insight): Subject => {
  const f = i.occurrence;
  const cost = f ? costOf(f) : null;
  return {
    repo: i.repo,
    detector: i.detector,
    title: f ? plainTitle(f) : i.title,
    severity: i.severity,
    confidence: i.confidence,
    happened: f ? happenedOf(f) : i.title,
    evidence: f ? evidenceOf(f) : [],
    seen: `Seen ${i.count} times in ${plural(i.runs, "run")} of ${i.workflows.join(", ")}, trend ${i.trend}.`,
    run: { repo: i.worst.repo, id: i.worst.run_id, attempt: i.worst.attempt },
    finding: f,
    yields: yieldOf(i),
    cost: cost ? `Each occurrence costs about ${cost.text}.` : "",
  };
};

/** A self-contained prompt for an AI coding agent that fixes one insight; absent parts are left out. */
export const insightMarkdown = (i: Insight, ctx: CopyContext): string =>
  render(subjectOfInsight(i), ctx);

/** The same prompt for one finding of one run. */
export const findingMarkdown = (
  f: Finding,
  run: RunPointer,
  ctx: CopyContext,
): string => {
  const cost = costOf(f);
  return render(
    {
      repo: run.repo,
      detector: f.detector,
      title: plainTitle(f),
      severity: f.severity,
      confidence: f.confidence,
      happened: happenedOf(f),
      evidence: evidenceOf(f),
      seen: "",
      run,
      finding: f,
      yields: "",
      cost: cost ? `This run lost about ${cost.text}.` : "",
    },
    ctx,
  );
};

const headerOf = (count: number, ctx: CopyContext, saving: number): string =>
  [
    `# ${plural(count, "insight")} to fix`,
    bullets(
      [
        line("Repository", ctx.repo || "all repositories"),
        ctx.runs === undefined ? "" : line("Analysed runs", String(ctx.runs)),
        saving > 0
          ? line(
              "Estimated savings",
              `about ${approx(saving)} (insights can overlap)`,
            )
          : "",
      ].filter(Boolean),
    ),
  ].join("\n\n");

/** One prompt for every insight in the given order, under a short header. */
export const insightsMarkdown = (
  list: readonly Insight[],
  ctx: CopyContext,
): string =>
  [
    headerOf(
      list.length,
      ctx,
      list.reduce((n, i) => n + i.impactS, 0),
    ),
    ...list.map((i) => insightMarkdown(i, ctx)),
  ].join("\n\n---\n\n");

/** One prompt for the findings of a run in the given order. */
export const findingsMarkdown = (
  list: readonly Finding[],
  run: RunPointer,
  ctx: CopyContext,
  saved: number,
): string =>
  [
    headerOf(list.length, ctx, saved),
    ...list.map((f) => findingMarkdown(f, run, ctx)),
  ].join("\n\n---\n\n");
