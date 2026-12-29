import { act } from "react";
import { expect, it, vi } from "vitest";
import { StaffWorkspace } from "../src/regional/StaffWorkspace";
import {
  caseID,
  clickButton,
  container,
  demoMfaCode,
  demoRegionId,
  demoSessionCsrf,
  fetchMock,
  find,
  page,
  renderConsole,
  requests,
  root,
  sessionResponse,
  submit,
} from "./staffFixtures";

const reportId = "00000000-0000-4000-8000-000000000051";
const secondReportId = "00000000-0000-4000-8000-000000000052";
const otherRegion = "00000000-0000-4000-8000-000000000053";
const messageId = "00000000-0000-4000-8000-000000000054";
const userId = "00000000-0000-4000-8000-000000000055";
const reason = "DEMO reviewed evidence";
const proofPath = "/auth/step-up";
const replyPath = `/reports/${reportId}/reply`;
const hide = { type: "case", id: caseID, label: "Hide case", path: `/cases/${caseID}/moderation` };
const targets = [
  hide,
  { type: "message", id: messageId, label: "Remove message", path: `/messages/${messageId}/moderation` },
  { type: "user", id: userId, label: "Suspend account", path: `/users/${userId}/status` },
];

function success() {
  return new Response(null, { status: 204 });
}

// The mock deliberately ignores AbortSignal. A late server reply must be harmless.
function delayed() {
  let resolve!: (response: Response) => void;
  const promise = new Promise<Response>((done) => {
    resolve = done;
  });
  return { wait: () => promise, finish: (response: Response) => act(async () => resolve(response)) };
}

type Reply = () => Response | Promise<Response>;
function mockStaff({
  target = hide,
  me = () => sessionResponse("moderator"),
  proof = success,
  write = success,
  logout = success,
}: {
  target?: typeof hide;
  me?: Reply;
  proof?: Reply;
  write?: Reply;
  logout?: Reply;
}) {
  const report = {
    id: reportId,
    region_id: demoRegionId,
    target_type: target.type,
    target_id: target.id,
    category: "personal_data",
    status: "pending_review",
    created_at: "2026-11-24T04:00:00Z",
    appeal_status: null,
  };
  const other = { ...report, id: secondReportId, target_id: secondReportId };
  fetchMock.mockImplementation(async (url) => {
    const path = String(url).replace("/api/v1/admin", "");
    if (path === "/me") return me();
    if (path === "/audit") return page([]);
    if (path === "/reports") return page([report, other], "demo-next");
    if (path.startsWith("/reports?")) return page([]);
    if (path === `/reports/${reportId}` || path === `/reports/${secondReportId}`) {
      return Response.json({ ...(path.endsWith(reportId) ? report : other), reporter_id: "DEMO reporter", explanation: null, appeal: null });
    }
    if (path === `/cases/${caseID}`) return Response.json({ status: "open", moderation_state: "normal", version: 7 });
    if (path === `/users/${userId}`) return Response.json({ status: "active", display_name: "DEMO", locale: "en", created_at: report.created_at });
    if (path === proofPath) return proof();
    if (path === "/auth/logout") return logout();
    if (path === target.path || path === replyPath || path === `/messages/${secondReportId}/moderation`) return write();
    throw new Error(`Unexpected request ${path}`);
  });
}

async function confirm(target = hide) {
  await clickButton("Moderation");
  await clickButton(reportId);
  await clickButton(`Open reported ${target.type}`);
  await clickButton(target.label);
  find<HTMLTextAreaElement>(`#${target.type}-moderation-reason`).value = reason;
  await submit(`#${target.type}-moderation-code`, demoMfaCode);
}

it("warns staff before restricting an ordinary assignment", async () => {
  mockStaff({});
  await renderConsole();
  await clickButton("Moderation");
  await clickButton(reportId);
  await clickButton("Open reported case");
  await clickButton("Restrict case");
  expect(container.textContent).toContain("loses access to the case and chat");
  expect(container.textContent).toContain("monitor the hold");
  expect(requests(hide.path, "POST")).toHaveLength(0);
});

it.each(targets)("does not send $label after the report is closed and reopened during verification", async (target) => {
  const proof = delayed();
  mockStaff({ target, proof: proof.wait });
  await renderConsole();
  await confirm(target);
  expect(requests(proofPath, "POST")).toHaveLength(1);
  expect(requests(target.path, "POST")).toHaveLength(0);
  await clickButton("Close report");
  expect(requests(proofPath, "POST")[0].signal?.aborted).toBe(true);
  await clickButton(reportId);
  await proof.finish(success());
  expect(requests(target.path, "POST")).toHaveLength(0);
  expect(container.querySelector(`#${target.type}-moderation-code`)).toBeNull();
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
});

it.each(["Cancel", "Close target", secondReportId, "Filter reports", "Next page", "Refresh reports", "Audit log"])("cancels proof on %s", async (change) => {
  const proof = delayed();
  mockStaff({ proof: proof.wait });
  await renderConsole();
  await confirm();
  if (change === "Filter reports") find<HTMLInputElement>('section[aria-label="Moderation"] input[name=region_id]').value = otherRegion;
  await clickButton(change);
  await proof.finish(success());
  expect(requests(hide.path, "POST")).toHaveLength(0);
  expect(container.querySelector("#case-moderation-code")).toBeNull();
  if (change === "Filter reports") expect(requests(`/reports?region_id=${otherRegion}`, "GET")).toHaveLength(1);
});

