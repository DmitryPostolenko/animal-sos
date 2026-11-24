import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StaffConsole } from "../src/auth/StaffConsole";

const demoEmail = "demo-staff@example.invalid";
const demoEmailCode = "123456";
const demoRejectedMfaCode = "000000";
const demoMfaCode = "654321";
const demoChallengeId = "demo-challenge";
const demoEmailCsrf = "demo-email-csrf";
const demoPendingCsrf = "demo-pending-csrf";
const demoSessionCsrf = "demo-session-csrf";

const fetchMock = vi.fn<typeof fetch>();
let container: HTMLDivElement;
let root: Root;

beforeEach(() => {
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

async function renderConsole() {
  await act(async () => root.render(<StaffConsole />));
}

async function submit(inputId: string, value: string) {
  const input = container.querySelector<HTMLInputElement>(inputId);
  if (!input?.form) {
    throw new Error("Expected a staff sign-in field with a form");
  }
  input.value = value;
  const form = input.form;
  await act(async () => form.requestSubmit());
}

async function clickButton(label: string) {
  const button = Array.from(container.querySelectorAll("button")).find((candidate) => candidate.textContent === label);
  if (!button) {
    throw new Error(`Expected the "${label}" button`);
  }
  await act(async () => button.click());
}

function expectPost(index: number, path: string, csrf: string | null, body?: object) {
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

it("requires MFA before opening the staff session and sends each step's CSRF proof", async () => {
  const now = Date.now();
  const expiresAt = new Date(now + 60_000).toISOString();
  fetchMock
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(
      Response.json({
        challenge_id: demoChallengeId,
        expires_at: expiresAt,
        resend_after: new Date(now + 30_000).toISOString(),
        csrf_token: demoEmailCsrf,
      }),
    )
    .mockResolvedValueOnce(Response.json({ state: "mfa_required", expires_at: expiresAt, csrf_token: demoPendingCsrf }))
    .mockResolvedValueOnce(Response.json({ error: { code: "STAFF_MFA_INVALID" } }, { status: 400 }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
    .mockResolvedValueOnce(
      Response.json({
        user_id: "demo-staff-id",
        roles: [{ role: "admin", region_id: null }],
        expires_at: expiresAt,
        csrf_token: demoSessionCsrf,
      }),
    )
    .mockResolvedValueOnce(Response.json({ items: [], next_cursor: null }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }));

  await renderConsole();
  expect(fetchMock).toHaveBeenNthCalledWith(1, "/api/v1/admin/me", expect.objectContaining({ method: "GET" }));
  await submit("#staff-email", demoEmail);
  expectPost(1, "/auth/email/challenge", null, { email: demoEmail, locale: "en" });
  await submit("#staff-email-code", demoEmailCode);
  expectPost(2, "/auth/email/verify", demoEmailCsrf, { challenge_id: demoChallengeId, code: demoEmailCode });
  expect(container.querySelector(".audit-log")).toBeNull();

  await submit("#staff-authenticator-code", demoRejectedMfaCode);
  expectPost(3, "/auth/mfa/verify", demoPendingCsrf, { code: demoRejectedMfaCode });
  expect(container.querySelector('[role="alert"]')?.textContent).toContain("Try a fresh code");
  expect(container.querySelector(".audit-log")).toBeNull();

  await submit("#staff-authenticator-code", demoMfaCode);
  expectPost(4, "/auth/mfa/verify", demoPendingCsrf, { code: demoMfaCode });
  expect(fetchMock).toHaveBeenNthCalledWith(6, "/api/v1/admin/me", expect.objectContaining({ method: "GET" }));
  expect(fetchMock).toHaveBeenNthCalledWith(7, "/api/v1/admin/audit", expect.objectContaining({ method: "GET" }));
  expect(container.textContent).toContain("Admin · all regions");
  expect(container.textContent).toContain("No audit events found.");

  await clickButton("Sign out");
  expectPost(7, "/auth/logout", demoSessionCsrf);
  expect(container.querySelector("#staff-email")).toBeInstanceOf(HTMLInputElement);
  expect(container.querySelector(".audit-log")).toBeNull();
});

it("offers a retry when the session cannot be checked and exposes sign-in after a 401", async () => {
  fetchMock.mockResolvedValueOnce(new Response("<p>demo proxy failure</p>", { status: 503 })).mockResolvedValueOnce(new Response(null, { status: 401 }));

  await renderConsole();
  expect(container.textContent).toContain("The staff session could not be checked.");
  expect(container.textContent).not.toContain("demo proxy failure");
  expect(container.querySelector("#staff-email")).toBeNull();
  await clickButton("Try again");
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(container.querySelector("#staff-email")).toBeInstanceOf(HTMLInputElement);
});
