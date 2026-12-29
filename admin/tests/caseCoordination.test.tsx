import { act } from "react";
import { expect, it, vi } from "vitest";
import {
  caseDetail,
  caseID,
  clickButton,
  container,
  demoMfaCode,
  demoRegion,
  demoRegionId,
  demoSessionCsrf,
  expectPost,
  fetchMock,
  find,
  noStalledTask,
  page,
  renderConsole,
  requests,
  sessionResponse,
  submit,
} from "./staffFixtures";

const mainCaseID = "00000000-0000-4000-8000-000000000020";
it("submits a concrete handover with fresh proof and replays the same version and key after a lost response", async () => {
  let attempts = 0;
  const path = `/cases/${caseID}`;
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/cases") return page([{ ...caseDetail, assigned: true, review_pending: attempts === 0 }]);
    if (url === `/api/v1/admin${path}`)
      return Response.json(
        attempts > 1
          ? { ...caseDetail, status: "completed", version: 5, assignment: null, outcome: "handed_over", outcome_note: "DEMO handover", review_requests: [] }
          : caseDetail,
      );
    if (url === `/api/v1/admin${path}/events`) return page([]);
    if (url === `/api/v1/admin${path}/outreach`) return noStalledTask();
    if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
    if (url === `/api/v1/admin${path}/complete`) {
      attempts++;
      if (attempts === 1) throw new TypeError("DEMO lost response");
      return Response.json({});
    }
    throw new Error(`Unexpected request ${url}`);
  });
  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  expect(container.textContent).toContain("DEMO review note");
  await clickButton("Complete case");
  find<HTMLSelectElement>("[name=outcome]").value = "handed_over";
  find<HTMLTextAreaElement>("[name=outcome_note]").value = "DEMO handover";
  find<HTMLTextAreaElement>("#case-action-reason").value = "DEMO coordination confirmed";
  await submit("#case-action-code", demoMfaCode);
  await clickButton("Retry this change");
  const saves = requests(`${path}/complete`, "POST");
  expect(saves).toHaveLength(2);
  const headers = saves.map((r) => new Headers(r.headers));
  expect(headers[0].get("Idempotency-Key")).toBeTruthy();
  expect(headers[1].get("Idempotency-Key")).toBe(headers[0].get("Idempotency-Key"));
  for (const request of saves) {
    expect(new Headers(request.headers).get("If-Match")).toBe('"4"');
    expect(new Headers(request.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
    expect(JSON.parse(String(request.body))).toEqual({ outcome: "handed_over", outcome_note: "DEMO handover", reason: "DEMO coordination confirmed" });
  }
  expect(container.textContent).toContain("handed over");
  expect(container.textContent).not.toContain("DEMO review note");
});

it("merges only after comparing two scoped cases and sends both displayed versions", async () => {
  const path = `/cases/${caseID}`;
  const target = { ...caseDetail, id: mainCaseID, version: 12, description: "DEMO main record" };
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/cases") return page([{ ...caseDetail, assigned: true }]);
    if (url === `/api/v1/admin${path}`) return Response.json(caseDetail);
    if (url === `/api/v1/admin${path}/events`) return page([]);
    if (url === `/api/v1/admin${path}/outreach`) return noStalledTask();
    if (url === `/api/v1/admin${path}/compare`) return Response.json({ source: { ...caseDetail, version: 7 }, target });
    if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
    if (url === `/api/v1/admin${path}/merge`) return Response.json({ error: { code: "VERSION_CONFLICT" } }, { status: 409 });
    throw new Error(`Unexpected request ${url}`);
  });
  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  await clickButton("Compare duplicates");
  find<HTMLInputElement>("[name=target_case_id]").value = mainCaseID;
  await submit("#case-compare-reason", "DEMO nearby incident");
  expect(container.textContent).toContain("DEMO main record");
  const [compare] = requests(`${path}/compare`, "POST");
  expect(new Headers(compare.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(requests(`${path}/merge`, "POST")).toHaveLength(0);
  find<HTMLTextAreaElement>("#case-merge-reason").value = "DEMO confirmed duplicate";
  await submit("#case-merge-code", demoMfaCode);
  const [merge] = requests(`${path}/merge`, "POST");
  expect(new Headers(merge.headers).get("If-Match")).toBe('"7"');
  expect(JSON.parse(String(merge.body))).toEqual({ reason: "DEMO confirmed duplicate", target_case_id: mainCaseID, target_version: 12 });
  expect(container.textContent).toContain("The case changed");
});

