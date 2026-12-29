import { act } from "react";
import { expect, it } from "vitest";
import type { Wire } from "../src/cases/wire.generated";
import {
  caseDetail,
  caseID,
  clickButton,
  container,
  demoMfaCode,
  demoRegion,
  demoSessionCsrf,
  fetchMock,
  find,
  noStalledTask,
  page,
  renderConsole,
  requests,
  sessionResponse,
  submit,
} from "./staffFixtures";

const path = `/cases/${caseID}`;
const outreach = `${path}/outreach`;
const remind = `${path}/remind`;
const contact = `${path}/contact`;
const proof = "/auth/step-up";
const task = "00000000-0000-4000-8000-000000000153";
const reason = "DEMO missed update";
const created = "2026-11-25T03:00:00Z";
const panel = '[aria-label="Stalled case follow-up"]';
const stalled: Wire["StaffCaseOutreach"] = { task_id: task, version: caseDetail.version, recipients: ["reporter", "current_assignee"], messages: [] };
const reminder = { recipient: "reporter", type: "operator_reminder", created_at: created, reply: null } as const;
const posted = () => Response.json({ id: "00000000-0000-4000-8000-000000000154", state: "posted", created_at: created }, { status: 201 });
const failed = (status: number, code: string) => Response.json({ error: { code } }, { status });
type Reply = () => Response | Promise<Response>;

function deferred() {
  let finish!: (response: Response) => void;
  const pending = new Promise<Response>((resolve) => {
    finish = resolve;
  });
  return { wait: () => pending, reply: (response: Response) => act(async () => finish(response)) };
}

function revokedSession() {
  let checks = 0;
  return () => (++checks === 1 ? sessionResponse("moderator") : failed(403, "ACCESS_DENIED"));
}

function expectSignedOut() {
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(container.querySelector("#staff-email")).not.toBeNull();
  expect(container.querySelector('[aria-label="Case detail"]')).toBeNull();
  expect(container.textContent).not.toContain(caseDetail.description);
  expect(container.textContent).not.toContain("Replied asking for help.");
  expect(container.querySelector(panel)).toBeNull();
}

async function openCase({
  status = "accepted",
  me = () => sessionResponse("moderator"),
  detail = () => Response.json({ ...caseDetail, status }),
  read = () => Response.json(stalled),
  post = posted,
  stepUp = () => new Response(null, { status: 204 }),
}: {
  status?: string;
  me?: Reply;
  detail?: Reply;
  read?: Reply;
  post?: Reply;
  stepUp?: Reply;
} = {}) {
  fetchMock.mockImplementation(async (url) => {
    const route = String(url).replace("/api/v1/admin", "");
    if (route === "/me") return me();
    if (route === "/auth/logout") return new Response(null, { status: 204 });
    if (route === "/audit" || route === `${path}/events`) return page([]);
    if (route === "/regions") return page([demoRegion]);
    if (route === "/cases") return page([{ ...caseDetail, status, assigned: true }]);
    if (route === path) return detail();
    if (route === `${path}/messages/access`)
      return Response.json({ items: [{ id: "DEMO message", sender_id: caseID, sent_at: created, plain_text: "DEMO private chat" }], next_cursor: null });
    if (route === outreach) return read();
    if (route === proof) return stepUp();
    if (route === remind || route === contact) return post();
    throw new Error(`Unexpected request ${route}`);
  });
  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
}

