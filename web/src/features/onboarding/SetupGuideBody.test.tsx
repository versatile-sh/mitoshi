import { renderToStaticMarkup } from "react-dom/server";
import { Provider } from "react-redux";
import { describe, expect, it, vi } from "vite-plus/test";
import { createStore } from "../../app/store";
import type { Setup } from "./useSetup";
import type { Step } from "./steps";

const setup = vi.hoisted(() => ({ current: null as unknown }));

vi.mock("./useSetup", () => ({ useSetup: () => setup.current }));

vi.mock("../../app/urlState", async (original) => ({
  ...(await original<typeof import("../../app/urlState")>()),
  useSearch: () => "",
}));

vi.mock("./StepBodies", () => ({ StepBody: () => null }));

vi.mock("../../lib/externalStore", async (original) => ({
  ...(await original<typeof import("../../lib/externalStore")>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}));

vi.stubGlobal("location", { hash: "", search: "" });

const step = (id: Step["id"], done: boolean): Step => ({
  id,
  title: id,
  detail: "",
  done,
  manual: false,
});

const render = async (settled: boolean, followed: string[] = []) => {
  const value: Pick<Setup, "steps" | "settled" | "recheck"> = {
    steps: [step("github", true), step("follow", false), step("sampler", false)],
    settled,
    recheck: () => undefined,
  };
  setup.current = { ...value, facts: { mode: "server", followed } };
  const { SetupGuideBody } = await import("./SetupGuideBody");
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <SetupGuideBody />
    </Provider>,
  );
};

describe("SetupGuideBody", () => {
  describe("while the facts are still loading", () => {
    it("opens no step", async () => {
      const html = await render(false);
      expect(html).not.toContain('aria-expanded="true"');
    });
  });

  describe("once the facts have settled", () => {
    it("keeps the dashboard visible for followed repositories", async () => {
      const html = await render(true, ["o/r"]);
      expect(html).toContain("su-compact");
      expect(html).not.toContain("su-steps");
    });

    it("opens the checklist when reached through Help", async () => {
      location.hash = "#/?panel=setup-guide";
      try {
        const html = await render(true, ["o/r"]);
        expect(html).toContain("su-steps");
        expect(html).not.toContain("su-compact");
      } finally {
        location.hash = "";
      }
    });

    it("opens the first step that is not done", async () => {
      const html = await render(true);
      expect(html.match(/aria-expanded="true"/g)).toHaveLength(1);
      expect(html).toMatch(/su-step is-open[^>]*>[\s\S]*?follow/);
    });
  });
});
