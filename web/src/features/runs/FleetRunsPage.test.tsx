import { renderToStaticMarkup } from "react-dom/server";
import { Provider } from "react-redux";
import { describe, expect, it, vi } from "vite-plus/test";
import { createStore } from "../../app/store";
import type { RunSummary } from "../../model/types";
import { Rows, slicePending } from "./FleetRunsPage";

vi.mock("../../app/urlState", async (original) => ({
  ...(await original<typeof import("../../app/urlState")>()),
  useSearch: () => "",
}));

vi.mock("../../lib/externalStore", async (original) => ({
  ...(await original<typeof import("../../lib/externalStore")>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}));

vi.stubGlobal("location", { hash: "", search: "" });

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: "github",
  repo: "o/r",
  id: 1,
  attempt: 1,
  workflow: "ci",
  status: "completed",
  conclusion: "success",
  created_at: new Date().toISOString(),
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
});

const slice = (repo: string, runs: RunSummary[], pending: boolean) => ({
  repo,
  runs,
  fetching: pending,
  pending,
  failed: null as unknown,
  retry: () => {},
});

const render = (slices: ReturnType<typeof slice>[]): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <Rows slices={slices} status="all" search="" onClear={() => {}} />
    </Provider>,
  );

describe("FleetRunsPage rows", () => {
  describe("while a repository has not answered", () => {
    const html = render([
      slice("o/a", [run({ repo: "o/a" })], false),
      slice("o/b", [], true),
    ]);

    it("shows the skeleton, so late runs never push the visible rows down", () => {
      expect(html).toContain('class="skeleton"');
    });

    it("names no failed repository yet, so the note cannot push the skeleton down", () => {
      const failing = render([
        { ...slice("o/a", [], false), failed: new Error("boom") },
        slice("o/b", [], true),
        slice("o/c", [], false),
      ]);
      expect(failing).not.toContain("could not be loaded");
    });

    it("shows no row yet", () => {
      expect(html).not.toContain("<tr");
    });
  });

  describe("once every repository has answered", () => {
    it("shows the rows", () => {
      const html = render([
        slice("o/a", [run({ repo: "o/a" })], false),
        slice("o/b", [run({ repo: "o/b", id: 2 })], false),
      ]);
      expect(html).toContain("<tr");
      expect(html).not.toContain('class="skeleton"');
    });
  });
});

describe("slicePending", () => {
  it("holds a repository with no answer yet", () => {
    expect(slicePending(undefined, null, false)).toBe(true);
  });

  it("does not wait for a repository whose request failed", () => {
    expect(slicePending(undefined, new Error("boom"), false)).toBe(false);
  });

  it("renders stored rows at once even while the repository syncs", () => {
    expect(slicePending([run({})], null, true)).toBe(false);
  });

  it("holds an empty repository only while its first sync is pending", () => {
    expect(slicePending([], null, true)).toBe(true);
    expect(slicePending([], null, false)).toBe(false);
  });
});