it("retries a lost reminder with the original key, then shows the posted request and actual reply separately", async () => {
  let attempts = 0;
  let replied = false;
  await openCase({
    read: () => Response.json({ ...stalled, messages: attempts ? [{ ...reminder, reply: replied ? "still_active" : null }] : [] }),
    post: () => {
      if (++attempts === 1) throw new TypeError("DEMO lost response");
      return posted();
    },
  });
  expect(requests(outreach, "GET")[0]).toMatchObject({ cache: "no-store", credentials: "same-origin" });
  await clickButton("Remind reporter");
  expect(container.textContent).toContain("whether they are still active");
  expect(container.querySelector("#case-outreach-code")).toBeNull();
  await submit("#case-outreach-reason", reason);
  expect(container.textContent).toContain("could not be confirmed");
  expect(container.textContent).not.toContain("posted to inbox");
  await clickButton("Retry this change");
  const writes = requests(remind, "POST");
  expect(writes).toHaveLength(2);
  const key = new Headers(writes[0].headers).get("Idempotency-Key");
  expect(key).toBeTruthy();
  for (const write of writes) {
    const headers = new Headers(write.headers);
    expect(headers.get("Idempotency-Key")).toBe(key);
    expect(headers.get("If-Match")).toBe('"4"');
    expect(headers.get("X-CSRF-Token")).toBe(demoSessionCsrf);
    expect(JSON.parse(String(write.body))).toEqual({ task_id: task, recipient: "reporter", reason });
  }
  expect(requests(proof, "POST")).toHaveLength(0);
  const text = find(panel).textContent;
  expect(text).toContain("Reminder posted to inbox");
  expect(text).toContain("No reply yet.");
  expect(text).not.toContain("Remind reporter");
  expect(text).not.toContain("Contact reporter");
  expect(text).toContain("Contact current assignee");
  expect(text).not.toContain(reason);
  expect(window.location.hash).toBe(`#cases?case_id=${caseID}`);
  replied = true;
  await clickButton("Refresh case");
  expect(find(panel).textContent).toContain("Replied that they are still active");
  expect(find(panel).textContent).not.toContain("No reply yet.");
});