it("opens private chat only with an operational reason, pages with CSRF, and clears text on close", async () => {
  const path = `/cases/${caseID}`;
  const reporterID = "00000000-0000-4000-8000-000000000123";
  const chatCalls: number[] = [];
  const body = { reason: "DEMO review a complaint" };
  const firstMessage = "DEMO first private message";
  const secondMessage = "<b>DEMO second private message</b>";
  const message = { id: "demo-message", sender_id: reporterID, sent_at: "2026-11-24T04:00:00Z" };

  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/cases") return page([{ ...caseDetail, assigned: true }]);
    if (url === `/api/v1/admin${path}`) return Response.json({ ...caseDetail, reporter_id: reporterID });
    if (url === `/api/v1/admin${path}/events`) return page([]);
    if (url === `/api/v1/admin${path}/outreach`) return noStalledTask();
    if (url === `/api/v1/admin${path}/messages/access`) {
      chatCalls.push(fetchMock.mock.calls.length - 1);
      if (chatCalls.length === 1)
        return Response.json({ items: [{ ...message, plain_text: firstMessage }], next_cursor: "more", after_cursor: "demo-chat-cursor" });
      if (chatCalls.length === 2)
        return Response.json({ items: [{ ...message, plain_text: secondMessage }], next_cursor: null, after_cursor: "demo-end-cursor" });
      return Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 });
    }
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  expect(chatCalls).toHaveLength(0);
  await submit("#case-chat-reason", "   ");
  expect(chatCalls).toHaveLength(0);
  expect(container.textContent).toContain("Enter an operational reason");

  await submit("#case-chat-reason", body.reason);
  expectPost(chatCalls[0], `${path}/messages/access`, demoSessionCsrf, body);
  expect(container.textContent).toContain(firstMessage);

  await clickButton("Next chat page");
  expectPost(chatCalls[1], `${path}/messages/access`, demoSessionCsrf, { ...body, after_cursor: "demo-chat-cursor" });
  expect(container.textContent).toContain(secondMessage);
  expect(window.location.hash).toBe(`#cases?case_id=${caseID}`);
  expect(find(".case-chat-message").children).toHaveLength(0);
  expect(container.textContent).not.toContain(firstMessage);

  await clickButton("Close chat");
  expect(container.textContent).not.toContain(secondMessage);
  expect(find<HTMLTextAreaElement>("#case-chat-reason").value).toBe("");

  await submit("#case-chat-reason", body.reason);
  expectPost(chatCalls[2], `${path}/messages/access`, demoSessionCsrf, body);
  expect(container.textContent).toContain("Your current staff access does not allow this request.");
  expect(container.querySelector(".case-chat-message")).toBeNull();
});

it("opens a scoped operator case and requires fresh proof before job requeue", async () => {
  const at = "2026-11-24T04:00:00Z";
  const jobID = "00000000-0000-4000-8000-000000000456";
  const jobPath = `/jobs/${jobID}/requeue`;
  const casePath = `/cases/${caseID}`;
  const commands: number[] = [];
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/operator-tasks")
      return page([{ id: "demo-task", region_id: demoRegionId, kind: "no_candidates", case_id: caseID, created_at: at, due_at: null, state: "open" }]);
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/cases") return page([]);
    if (url === `/api/v1/admin${casePath}`) return Response.json(caseDetail);
    if (url === `/api/v1/admin${casePath}/events`) return page([]);
    if (url === `/api/v1/admin${casePath}/outreach`) return noStalledTask();
    if (url === "/api/v1/admin/operations")
      return Response.json({
        failed_jobs: 1,
        undelivered_notifications: 1,
        oldest_pending_job_due_at: null,
        notification_backlog: { observed_at: at, due_jobs: 0, oldest_overdue_seconds: 0, warning_jobs: 20, warning_seconds: 60, warning: false },
      });
    if (url === "/api/v1/admin/jobs")
      return page([
        { id: jobID, region_id: demoRegionId, kind: "notification_delivery", state: "failed", attempts: 5, due_at: at, last_safe_error: "TRANSIENT" },
      ]);
    if (url === "/api/v1/admin/auth/step-up") {
      commands.push(fetchMock.mock.calls.length - 1);
      return new Response(null, { status: 204 });
    }
    if (url === `/api/v1/admin${jobPath}`) {
      commands.push(fetchMock.mock.calls.length - 1);
      return Response.json({ error: { code: "JOB_NOT_RETRYABLE" } }, { status: 409 });
    }
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Operations");
  expect(container.textContent).toContain("no candidates");
  await clickButton(`Open case ${caseID}`);
  expect(window.location.hash).toBe(`#cases?case_id=${caseID}`);
  expect(container.querySelector('[aria-label="Case detail"]')).not.toBeNull();
  expect(container.textContent).not.toContain("Request case removal");

  await act(async () => window.history.back());
  expect(window.history.state).toEqual({ staffPanel: "operations" });
  expect(container.querySelector('[aria-label="Case detail"]')).toBeNull();
  expect(container.textContent).toContain("no candidates");
  await act(async () => window.history.forward());
  expect(requests(casePath, "GET")).toHaveLength(2);
  expect(container.querySelector('[aria-label="Case detail"]')).not.toBeNull();

  await clickButton("Operations");
  expect(window.location.hash).not.toContain(caseID);
  await clickButton("Delivery jobs");
  await clickButton("Review retry");
  expect(commands).toHaveLength(0);
  const reason = container.querySelector<HTMLTextAreaElement>("#job-requeue-reason");
  if (!reason) throw new Error("Expected a reason input for the operator action");
  reason.value = "Verified this synthetic delivery failure";
  await submit("#retry-job-code", demoMfaCode);
  expect(commands).toHaveLength(2);
  expectPost(commands[0], "/auth/step-up", demoSessionCsrf, { code: demoMfaCode });
  expectPost(commands[1], jobPath, demoSessionCsrf, { reason: reason.value });
  expect(new Headers(fetchMock.mock.calls[commands[1]][1]?.headers).get("Idempotency-Key")).toBeTruthy();
  expect(container.textContent).toContain("This job cannot be requeued");
});

