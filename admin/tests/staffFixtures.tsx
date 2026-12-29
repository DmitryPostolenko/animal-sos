import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, vi } from "vitest";
import { StaffConsole } from "../src/auth/StaffConsole";

export const demoMfaCode = "654321";
export const demoSessionCsrf = "demo-session-csrf";

export const fetchMock = vi.fn<typeof fetch>();
export let container: HTMLDivElement;
export let root: Root;

beforeEach(() => {
  window.history.replaceState(null, "", "/");
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("fetch", fetchMock.mockReset());
  container = document.createElement("div");
  document.body.append(container);
  root = createRoot(container);
});

afterEach(async () => {
  await act(async () => root.unmount());
  container.remove();
  vi.unstubAllGlobals();
});

export async function renderConsole() {
  await act(async () => root.render(<StaffConsole />));
}

export async function submit(inputId: string, value: string) {
  const input = container.querySelector<HTMLInputElement>(inputId);
  if (!input?.form) {
    throw new Error("Expected a staff sign-in field with a form");
  }
  input.value = value;
  const form = input.form;
  await act(async () => form.requestSubmit());
}

export async function clickButton(label: string) {
  const button = Array.from(container.querySelectorAll("button")).find((candidate) => candidate.textContent === label);
  if (!button) {
    throw new Error(`Expected the "${label}" button`);
  }
  await act(async () => button.click());
}

export function expectPost(index: number, path: string, csrf: string | null, body?: object) {
  const [url, request] = fetchMock.mock.calls[index];
  expect(url).toBe(`/api/v1/admin${path}`);
  expect(request).toMatchObject({
    method: "POST",
    body: JSON.stringify(body),
    cache: "no-store",
    credentials: "same-origin",
    redirect: "error",
  });
  expect(new Headers(request?.headers).get("X-CSRF-Token")).toBe(csrf);
}

export const demoRegionId = "00000000-0000-4000-8000-000000000001";
export const demoRegion = {
  id: demoRegionId,
  name: "DEMO test region",
  polygon: [
    [
      { lat: 0, lon: 0 },
      { lat: 0, lon: 1 },
      { lat: 1, lon: 0 },
      { lat: 0, lon: 0 },
    ],
  ],
  enabled: true,
  timezone: "Etc/UTC",
  locale: "en",
  operator_hours: [{ day_of_week: 1, opens_at: "09:00", closes_at: "17:00" }],
  public_grid_m: 500,
  responder_radius_max_m: 50_000,
};

export function sessionResponse(role: "admin" | "moderator") {
  return Response.json({
    user_id: "demo-staff-id",
    roles: [{ role, region_id: role === "admin" ? null : demoRegionId }],
    expires_at: new Date(Date.now() + 60_000).toISOString(),
    csrf_token: demoSessionCsrf,
  });
}

export function page<T>(items: T[], next_cursor: string | null = null) {
  return Response.json({ items, next_cursor });
}

export function find<T extends HTMLElement>(selector: string): T {
  const element = container.querySelector<T>(selector);
  if (!element) {
    throw new Error(`Expected ${selector}`);
  }
  return element;
}

export function requests(path: string, method: string) {
  return fetchMock.mock.calls.flatMap(([url, request]) => (url === `/api/v1/admin${path}` && request?.method === method ? [request] : []));
}

export const responderId = "7bafd3c5-b234-44d3-ad84-d461c70e482a";
export const caseID = "00000000-0000-4000-8000-000000000019";
export const caseDetail = {
  id: caseID,
  region_id: demoRegionId,
  status: "accepted",
  version: 4,
  animal_type: "dog",
  situation: "injured",
  urgency: "standard",
  observations: ["visible_injury"],
  observed_at: "2026-11-24T03:00:00Z",
  description: "DEMO private observation",
  assignment: { responder_id: responderId, responder_display_name: "DEMO current assignee" },
  review_requests: [{ id: "DEMO request", type: "cancel_requested", reason: "mistake", note: "DEMO review note", created_at: "2026-11-24T03:10:00Z" }],
};

export function noStalledTask(version = caseDetail.version) {
  return Response.json({ task_id: null, version, recipients: [], messages: [] });
}