it("uses fresh MFA for contact, keeps the audit reason private and flags an unavailable participant for human review", async () => {
  let saved = false;
  const message = { recipient: "current_assignee", type: "operator_contact", created_at: created, reply: "need_help" };
  await openCase({
    status: "in_progress",
    read: () => Response.json({ ...stalled, recipients: ["current_assignee"], messages: saved ? [message] : [] }),
    post: () => {
      saved = true;
      return posted();
    },
  });
  expect(find(panel).textContent).toContain("Inbox unavailable. Ask the duty operator");
  expect(find(panel).textContent).not.toContain("Contact reporter");
  await clickButton("Contact current assignee");
  expect(find(panel).textContent).toContain("needs help from an operator");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  expect(requests(contact, "POST")).toHaveLength(0);
  await submit("#case-outreach-code", demoMfaCode);
  const [verification] = requests(proof, "POST");
  expect(new Headers(verification.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(JSON.parse(String(verification.body))).toEqual({ code: demoMfaCode });
  const [write] = requests(contact, "POST");
  expect(JSON.parse(String(write.body))).toEqual({ task_id: task, recipient: "current_assignee", reason });
  expect(new Headers(write.headers).get("Idempotency-Key")).toBeTruthy();
  expect(new Headers(write.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(find(panel).textContent).toContain("Contact request posted to inbox");
  expect(find(panel).textContent).toContain("Replied asking for help.");
  expect(find(panel).querySelector("button")).toBeNull();
});

it.each([
  [409, "TRANSITION_NOT_ALLOWED", "a request was already posted"],
  [409, "VERSION_CONFLICT", "The case or task changed"],
] as const)("discards the old choices and replies after a %s %s", async (status, code, message) => {
  let current = true;
  await openCase({
    read: () => (current ? Response.json({ ...stalled, messages: [{ ...reminder, reply: "need_help" }] }) : noStalledTask()),
    post: () => failed(status, code),
  });
  expect(container.textContent).toContain("Replied asking for help.");
  await clickButton("Remind current assignee");
  await submit("#case-outreach-reason", reason);
  expect(container.textContent).toContain(message);
  expect(requests("/me", "GET")).toHaveLength(1);
  expect(container.textContent).not.toContain("Replied asking for help.");
  expect(container.querySelector(panel)).toBeNull();
  current = false;
  await clickButton("Refresh case");
  expect(container.querySelector(panel)).toBeNull();
  expect(container.textContent).toContain("If a stalled task is open, ask the duty operator");
  expect(requests(remind, "POST")).toHaveLength(1);
});

const privateCase = { ...caseDetail, location: { lat: 0, lon: 0 }, reporter_id: caseID };

async function openChat() {
  await submit("#case-chat-reason", reason);
  expect(container.textContent).toContain(caseDetail.description);
  expect(container.textContent).toContain("0, 0");
  expect(container.textContent).toContain("DEMO private chat");
}

function expectCaseHidden() {
  expect(container.querySelector('[aria-label="Case detail"]')).toBeNull();
  expect(container.textContent).not.toContain(caseDetail.description);
  expect(container.textContent).not.toContain("0, 0");
  expect(container.textContent).not.toContain("DEMO private chat");
  expect(requests("/me", "GET")).toHaveLength(1);
}

it("closes private details and chat when the outreach read loses case scope without retrying", async () => {
  const read = deferred();
  await openCase({ detail: () => Response.json(privateCase), read: read.wait });
  await openChat();
  await read.reply(failed(404, "NOT_FOUND"));
  expectCaseHidden();
  expect(container.textContent).toContain("no longer available within your staff scope");
  expect(requests(path, "GET")).toHaveLength(1);
  expect(requests(outreach, "GET")).toHaveLength(1);
});

it.each(["case", "channel"])("rechecks the case once with the card hidden after a missing %s on POST", async (missing) => {
  const check = deferred();
  let reads = 0;
  await openCase({
    detail: () => (++reads === 1 ? Response.json(privateCase) : check.wait()),
    post: () => failed(404, "NOT_FOUND"),
  });
  await openChat();
  await clickButton("Remind reporter");
  await submit("#case-outreach-reason", reason);
  expectCaseHidden();
  expect(container.textContent).toContain("Loading case");
  if (missing === "case") {
    await check.reply(failed(404, "NOT_FOUND"));
    expectCaseHidden();
    expect(container.textContent).toContain("no longer available within your staff scope");
  } else {
    await check.reply(Response.json({ ...caseDetail, description: "DEMO refreshed case" }));
    expect(container.textContent).toContain("DEMO refreshed case");
    expect(container.textContent).not.toContain("DEMO private chat");
    expect(container.textContent).toContain("Ask the duty operator");
    expect(container.querySelector(panel)).toBeNull();
  }
  expect(requests("/me", "GET")).toHaveLength(1);
  expect(requests(path, "GET")).toHaveLength(2);
  expect(requests(outreach, "GET")).toHaveLength(1);
  expect(requests(remind, "POST")).toHaveLength(1);
});

it("rechecks a reopened case after a missing channel on workspace retry and ignores the notice after manual refresh", async () => {
  let attempts = 0;
  await openCase({ post: () => (++attempts === 1 ? failed(503, "SERVER_UNAVAILABLE") : failed(404, "NOT_FOUND")) });
  await clickButton("Remind reporter");
  await submit("#case-outreach-reason", reason);
  await clickButton("Close and refresh list");
  expect(requests(path, "GET")).toHaveLength(2);
  await clickButton("Retry earlier change");
  expect(container.textContent).toContain("Ask the duty operator");
  expect(container.querySelector(panel)).toBeNull();
  expect(requests(path, "GET")).toHaveLength(3);
  await clickButton("Refresh case");
  expect(find(panel).textContent).toContain("Remind reporter");
  expect(requests(path, "GET")).toHaveLength(4);
  expect(requests("/me", "GET")).toHaveLength(1);
});

it.each(["write", "proof"])("revalidates access on workspace retry denial during %s", async (step) => {
  let attempts = 0;
  await openCase({
    me: revokedSession(),
    stepUp: () => (attempts === 0 ? new Response(null, { status: 204 }) : failed(403, "ACCESS_DENIED")),
    post: () => (++attempts === 1 ? failed(503, "SERVER_UNAVAILABLE") : failed(403, step === "proof" ? "STAFF_STEP_UP_REQUIRED" : "ACCESS_DENIED")),
  });
  await clickButton("Contact reporter");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  await submit("#case-outreach-code", demoMfaCode);
  await clickButton("Close and refresh list");
  expect(container.textContent).toContain(caseDetail.description);
  await clickButton("Retry earlier change");
  if (step === "proof") {
    expect(requests("/me", "GET")).toHaveLength(1);
    await submit('[aria-label="Earlier staff change"] input[name=code]', demoMfaCode);
  }
  expect(requests(contact, "POST")).toHaveLength(2);
  expect(requests(proof, "POST")).toHaveLength(step === "proof" ? 2 : 1);
  expectSignedOut();
});

it("revalidates the current workspace when a closed form receives a late denial", async () => {
  const delayed = deferred();
  await openCase({ me: revokedSession(), post: delayed.wait });
  await clickButton("Remind reporter");
  await submit("#case-outreach-reason", reason);
  expect(requests(remind, "POST")).toHaveLength(1);
  await clickButton("Audit log");
  await clickButton("Case coordination");
  await clickButton(caseID);
  expect(container.textContent).toContain(caseDetail.description);
  await delayed.reply(failed(403, "ACCESS_DENIED"));
  expectSignedOut();
});

it("clears the whole case and revalidates the session after losing access on a write", async () => {
  await openCase({
    me: revokedSession(),
    read: () => Response.json({ ...stalled, messages: [{ ...reminder, reply: "need_help" }] }),
    post: () => failed(403, "ACCESS_DENIED"),
  });
  expect(find(panel).textContent).toContain("Replied asking for help.");
  await clickButton("Remind current assignee");
  await submit("#case-outreach-reason", reason);
  expect(requests(remind, "POST")).toHaveLength(1);
  expectSignedOut();
});

it.each(["write", "proof"])("keeps the active case after a CSRF failure during %s", async (step) => {
  const csrfFailure = () => failed(403, "CSRF_INVALID");
  await openCase({ me: revokedSession(), post: csrfFailure, stepUp: step === "proof" ? csrfFailure : undefined });
  await clickButton("Contact reporter");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  await submit("#case-outreach-code", demoMfaCode);
  expect(find(panel).textContent).toContain("session could not be verified");
  expect(requests(contact, "POST")).toHaveLength(step === "proof" ? 0 : 1);
  expect(requests("/me", "GET")).toHaveLength(1);
});

it("clears a private reply on lost staff access during contact verification but allows an invalid code to be corrected", async () => {
  let allowed = true;
  await openCase({
    me: revokedSession(),
    read: () => Response.json({ ...stalled, messages: [{ ...reminder, reply: "need_help" }] }),
    stepUp: () => (allowed ? failed(401, "STAFF_MFA_INVALID") : failed(403, "ACCESS_DENIED")),
  });
  await clickButton("Contact current assignee");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  await submit("#case-outreach-code", demoMfaCode);
  expect(find(panel).textContent).toContain("Replied asking for help.");
  expect(find(panel).textContent).toContain("verification code could not be accepted");

  allowed = false;
  await submit("#case-outreach-code", demoMfaCode);
  expect(requests(proof, "POST")).toHaveLength(2);
  expect(requests(contact, "POST")).toHaveLength(0);
  expectSignedOut();
});

it("retains the unresolved write only within the revalidated session when retry proof is denied", async () => {
  let verified = false;
  let attempts = 0;
  await openCase({
    read: () => (verified ? noStalledTask() : Response.json({ ...stalled, messages: [{ ...reminder, reply: "need_help" }] })),
    stepUp: () => (verified ? failed(403, "ACCESS_DENIED") : new Response(null, { status: 204 })),
    post: () => (++attempts === 1 ? failed(503, "SERVER_UNAVAILABLE") : failed(403, "STAFF_STEP_UP_REQUIRED")),
  });
  await clickButton("Contact current assignee");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  await submit("#case-outreach-code", demoMfaCode);
  verified = true;
  await clickButton("Retry this change");
  expect(requests("/me", "GET")).toHaveLength(1);
  expect(find(panel).textContent).toContain("Replied asking for help.");
  await submit("#case-outreach-code", demoMfaCode);
  expect(requests(contact, "POST")).toHaveLength(2);
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(container.textContent).not.toContain("Replied asking for help.");
  expect(container.querySelector(panel)).toBeNull();
  expect(container.textContent).toContain("Retry earlier change");
  expect(container.textContent).not.toContain(reason);
});

it("revalidates an expired session and clears private case details", async () => {
  let expired = false;
  await openCase({
    me: () => (expired ? failed(401, "UNAUTHORIZED") : sessionResponse("moderator")),
    read: () => {
      expired = true;
      return failed(401, "UNAUTHORIZED");
    },
  });
  expectSignedOut();
});

it("requires a matching case version and drops a previous reply when the scope check fails", async () => {
  const reads = [
    Response.json({ ...stalled, version: 5 }),
    Response.json({ ...stalled, messages: [{ ...reminder, reply: "need_help" }] }),
    failed(403, "ACCESS_DENIED"),
  ];
  await openCase({ me: revokedSession(), read: () => reads.shift() ?? noStalledTask() });
  expect(container.textContent).toContain("The case changed.");
  expect(container.querySelector(panel)).toBeNull();
  await clickButton("Refresh case");
  expect(find(panel).textContent).toContain("Replied asking for help.");
  await clickButton("Refresh case");
  expectSignedOut();
});

it("withholds both templates when the inbox status is incomplete or temporarily unavailable", async () => {
  const reads = [Response.json({ ...stalled, messages: null }), failed(503, "SERVER_UNAVAILABLE")];
  await openCase({ read: () => reads.shift() ?? Response.json(stalled) });
  expect(container.textContent).toContain("follow-up status is incomplete");
  expect(container.querySelector(panel)).toBeNull();
  await clickButton("Refresh case");
  expect(container.textContent).toContain("Could not check the private inbox.");
  expect(container.querySelector(panel)).toBeNull();
  await clickButton("Refresh case");
  expect(find(panel).textContent).toContain("Remind reporter");
});

it("cancels the contact proof on departure even when verification succeeds late", async () => {
  const verification = deferred();
  await openCase({ stepUp: verification.wait });
  await clickButton("Contact reporter");
  find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
  await submit("#case-outreach-code", demoMfaCode);
  await clickButton("Audit log");
  expect(requests(proof, "POST")[0].signal?.aborted).toBe(true);
  await verification.reply(new Response(null, { status: 204 }));
  expect(requests(contact, "POST")).toHaveLength(0);
  expect(container.querySelector(panel)).toBeNull();
});

it.each(["read", "write", "proof"])("ignores an access denial for an old %s after sign-out", async (step) => {
  const delayed = deferred();
  await openCase({ read: step === "read" ? delayed.wait : undefined, post: delayed.wait, stepUp: delayed.wait });
  if (step === "write") {
    await clickButton("Remind reporter");
    await submit("#case-outreach-reason", reason);
    expect(requests(remind, "POST")).toHaveLength(1);
  } else if (step === "proof") {
    await clickButton("Contact reporter");
    find<HTMLTextAreaElement>("#case-outreach-reason").value = reason;
    await submit("#case-outreach-code", demoMfaCode);
    expect(requests(proof, "POST")).toHaveLength(1);
  }
  expect(requests(outreach, "GET")).toHaveLength(1);
  await clickButton("Sign out");
  await delayed.reply(failed(403, "ACCESS_DENIED"));
  expect(requests("/me", "GET")).toHaveLength(1);
  expect(container.querySelector("#staff-email")).not.toBeNull();
  expect(container.textContent).not.toContain(caseDetail.description);
});

it.each(["open", "completed", "cancelled"])("skips the stalled task lookup for %s cases", async (status) => {
  await openCase({ status });
  expect(requests(outreach, "GET")).toHaveLength(0);
  expect(container.querySelector(panel)).toBeNull();
});