it("keeps case photos private until an explicit scoped review and releases its blob on close", async () => {
  const photoId = "00000000-0000-4000-8000-000000000789";
  const mediaPath = `/media/${photoId}`;
  const photoToken = "a".repeat(43);
  const streams: number[] = [];
  const commands: number[] = [];
  const create = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:staff-photo-fixture");
  const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  try {
    fetchMock.mockImplementation(async (url) => {
      if (url === "/api/v1/admin/me") return sessionResponse("moderator");
      if (url === "/api/v1/admin/audit") return page([]);
      if (url === "/api/v1/admin/regions") return page([demoRegion]);
      if (url === "/api/v1/admin/cases") return page([{ ...caseDetail, assigned: true }]);
      if (url === `/api/v1/admin/cases/${caseID}`)
        return Response.json({ ...caseDetail, media: [{ id: photoId, processing_state: "ready", moderation_state: "pending", sensitivity: "unknown" }] });
      if (url === `/api/v1/admin/cases/${caseID}/events`) return page([]);
      if (url === `/api/v1/admin/cases/${caseID}/outreach`) return noStalledTask();
      if (url === "/api/v1/admin/auth/step-up") {
        commands.push(fetchMock.mock.calls.length - 1);
        return new Response(null, { status: 204 });
      }
      if (url === `/api/v1/admin${mediaPath}/access`) {
        commands.push(fetchMock.mock.calls.length - 1);
        return Response.json({
          media_id: photoId,
          stream_grant: photoToken,
          content_type: "image/jpeg",
          expires_at: new Date(Date.now() + 30000).toISOString(),
        });
      }
      if (url === `/api/v1/admin${mediaPath}/stream`) {
        streams.push(fetchMock.mock.calls.length - 1);
        return new Response(new Uint8Array([0xff, 0xd8, 0xff, 0xd9]), { headers: { "Content-Type": "image/jpeg" } });
      }
      throw new Error(`Unexpected request ${url}`);
    });

    await renderConsole();
    await clickButton("Case coordination");
    await clickButton(caseID);
    await clickButton("Review processed photo");
    expect(commands).toHaveLength(0);
    expect(streams).toHaveLength(0);
    const reason = container.querySelector<HTMLTextAreaElement>("#staff-photo-reason");
    if (!reason) throw new Error("Expected a moderation reason");
    reason.value = "Verify a synthetic media report";
    await submit("#staff-photo-code", demoMfaCode);
    expectPost(commands[0], "/auth/step-up", demoSessionCsrf, { code: demoMfaCode });
    expectPost(commands[1], `${mediaPath}/access`, demoSessionCsrf, { rendition: "processed", reason: reason.value });
    expect(new Headers(fetchMock.mock.calls[streams[0]][1]?.headers).get("X-Staff-Media-Grant")).toBe(photoToken);
    expect(create).toHaveBeenCalledTimes(1);
    expect(window.location.hash).toBe(`#cases?case_id=${caseID}`);
    expect(container.querySelector('[alt="Private case attachment"]')).not.toBeNull();
    await clickButton("Close photo review");
    expect(revoke).toHaveBeenCalledWith("blob:staff-photo-fixture");
    expect(container.querySelector('[alt="Private case attachment"]')).toBeNull();
  } finally {
    create.mockRestore();
    revoke.mockRestore();
  }
});
