import { afterEach, expect, it, vi } from "vitest";
import { getReadiness } from "./readiness";

afterEach(() => {
  vi.unstubAllGlobals();
});

it("forwards cancellation and preserves a degraded worker response", async () => {
  const signal = new AbortController().signal;
  const status = { status: "unavailable", database: "ready", worker: "unavailable" };
  const fetch = vi.fn().mockResolvedValue(Response.json(status, { status: 503 }));
  vi.stubGlobal("fetch", fetch);
  await expect(getReadiness(signal)).resolves.toEqual(status);
  expect(fetch).toHaveBeenCalledWith("/api/readyz", { cache: "no-store", signal });
});

it("rejects a mismatched HTTP status or incomplete readiness data", async () => {
  const signal = new AbortController().signal;
  const status = { status: "ready", database: "ready", worker: "ready" };
  const fetch = vi
    .fn()
    .mockResolvedValueOnce(Response.json(status, { status: 503 }))
    .mockResolvedValueOnce(Response.json({ status: "ready" }))
    .mockResolvedValueOnce(Response.json({ ...status, worker: "unavailable" }));
  vi.stubGlobal("fetch", fetch);
  await expect(getReadiness(signal)).rejects.toThrow("Invalid readiness response");
  await expect(getReadiness(signal)).rejects.toThrow("Invalid readiness response");
  await expect(getReadiness(signal)).rejects.toThrow("Invalid readiness response");
});
