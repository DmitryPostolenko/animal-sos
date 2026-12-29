import { act } from "react";
import { expect, it } from "vitest";
import { StaffWorkspace } from "../src/regional/StaffWorkspace";
import {
  clickButton,
  container,
  demoMfaCode,
  demoRegionId,
  demoSessionCsrf,
  expectPost,
  fetchMock,
  find,
  page,
  renderConsole,
  requests,
  root,
  sessionResponse,
  submit,
} from "./staffFixtures";

const report = {
  id: "00000000-0000-4000-8000-000000000910",
  status: "pending_review",
  target_type: "message",
  target_id: "00000000-0000-4000-8000-000000000911",
  category: "personal_data",
  region_id: demoRegionId,
  created_at: "2026-11-24T04:00:00Z",
};
const other = { ...report, id: "00000000-0000-4000-8000-000000000912", target_id: "00000000-0000-4000-8000-000000000913" };
const message = { message_id: report.target_id, plain_text: "<img src=demo> DEMO reported text", sent_at: "2026-11-24T03:59:00Z" };
const access = `/reports/${report.id}/message/access`;
const sanction = `/messages/${report.target_id}/moderation`;
const reason = "DEMO assess reported conduct";
const field = "#reported-message-reason";
const forbidden = () => Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 });

function mockReport(read: () => Response | Promise<Response>, overrides: object = {}) {
  fetchMock.mockImplementation(async (url) => {
    const route = String(url).replace("/api/v1/admin", "");
    if (route === "/me") return sessionResponse("moderator");
    if (route === "/audit") return page([]);
    if (route === "/auth/step-up") return new Response(null, { status: 204 });
    if (route.startsWith("/reports?")) return page([]);
    if (route === "/reports") return page([report, other]);
    if (route === access) return read();
    if (route === sanction) return forbidden();
    if (route === `/reports/${report.id}` || route === `/reports/${other.id}`) {
      const current = route === `/reports/${report.id}` ? report : other;
      return Response.json({ ...current, reporter_id: "demo-reporter", explanation: null, appeal: null, ...overrides });
    }
    throw new Error("Unexpected staff request");
  });
}

async function openReport(read: () => Response | Promise<Response>, overrides: object = {}) {
  mockReport(read, overrides);
  await renderConsole();
  await clickButton("Moderation");
  await clickButton(report.id);
}

it("requests just the reported message with a fresh reason, renders plain text and drops it before the separate sanction", async () => {
  await openReport(() => Response.json(message));
  const location = window.location.href;
  const history = JSON.stringify(window.history.state);
  const index = fetchMock.mock.calls.length;
  await clickButton("Open reported message");
  await submit(field, "  ");
  expect(container.textContent).toContain("Enter a reason for reading this message.");
  expect(fetchMock).toHaveBeenCalledTimes(index);
  await submit(field, `  ${reason}  `);
  expect(fetchMock).toHaveBeenCalledTimes(index + 1);
  expectPost(index, access, demoSessionCsrf, { reason });
  expect(requests(access, "POST")).toHaveLength(1);
  expect(requests("/auth/step-up", "POST")).toHaveLength(0);
  expect(find('[aria-label="Reported target"] .case-chat-message').textContent).toBe(message.plain_text);
  expect(find('[aria-label="Reported target"] time').getAttribute("datetime")).toBe(message.sent_at);
  expect(container.querySelector("img")).toBeNull();
  expect(find('[aria-label="Reports queue"]').textContent).not.toContain(message.plain_text);
  expect(container.textContent).not.toContain(reason);
  expect(window.location.href).toBe(location);
  expect(JSON.stringify(window.history.state)).toBe(history);
  await clickButton("Hide message");
  expect(container.textContent).not.toContain(message.plain_text);
  expect(requests(sanction, "POST")).toHaveLength(0);
  find<HTMLTextAreaElement>("#message-moderation-reason").value = "DEMO sanction";
  await submit("#message-moderation-code", demoMfaCode);
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  expect(requests(sanction, "POST")).toHaveLength(1);
  expect(requests(sanction, "POST")[0].body).toBe(JSON.stringify({ action: "hide", reason: "DEMO sanction" }));
  expect(requests(`/reports/${report.id}/decision`, "POST")).toHaveLength(0);
  expect(container.textContent).toContain("Your current staff access does not allow this request.");
  expect(container.textContent).not.toContain(message.plain_text);
  expect(container.textContent).not.toContain("Message hidden.");
});