it("ignores an old proof denial after the staff session is reloaded", async () => {
  const proof = delayed();
  mockStaff({ proof: proof.wait });
  await renderConsole();
  await confirm();
  await clickButton("Refresh session");
  await clickButton(reportId);
  await proof.finish(new Response(null, { status: 401 }));
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(requests(hide.path, "POST")).toHaveLength(0);
  expect(find('[aria-label="Report detail"]').textContent).toContain(reportId);
});

it("cancels proof as soon as sign-out begins, before the sign-out reply", async () => {
  const proof = delayed();
  const logout = delayed();
  mockStaff({ proof: proof.wait, logout: logout.wait });
  await renderConsole();
  await confirm();
  await clickButton("Sign out");
  await proof.finish(success());
  expect(requests(hide.path, "POST")).toHaveLength(0);
  await logout.finish(success());
  expect(find("#staff-email")).toBeInstanceOf(HTMLInputElement);
});

it.each(["user", "grants", "csrf"])("drops the original form when only the staff %s changes", async (field) => {
  const proof = delayed();
  const expired = vi.fn();
  mockStaff({ proof: proof.wait });
  function workspace(replaced: boolean) {
    return (
      <StaffWorkspace
        userId={replaced && field === "user" ? "DEMO next staff" : "DEMO staff"}
        roles={[{ role: "moderator", region_id: replaced && field === "grants" ? otherRegion : demoRegionId }]}
        csrf={replaced && field === "csrf" ? "demo-next-csrf" : demoSessionCsrf}
        onSessionExpired={expired}
      />
    );
  }
  await act(async () => root.render(workspace(false)));
  await confirm();
  await act(async () => root.render(workspace(true)));
  await proof.finish(success());
  expect(requests(hide.path, "POST")).toHaveLength(0);
  expect(container.querySelector("#case-moderation-code")).toBeNull();
  expect(expired).not.toHaveBeenCalled();
});

it("keeps an already sent result visible after navigation without updating the new report", async () => {
  const write = delayed();
  mockStaff({ write: write.wait });
  await renderConsole();
  await confirm();
  expect(requests(hide.path, "POST")).toHaveLength(1);
  await clickButton(secondReportId);
  expect(container.textContent).toContain("Waiting for confirmation");
  await write.finish(success());
  expect(container.textContent).toContain("Earlier change confirmed");
  expect(find('[aria-label="Report detail"]').textContent).toContain(secondReportId);
  expect(container.textContent).not.toContain("Case hidden.");
  expect(requests(hide.path, "POST")).toHaveLength(1);
  await clickButton("Dismiss result");
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
});

it("keeps the original message ID on each detached sanction when responses arrive out of order", async () => {
  const first = delayed();
  const second = delayed();
  let sent = 0;
  mockStaff({ target: targets[1], write: () => (sent++ === 0 ? first.wait() : second.wait()) });
  await renderConsole();
  await confirm(targets[1]);
  await clickButton(secondReportId);
  await clickButton("Open reported message");
  await clickButton("Remove message");
  find<HTMLTextAreaElement>("#message-moderation-reason").value = reason;
  await submit("#message-moderation-code", demoMfaCode);
  await clickButton("Audit log");
  await second.finish(new Response(null, { status: 503 }));
  await first.finish(success());
  const items = container.querySelectorAll('[aria-label="Earlier staff change"]');
  expect(items).toHaveLength(2);
  expect(items[0].textContent).toContain(`Remove message · ${messageId}`);
  expect(items[0].textContent).toContain("Earlier change confirmed");
  expect(items[1].textContent).toContain(`Remove message · ${secondReportId}`);
  expect(items[1].textContent).toContain("Retry earlier change");
  expect(container.textContent).not.toContain(reason);
});

it.each(["before", "after"])("recovers a sent change when closing %s an uncertain reply with the same key, version and body", async (when) => {
  const write = delayed();
  let tries = 0;
  mockStaff({
    write: () => {
      tries++;
      if (tries === 1) return write.wait();
      if (tries === 2) return Response.json({ error: { code: "STAFF_STEP_UP_REQUIRED" } }, { status: 403 });
      return success();
    },
  });
  await renderConsole();
  await confirm();
  if (when === "before") await clickButton("Close report");
  await write.finish(new Response(null, { status: 503 }));
  if (when === "after") await clickButton("Close report");
  expect(container.textContent).toContain("The save could not be confirmed");
  await confirm();
  expect(requests(hide.path, "POST")).toHaveLength(1);
  expect(requests(proofPath, "POST")).toHaveLength(1);
  await clickButton("Audit log");
  expect(container.textContent).not.toContain(reason);
  expect(JSON.stringify(window.history.state)).not.toContain(reason);
  await clickButton("Retry earlier change");
  const selector = '[aria-label="Earlier staff change"] input[name=code]';
  expect(find<HTMLInputElement>(selector).value).toBe("");
  await submit(selector, demoMfaCode);
  expect(requests(proofPath, "POST")).toHaveLength(2);
  const writes = requests(hide.path, "POST");
  expect(writes).toHaveLength(3);
  const key = new Headers(writes[0].headers).get("Idempotency-Key");
  expect(key).toBeTruthy();
  for (const request of writes) {
    expect(new Headers(request.headers).get("Idempotency-Key")).toBe(key);
    expect(new Headers(request.headers).get("If-Match")).toBe('"7"');
    expect(request.body).toBe(JSON.stringify({ action: "hide", reason }));
  }
  expect(container.textContent).toContain("Earlier change confirmed");
  expect(container.querySelector(selector)).toBeNull();
});