it("requests access again on reopening and reports unavailability instead of showing the old text after deletion", async () => {
  let deleted = false;
  await openReport(() => (deleted ? Response.json({ error: { code: "NOT_FOUND" } }, { status: 404 }) : Response.json(message)));
  await clickButton("Open reported message");
  await submit(field, reason);
  expect(container.textContent).toContain(message.plain_text);
  await clickButton("Close message");
  expect(container.textContent).not.toContain(message.plain_text);
  expect(find<HTMLTextAreaElement>(field).value).toBe("");
  deleted = true;
  await submit(field, reason);
  expect(requests(access, "POST")).toHaveLength(2);
  expect(find('[role="alert"]').textContent).toContain("The reported message is no longer available for review.");
  expect(container.textContent).not.toContain(message.plain_text);
});

it.each(["Close message", "Close target", "Close report", "Refresh reports", "Filter reports", "Refresh session", other.id, "Remove message"])(
  "discards a late response after %s",
  async (leave) => {
    let resolve!: (response: Response) => void;
    const delayed = new Promise<Response>((done) => {
      resolve = done;
    });
    await openReport(() => delayed);
    await clickButton("Open reported message");
    await submit(field, reason);
    const [request] = requests(access, "POST");
    expect(request.signal?.aborted).toBe(false);
    if (leave === "Filter reports") find<HTMLInputElement>("input[name=region_id]").value = demoRegionId;
    await clickButton(leave);
    expect(request.signal?.aborted).toBe(true);
    if (leave === "Close target" || leave === other.id) await clickButton("Open reported message");
    await act(async () => resolve(Response.json(message)));
    expect(container.textContent).not.toContain(message.plain_text);
    expect(requests(access, "POST")).toHaveLength(1);
  },
);

it("rejects a mismatched report before showing any target actions", async () => {
  await openReport(() => Response.json(message), { id: other.id });
  expect(container.textContent).toContain("The requested report could not be verified.");
  expect(container.textContent).not.toContain("Open reported message");
  expect(requests(access, "POST")).toHaveLength(0);
});

it.each(["user", "region", "session"])("clears already displayed content when the workspace changes %s", async (change) => {
  mockReport(() => Response.json(message));
  const session = {
    userId: "demo-staff-id",
    csrf: demoSessionCsrf,
    roles: [{ role: "moderator", region_id: demoRegionId }],
    onSessionExpired: () => {
      throw new Error("Unexpected session expiry");
    },
  };
  await act(async () => root.render(<StaffWorkspace {...session} />));
  await clickButton("Moderation");
  await clickButton(report.id);
  await clickButton("Open reported message");
  await submit(field, reason);
  expect(container.textContent).toContain(message.plain_text);
  const replacement = {
    ...session,
    userId: change === "user" ? "demo-other-staff" : session.userId,
    roles: change === "region" ? [{ role: "moderator", region_id: "00000000-0000-4000-8000-000000000002" }] : session.roles,
    csrf: change === "session" ? "demo-renewed-session" : session.csrf,
  };
  await act(async () => root.render(<StaffWorkspace {...replacement} />));
  expect(container.textContent).not.toContain(message.plain_text);
  expect(container.querySelector('[aria-label="Report detail"]')).toBeNull();
  expect(requests(access, "POST")).toHaveLength(1);
});

it("does not render a different message, an error payload or an expired grant", async () => {
  const results = [
    Response.json({ ...message, message_id: other.target_id }),
    Response.json({ error: { code: "ACCESS_DENIED", message: message.plain_text } }, { status: 403 }),
    new Response(null, { status: 401 }),
  ];
  await openReport(() => results.shift() as Response);
  await clickButton("Open reported message");
  await submit(field, reason);
  expect(find('[role="alert"]').textContent).toContain("The reported message could not be verified.");
  expect(container.textContent).not.toContain(message.plain_text);
  await submit(field, reason);
  expect(find('[role="alert"]').textContent).toContain("Your current staff access does not allow this request.");
  expect(container.textContent).not.toContain(message.plain_text);
  await submit(field, reason);
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(container.querySelector('[aria-label="Report detail"]')).toBeNull();
});

it.each([false, true])("offers a resolved report's message only during an active appeal (pending %s)", async (pending) => {
  const appeal = pending ? { status: "pending_review", explanation: "DEMO appeal", created_at: report.created_at } : null;
  await openReport(() => Response.json(message), { status: "resolved", appeal });
  await clickButton("Open reported message");
  expect(Boolean(container.querySelector(field))).toBe(pending);
  expect(requests(access, "POST")).toHaveLength(0);
});