it.each(["user", "grants", "csrf"])("discards detached requests and stale errors on a session %s change", async (field) => {
  const write = delayed();
  let initial = true;
  mockStaff({
    write: write.wait,
    me: () => {
      if (initial) {
        initial = false;
        return sessionResponse("moderator");
      }
      return Response.json({
        user_id: field === "user" ? "DEMO next staff" : "demo-staff-id",
        roles: [{ role: "moderator", region_id: field === "grants" ? otherRegion : demoRegionId }],
        expires_at: new Date(Date.now() + 60_000).toISOString(),
        csrf_token: field === "csrf" ? "demo-next-csrf" : demoSessionCsrf,
      });
    },
  });
  await renderConsole();
  await confirm();
  await clickButton("Close report");
  expect(container.textContent).toContain("Waiting for confirmation");
  await clickButton("Refresh session");
  await write.finish(new Response(null, { status: 401 }));
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
  expect(container.textContent).toContain("Staff session");
});

it("rechecks the current session on a delayed authorization failure after navigation", async () => {
  const write = delayed();
  let initial = true;
  mockStaff({
    write: write.wait,
    me: () => {
      if (!initial) return new Response(null, { status: 401 });
      initial = false;
      return sessionResponse("moderator");
    },
  });
  await renderConsole();
  await confirm();
  await clickButton("Close report");
  await write.finish(Response.json({ error: { code: "AUTH_REQUIRED" } }, { status: 401 }));
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(find("#staff-email")).toBeInstanceOf(HTMLInputElement);
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
});

it.each(["during", "after"])("retains the lost reply key when its outcome arrives %s revalidation of the same session", async (when) => {
  const check = delayed();
  const write = delayed();
  let checks = 0;
  let writes = 0;
  mockStaff({
    me: () => (++checks === 2 ? check.wait() : sessionResponse("moderator")),
    write: () => (++writes === 1 ? write.wait() : success()),
  });
  await renderConsole();
  await clickButton("Moderation");
  await clickButton(reportId);
  await clickButton("Reply: Report received");
  await submit("#report-command-reason", reason);
  expect(requests(replyPath, "POST")).toHaveLength(1);
  await clickButton("Refresh session");
  expect(container.querySelector('[aria-label="Report detail"]')).toBeNull();
  if (when === "during") await write.finish(new Response(null, { status: 503 }));
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
  await check.finish(new Response(null, { status: 503 }));
  expect(container.querySelector('[aria-label="Earlier staff change"]')).toBeNull();
  await clickButton("Try again");
  if (when === "after") {
    expect(container.textContent).toContain("Waiting for confirmation");
    await write.finish(new Response(null, { status: 503 }));
  }
  await clickButton(reportId);
  await clickButton("Reply: Report received");
  await submit("#report-command-reason", reason);
  expect(requests(replyPath, "POST")).toHaveLength(1);
  await clickButton("Retry earlier change");
  const [first, retry] = requests(replyPath, "POST");
  expect(retry.body).toBe(first.body);
  const key = new Headers(first.headers).get("Idempotency-Key");
  expect(key).toBeTruthy();
  expect(new Headers(retry.headers).get("Idempotency-Key")).toBe(key);
  expect(requests(proofPath, "POST")).toHaveLength(0);
  expect(container.textContent).toContain("Earlier change confirmed");
});

it("preserves the original request through a replay rate limit and stops on a definitive rejection", async () => {
  let tries = 0;
  mockStaff({
    write: () => {
      tries++;
      if (tries === 1) return Response.json({ error: { code: "REQUEST_IN_PROGRESS" } }, { status: 409 });
      if (tries === 2) return new Response(null, { status: 429 });
      return Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 });
    },
  });
  await renderConsole();
  await confirm();
  await clickButton("Close and refresh list");
  await clickButton("Retry earlier change");
  expect(container.textContent).toContain("Too many attempts");
  await clickButton("Retry earlier change");
  expect(container.textContent).toContain("Your current staff access does not allow this request");
  expect(container.textContent).not.toContain("Retry earlier change");
  const writes = requests(hide.path, "POST");
  expect(writes).toHaveLength(3);
  expect(new Set(writes.map((request) => new Headers(request.headers).get("Idempotency-Key"))).size).toBe(1);
});
