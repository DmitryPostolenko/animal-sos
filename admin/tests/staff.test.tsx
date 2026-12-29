import { act } from "react";
import { expect, it } from "vitest";
import { AccountDeletionPage, DeletionHelp } from "../src/public/AccountDeletionPage";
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
  responderId,
  root,
  sessionResponse,
  submit,
} from "./staffFixtures";

const demoEmail = "demo-staff@example.invalid";
const demoEmailCode = "123456";
const demoRejectedMfaCode = "000000";
const demoChallengeId = "demo-challenge";
const demoEmailCsrf = "demo-email-csrf";
const demoPendingCsrf = "demo-pending-csrf";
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

const secondRegionId = "00000000-0000-4000-8000-000000000002";
const demoContactId = "00000000-0000-4000-8000-000000000003";
const demoContact = {
  id: demoContactId,
  region_id: demoRegionId,
  category: "veterinary_care",
  capabilities: ["veterinary_care"],
  organization_name: "DEMO organization",
  name: "DEMO directory contact",
  phone: null,
  url: "https://directory.example.invalid",
  hours: demoRegion.operator_hours,
  verified_at: "2024-11-20T10:00:00Z",
  expires_at: "2025-11-20T10:00:00Z",
  verification_status: "expired",
  is_demo: true,
};

it("paginates regions and retries an unconfirmed region change with the original command and key", async () => {
  const regionPath = `/regions/${secondRegionId}`;
  const secondRegion = { ...demoRegion, id: secondRegionId, name: "DEMO second region" };
  let attempts = 0;
  fetchMock.mockImplementation(async (url, request) => {
    if (url === "/api/v1/admin/me") return sessionResponse("admin");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/regions") return page([demoRegion], "demo-next");
    if (url === "/api/v1/admin/regions?cursor=demo-next") return page([secondRegion]);
    if (url === "/api/v1/admin/auth/step-up") return Response.json({ expires_at: new Date(Date.now() + 60_000).toISOString() });
    if (url === `/api/v1/admin${regionPath}` && request?.method === "PATCH") {
      attempts++;
      if (attempts === 1) throw new TypeError("Synthetic lost response");
      return Response.json({ ...secondRegion, enabled: false, public_grid_m: 750 });
    }
    throw new Error(`Unexpected admin URL ${url}`);
  });

  await renderConsole();
  await clickButton("Regions");
  expect(container.textContent).toContain("DEMO test region");
  expect(container.textContent).toContain("Monday 09:00–17:00");
  await clickButton("Next page");
  expect(container.textContent).toContain("DEMO second region");
  expect(container.textContent).not.toContain("DEMO test region");
  await clickButton("Edit region DEMO second region");
  find<HTMLInputElement>("[name=enabled]").checked = false;
  find<HTMLInputElement>("#region-grid").value = "750";
  find<HTMLTextAreaElement>("#region-hours").value = "1 09:00 17:00\n2 10:00 16:00";
  find<HTMLTextAreaElement>("#region-reason").value = "DEMO review of coverage";
  await submit("#region-code", demoMfaCode);

  expect(container.querySelector('[role="alert"]')?.textContent).toContain("The save could not be confirmed");
  const [stepUp] = requests("/auth/step-up", "POST");
  expect(stepUp.body).toBe(JSON.stringify({ code: demoMfaCode }));
  expect(new Headers(stepUp.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  const [initial] = requests(regionPath, "PATCH");
  expect(JSON.parse(String(initial.body))).toEqual({
    enabled: false,
    operator_hours: [
      { day_of_week: 1, opens_at: "09:00", closes_at: "17:00" },
      { day_of_week: 2, opens_at: "10:00", closes_at: "16:00" },
    ],
    public_grid_m: 750,
    reason: "DEMO review of coverage",
  });
  const key = new Headers(initial.headers).get("Idempotency-Key");
  expect(key).toMatch(/^[A-Za-z0-9_-]{16,128}$/);

  await clickButton("Retry this change");
  const [, retried] = requests(regionPath, "PATCH");
  expect(retried.body).toBe(initial.body);
  expect(new Headers(retried.headers).get("Idempotency-Key")).toBe(key);
  expect(new Headers(retried.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  expect(container.textContent).toContain("Region updated.");
});

it("limits regional controls for a moderator and verifies contact edits and confirmed removal", async () => {
  const contactPath = `/contacts/${demoContactId}`;
  const verifiedAt = "2025-11-21T10:00:00Z";
  const expiresAt = "2030-11-21T10:00:00Z";
  let contact = demoContact;
  let removed = false;
  fetchMock.mockImplementation(async (url, request) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/contacts") return page(removed ? [] : [contact]);
    if (url === `/api/v1/admin${contactPath}` && request?.method === "PATCH") {
      contact = { ...demoContact, name: "DEMO edited contact", verified_at: verifiedAt, expires_at: expiresAt, verification_status: "current" };
      return Response.json(contact);
    }
    if (url === "/api/v1/admin/auth/step-up") {
      return request?.body === JSON.stringify({ code: demoMfaCode })
        ? Response.json({ expires_at: new Date(Date.now() + 60_000).toISOString() })
        : Response.json({ error: { code: "STAFF_MFA_INVALID" } }, { status: 401 });
    }
    if (url === `/api/v1/admin${contactPath}` && request?.method === "DELETE") {
      removed = true;
      return new Response(null, { status: 204 });
    }
    throw new Error(`Unexpected admin URL ${url}`);
  });

  await renderConsole();
  await clickButton("Regions");
  expect(container.textContent).toContain("DEMO test region");
  const regionButtons = Array.from(find("#regions-heading").parentElement?.querySelectorAll("button") ?? [], (button) => button.textContent);
  expect(regionButtons.every((label) => !label.includes("Add region") && !label.includes("Edit region"))).toBe(true);

  await clickButton("Regional contacts");
  expect(container.textContent).toContain("Expired verification");
  expect(container.textContent).toContain("DEMO · excluded from the public directory");
  await clickButton("Add contact");
  const availableRegions = Array.from(find<HTMLSelectElement>("#contact-region").options, (option) => option.value);
  expect(availableRegions).toEqual(["", demoRegionId]);
  await clickButton("Cancel");

  await clickButton("Edit contact DEMO directory contact");
  find<HTMLInputElement>("#contact-name").value = "DEMO edited contact";
  await submit("#contact-reason", "DEMO revised directory listing");
  expect(container.querySelector('[role="alert"]')?.textContent).toContain("newer actual verification time");
  expect(requests(contactPath, "PATCH")).toHaveLength(0);
  find<HTMLInputElement>("#contact-verified-at").value = verifiedAt;
  find<HTMLInputElement>("#contact-expires-at").value = expiresAt;
  find<HTMLInputElement>("#contact-url").value = "https://directory.example.invalid/?demo=value";
  await submit("#contact-reason", "DEMO revised directory listing");
  expect(container.querySelector('[role="alert"]')?.textContent).toContain("without credentials, a query string, or a fragment");
  expect(requests(contactPath, "PATCH")).toHaveLength(0);
  find<HTMLInputElement>("#contact-url").value = demoContact.url;
  await submit("#contact-reason", "DEMO revised directory listing");
  const [edit] = requests(contactPath, "PATCH");
  expect(JSON.parse(String(edit.body))).toEqual({
    name: "DEMO edited contact",
    verified_at: verifiedAt,
    expires_at: expiresAt,
    reason: "DEMO revised directory listing",
  });
  expect(new Headers(edit.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);

  await clickButton("Remove contact DEMO edited contact");
  await submit("#contact-remove-reason", "DEMO listing retired");
  expect(requests(contactPath, "DELETE")).toHaveLength(0);
  find<HTMLInputElement>("[name=confirm]").checked = true;
  await submit("#contact-remove-code", demoRejectedMfaCode);
  expect(container.querySelector('[role="alert"]')?.textContent).toContain("Try a fresh code");
  expect(find<HTMLInputElement>("#contact-remove-code").value).toBe("");
  expect(requests(contactPath, "DELETE")).toHaveLength(0);
  await submit("#contact-remove-code", demoMfaCode);
  const [remove] = requests(contactPath, "DELETE");
  expect(JSON.parse(String(remove.body))).toEqual({ confirm: true, reason: "DEMO listing retired" });
  expect(new Headers(remove.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(container.textContent).toContain("Contact removed.");
  expect(container.textContent).toContain("No contacts found.");
});

const proposalId = "62054d3d-eff9-4dce-ad2a-5cdc164e9750";
const responderPath = `/responders/${responderId}`;
const verificationContact = "demo-responder@example.invalid";
const responderItem = {
  id: responderId,
  region_id: demoRegionId,
  verification_status: "pending_review",
  requested_capabilities: ["basic_assistance", "transport"],
  updated_at: "2026-11-24T10:00:00Z",
};
const responderDetail = {
  ...responderItem,
  display_name: "DEMO Responder",
  organization_name: null,
  area_center: null,
  radius_m: null,
  availability: "available",
  approved_capabilities: [],
  requested_area: { id: proposalId, area_center: { lat: 0, lon: 0 }, radius_m: 3000 },
};

it("keeps contact disclosure separate and retries an unconfirmed decision for the exact area proposal", async () => {
  let decisionAttempts = 0;
  const approved = {
    ...responderDetail,
    verification_status: "approved",
    approved_capabilities: ["basic_assistance"],
    area_center: responderDetail.requested_area.area_center,
    radius_m: responderDetail.requested_area.radius_m,
    requested_area: null,
  };
  fetchMock.mockImplementation(async (url, request) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/responders") {
      return page([{ ...responderItem, verification_status: decisionAttempts > 1 ? "approved" : "pending_review", area_review_pending: decisionAttempts < 2 }]);
    }
    if (url === `/api/v1/admin${responderPath}`) return Response.json(decisionAttempts > 1 ? approved : responderDetail);
    if (url === "/api/v1/admin/auth/step-up") return Response.json({ expires_at: new Date(Date.now() + 60_000).toISOString() });
    if (url === `/api/v1/admin${responderPath}/contact`) return Response.json({ type: "email", value: verificationContact });
    if (url === `/api/v1/admin${responderPath}/review` && request?.method === "POST") {
      decisionAttempts++;
      if (decisionAttempts === 1) throw new TypeError("Synthetic lost response");
      return Response.json({ responder: approved });
    }
    throw new Error(`Unexpected admin URL ${url}`);
  });

  await renderConsole();
  await clickButton("Responder verification");
  expect(requests(responderPath, "GET")).toHaveLength(0);
  await act(async () => find<HTMLButtonElement>('[aria-labelledby="responders-heading"] li button').click());
  expect(container.textContent).toContain("DEMO Responder");
  expect(container.textContent).not.toContain(verificationContact);
  expect(requests(`${responderPath}/contact`, "POST")).toHaveLength(0);

  await clickButton("Request verification contact");
  await submit("#responder-contact-code", demoMfaCode);
  expect(container.textContent).toContain(verificationContact);
  const disclosures = requests(`${responderPath}/contact`, "POST");
  expect(disclosures).toHaveLength(1);
  expect(new Headers(disclosures[0].headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(JSON.parse(String(disclosures[0].body))).toEqual({ reason: "Contact for responder application verification" });

  await clickButton("Approve verification");
  expect(container.textContent).not.toContain(verificationContact);
  await act(async () => find<HTMLInputElement>('input[name="capability"][value="basic_assistance"]').click());
  find<HTMLTextAreaElement>("#responder-review-reason").value = "DEMO Verified basic assistance";
  await submit("#responder-review-code", demoMfaCode);
  expect(container.textContent).toContain("The save could not be confirmed");
  await clickButton("Retry this change");
  expect(container.textContent).toContain("Verification decision saved.");
  const decisions = requests(`${responderPath}/review`, "POST");
  expect(decisions).toHaveLength(2);
  expect(requests("/auth/step-up", "POST")).toHaveLength(2);
  expect(JSON.parse(String(decisions[0].body))).toEqual({
    outcome: "approved",
    reason: "DEMO Verified basic assistance",
    approved_capabilities: ["basic_assistance"],
    approved_area_request_id: proposalId,
  });
  expect(decisions[0].body).toBe(decisions[1].body);
  const firstHeaders = new Headers(decisions[0].headers);
  expect(firstHeaders.get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(firstHeaders.get("Idempotency-Key")).toBeTruthy();
  expect(new Headers(decisions[1].headers).get("Idempotency-Key")).toBe(firstHeaders.get("Idempotency-Key"));
  expect(find('[aria-labelledby="responder-detail-heading"]').textContent).not.toContain("Request verification contact");
});

it.each(["pending_review", "approved"])("reviews wildlife capability for a %s responder with an existing service area", async (status) => {
  const initialReview = status === "pending_review";
  const detail = {
    ...responderDetail,
    verification_status: status,
    requested_capabilities: ["wildlife_handling"],
    area_center: responderDetail.requested_area.area_center,
    radius_m: 2000,
  };
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/responders") return page([{ ...detail, area_review_pending: true }]);
    if (url === `/api/v1/admin${responderPath}`) return Response.json(detail);
    if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
    if (url === `/api/v1/admin${responderPath}/review`) return Response.json({});
    throw new Error(`Unexpected admin URL ${url}`);
  });

  await renderConsole();
  await clickButton("Responder verification");
  await clickButton(`View application ${responderId}`);
  await clickButton("Approve verification");
  await act(async () => find<HTMLInputElement>('input[value="wildlife_handling"]').click());
  const area = find<HTMLInputElement>('input[name="approve_area"]');
  expect(area.checked).toBe(false);
  expect(area.required).toBe(initialReview);
  find<HTMLTextAreaElement>("#responder-review-reason").value = "DEMO wildlife capability verified";
  if (initialReview) {
    await submit("#responder-review-code", demoMfaCode);
    expect(area.validity.valueMissing).toBe(true);
    expect(requests("/auth/step-up", "POST")).toHaveLength(0);
    expect(requests(`${responderPath}/review`, "POST")).toHaveLength(0);
    await act(async () => area.click());
  }
  await submit("#responder-review-code", demoMfaCode);
  const decisions = requests(`${responderPath}/review`, "POST");
  expect(decisions).toHaveLength(1);
  expect(JSON.parse(String(decisions[0].body))).toEqual({
    outcome: "approved",
    reason: "DEMO wildlife capability verified",
    approved_capabilities: ["wildlife_handling"],
    ...(initialReview ? { approved_area_request_id: proposalId } : {}),
  });
});

it("closes a disclosed contact when leaving the responder workspace", async () => {
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("admin");
    if (url === "/api/v1/admin/audit") return page([]);
    if (url === "/api/v1/admin/responders") return page([{ ...responderItem, area_review_pending: true }]);
    if (url === `/api/v1/admin${responderPath}`) return Response.json(responderDetail);
    if (url === "/api/v1/admin/auth/step-up") return Response.json({ expires_at: new Date(Date.now() + 60_000).toISOString() });
    if (url === `/api/v1/admin${responderPath}/contact`) return Response.json({ type: "email", value: verificationContact });
    throw new Error(`Unexpected admin URL ${url}`);
  });

  await renderConsole();
  await clickButton("Responder verification");
  await act(async () => find<HTMLButtonElement>('[aria-labelledby="responders-heading"] li button').click());
  await clickButton("Request verification contact");
  await submit("#responder-contact-code", demoMfaCode);
  expect(container.textContent).toContain(verificationContact);
  await clickButton("Audit log");
  expect(container.textContent).not.toContain(verificationContact);
  await clickButton("Responder verification");
  expect(container.textContent).not.toContain(verificationContact);
});

const reportId = "00000000-0000-4000-8000-000000000810";
const appealId = "00000000-0000-4000-8000-000000000811";
const reportedUserId = "00000000-0000-4000-8000-000000000812";
const reportedPhotoId = "00000000-0000-4000-8000-000000000813";
const reportedMessageId = "00000000-0000-4000-8000-000000000814";
const reportPath = `/reports/${reportId}`;
const reportSummary = {
  id: reportId,
  status: "pending_review",
  target_type: "case",
  target_id: caseID,
  category: "personal_data",
  region_id: demoRegionId,
  created_at: "2026-11-24T04:00:00Z",
  appeal_status: null,
};
const moderationReason = "Reviewed synthetic moderation evidence";

function moderatorRequest(url: RequestInfo | URL) {
  if (url === "/api/v1/admin/me") return sessionResponse("moderator");
  if (url === "/api/v1/admin/audit") return page([]);
  if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
}

it("filters and paginates report metadata and opens explanations only through scoped detail", async () => {
  const explanation = "<img src=demo> Synthetic private report";
  const filtered = `/reports?region_id=${demoRegionId}&status=resolved&target_type=case&appeal_status=pending_review`;
  fetchMock.mockImplementation(async (url) => {
    const session = moderatorRequest(url);
    if (session) return session;
    if (url === "/api/v1/admin/reports") return page([{ ...reportSummary, explanation }]);
    if (url === `/api/v1/admin${filtered}`) return page([], "demo-cursor");
    if (url === `/api/v1/admin${filtered}&cursor=demo-cursor`) return page([reportSummary]);
    if (url === `/api/v1/admin${reportPath}`) {
      return Response.json({ ...reportSummary, reporter_id: "demo-reporter", explanation, appeal: null });
    }
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Moderation");
  expect(container.textContent).toContain("personal data");
  expect(container.textContent).not.toContain(explanation);
  expect(requests(reportPath, "GET")).toHaveLength(0);

  find<HTMLInputElement>("[name=region_id]").value = demoRegionId;
  find<HTMLSelectElement>("[name=status]").value = "resolved";
  find<HTMLSelectElement>("[name=target_type]").value = "case";
  find<HTMLSelectElement>("[name=appeal_status]").value = "pending_review";
  await clickButton("Filter reports");
  expect(requests(filtered, "GET")).toHaveLength(1);
  await clickButton("Next page");
  expect(requests(`${filtered}&cursor=demo-cursor`, "GET")).toHaveLength(1);

  await clickButton(reportId);
  expect(container.textContent).toContain(explanation);
  expect(container.querySelector("img")).toBeNull();
  expect(requests(`/cases/${caseID}`, "GET")).toHaveLength(0);
  await clickButton("Close report");
  expect(container.textContent).not.toContain(explanation);
});

it("confirms report and appeal decisions with current MFA and replays an unconfirmed decision with its original key", async () => {
  const decisionPath = `${reportPath}/decision`;
  const appealPath = `${reportPath}/appeal/decision`;
  const replyPath = `${reportPath}/reply`;
  let reportStatus = "pending_review";
  let appealStatus = "pending_review";
  fetchMock.mockImplementation(async (url) => {
    const session = moderatorRequest(url);
    if (session) return session;
    if (url === "/api/v1/admin/reports") return page([{ ...reportSummary, status: reportStatus }]);
    if (url === `/api/v1/admin${reportPath}`) {
      return Response.json({
        ...reportSummary,
        status: reportStatus,
        reporter_id: "demo-reporter",
        explanation: null,
        appeal:
          reportStatus === "resolved" ? { id: appealId, status: appealStatus, explanation: "Synthetic appeal", created_at: reportSummary.created_at } : null,
      });
    }
    if (url === `/api/v1/admin${decisionPath}`) {
      reportStatus = "resolved";
      if (requests(decisionPath, "POST").length === 1) throw new TypeError("Synthetic lost response");
      return Response.json({ status: reportStatus });
    }
    if (url === `/api/v1/admin${appealPath}`) {
      appealStatus = "resolved";
      return Response.json({ id: appealId, status: appealStatus });
    }
    if (url === `/api/v1/admin${replyPath}`) return new Response(null, { status: 202 });
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Moderation");
  await clickButton(reportId);
  await clickButton("Uphold report");
  expect(requests(decisionPath, "POST")).toHaveLength(0);
  find<HTMLTextAreaElement>("#report-command-reason").value = moderationReason;
  await submit("#report-command-code", demoMfaCode);
  await clickButton("Retry this change");
  const [original, retried] = requests(decisionPath, "POST");
  expect(JSON.parse(String(original.body))).toEqual({ action: "uphold", reason: moderationReason });
  expect(retried.body).toBe(original.body);
  const key = new Headers(original.headers).get("Idempotency-Key");
  expect(key).toBeTruthy();
  expect(new Headers(retried.headers).get("Idempotency-Key")).toBe(key);
  expect(new Headers(retried.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  expect(container.textContent).toContain("Report upheld.");
  expect(container.textContent).toContain("Synthetic appeal");

  await clickButton("Affirm report decision");
  find<HTMLTextAreaElement>("#report-command-reason").value = moderationReason;
  await submit("#report-command-code", demoMfaCode);
  expect(requests("/auth/step-up", "POST")).toHaveLength(2);
  expect(requests(appealPath, "POST")[0].body).toBe(JSON.stringify({ action: "affirm", reason: moderationReason }));
  expect(container.textContent).toContain("Report decision affirmed.");

  await clickButton("Reply: Review complete");
  expect(container.querySelector("#report-command-code")).toBeNull();
  await submit("#report-command-reason", moderationReason);
  expect(requests(replyPath, "POST")[0].body).toBe(JSON.stringify({ message_key: "reports.review_complete", reason: moderationReason }));
  expect(container.textContent).toContain("Reply queued for the reporter.");
});

it.each([
  { type: "case", id: caseID, label: "Hide case", actionPath: `/cases/${caseID}/moderation`, body: { action: "hide" }, version: '"7"' },
  { type: "message", id: reportedMessageId, label: "Remove message", actionPath: `/messages/${reportedMessageId}/moderation`, body: { action: "remove" } },
  { type: "user", id: reportedUserId, label: "Suspend account", actionPath: `/users/${reportedUserId}/status`, body: { status: "suspended" } },
])("uses the scoped $type moderation operation independently of report adjudication", async ({ type, id, label, actionPath, body, version }) => {
  const report = { ...reportSummary, target_type: type, target_id: id };
  const casePath = `/cases/${caseID}`;
  const userPath = `/users/${reportedUserId}`;
  let accountStatus = "active";
  fetchMock.mockImplementation(async (url) => {
    const session = moderatorRequest(url);
    if (session) return session;
    if (url === "/api/v1/admin/reports") return page([report]);
    if (url === `/api/v1/admin${reportPath}`) return Response.json({ ...report, reporter_id: "demo-reporter", explanation: null, appeal: null });
    if (url === `/api/v1/admin${casePath}`) {
      return Response.json({ status: "open", moderation_state: "normal", version: 7, private_landmark: "synthetic exact landmark" });
    }
    if (url === `/api/v1/admin${userPath}`) {
      return Response.json({
        status: accountStatus,
        display_name: "DEMO account",
        locale: "en",
        created_at: reportSummary.created_at,
        email: demoEmail,
      });
    }
    if (url === `/api/v1/admin${actionPath}`) {
      accountStatus = "suspended";
      return new Response(null, { status: 204 });
    }
    if (url === `/api/v1/admin${userPath}/warn`) return new Response(null, { status: 202 });
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Moderation");
  await clickButton(reportId);
  expect(requests(casePath, "GET")).toHaveLength(0);
  expect(requests(userPath, "GET")).toHaveLength(0);
  await clickButton(`Open reported ${type}`);
  expect(container.textContent).not.toContain("synthetic exact landmark");
  expect(container.textContent).not.toContain(demoEmail);
  if (type === "user") {
    expect(container.textContent).toContain("DEMO account");
    await clickButton("Send privacy warning");
    await submit("#user-moderation-reason", moderationReason);
    expect(requests(`${userPath}/warn`, "POST")[0].body).toBe(JSON.stringify({ message_key: "moderation.privacy_warning", reason: moderationReason }));
    expect(requests("/auth/step-up", "POST")).toHaveLength(0);
  }
  await clickButton(label);
  expect(requests(actionPath, "POST")).toHaveLength(0);
  if (type === "message") expect(container.textContent).toContain("This permanently removes the message from participant view.");
  find<HTMLTextAreaElement>(`#${type}-moderation-reason`).value = moderationReason;
  await submit(`#${type}-moderation-code`, demoMfaCode);
  const [command] = requests(actionPath, "POST");
  expect(command.body).toBe(JSON.stringify({ ...body, reason: moderationReason }));
  const headers = new Headers(command.headers);
  expect(headers.get("If-Match")).toBe(version ?? null);
  expect(headers.get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(headers.get("Idempotency-Key")).toBeTruthy();
  expect(requests(`${reportPath}/decision`, "POST")).toHaveLength(0);
  if (type === "user") expect(container.textContent).toContain("Restore account");
});

it("lists only photo metadata and requires an audited action for access or a moderation decision", async () => {
  const path = `/media/${reportedPhotoId}`;
  const item = {
    id: reportedPhotoId,
    case_id: caseID,
    region_id: demoRegionId,
    processing_state: "ready",
    moderation_state: "pending",
    sensitivity: "unknown",
    created_at: reportSummary.created_at,
  };
  fetchMock.mockImplementation(async (url) => {
    const session = moderatorRequest(url);
    if (session) return session;
    if (url === "/api/v1/admin/reports") return page([]);
    if (url === "/api/v1/admin/media") return page([item]);
    if (url === `/api/v1/admin${path}/access`) return new Response(null, { status: 404 });
    if (url === `/api/v1/admin${path}/decision`) return Response.json({ ...item, moderation_state: "blocked" });
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Moderation");
  await clickButton("Photos");
  expect(container.textContent).toContain(reportedPhotoId);
  expect(container.querySelector("img")).toBeNull();
  await clickButton(reportedPhotoId);
  await clickButton("Review processed photo");
  expect(requests(`${path}/access`, "POST")).toHaveLength(0);
  find<HTMLTextAreaElement>("#staff-photo-reason").value = moderationReason;
  await submit("#staff-photo-code", demoMfaCode);
  expect(requests(`${path}/access`, "POST")[0].body).toBe(JSON.stringify({ rendition: "processed", reason: moderationReason }));
  expect(requests(`${path}/stream`, "GET")).toHaveLength(0);
  expect(container.textContent).toContain("This item is no longer available within your staff scope.");

  await clickButton("Block photo");
  find<HTMLSelectElement>("[name=sensitivity]").value = "prohibited";
  find<HTMLTextAreaElement>("#photo-moderation-reason").value = moderationReason;
  await submit("#photo-moderation-code", demoMfaCode);
  expect(requests(`${path}/decision`, "POST")[0].body).toBe(
    JSON.stringify({ moderation_state: "blocked", sensitivity: "prohibited", reason: moderationReason }),
  );
  expect(requests("/auth/step-up", "POST")).toHaveLength(2);
  expect(container.textContent).toContain("Photo blocked.");
});

const deletionDue = "2026-12-24T04:00:00Z";
const deletionJobId = "00000000-0000-4000-8000-000000000501";
const deletionAccountId = "00000000-0000-4000-8000-000000000502";
const deletionReceipt = {
  id: deletionJobId,
  status: "requested",
  requested_at: "2026-11-24T04:00:00Z",
  cleanup_due_at: deletionDue,
  exception_codes: ["lawful_preservation"],
};

function deletionChallenge() {
  return {
    challenge_id: "00000000-0000-4000-8000-000000000503",
    expires_at: new Date(Date.now() + 600_000).toISOString(),
    resend_after: new Date(Date.now() + 60_000).toISOString(),
  };
}

function expectDeletionHelp() {
  const links = Array.from(container.querySelectorAll("a"));
  expect(links.map((link) => link.getAttribute("href"))).toEqual(["/privacy", "/deletion-help"]);
  for (const link of links) expect(link.getAttribute("rel")).toContain("noreferrer");
  expect(container.textContent).toContain("Never share a verification code with support");
}

it("omits public-only links on the operator origin", async () => {
  await act(async () => root.render(<AccountDeletionPage />));
  expect(container.querySelector("a")).toBeNull();
  expect(container.querySelector("#deletion-email")).not.toBeNull();
  expect(fetchMock).not.toHaveBeenCalled();
});

it("offers deletion help without a challenge when mail is unavailable or the challenge is invalid", async () => {
  fetchMock
    .mockResolvedValueOnce(Response.json({ error: { private: demoEmail } }, { status: 503 }))
    .mockResolvedValueOnce(Response.json({ challenge_id: demoEmail }, { status: 202 }));

  await act(async () => root.render(<AccountDeletionPage help={<DeletionHelp />} />));
  expectDeletionHelp();
  expect(container.textContent).toContain("cannot access your email");
  for (let attempt = 1; attempt <= 2; attempt++) {
    await submit("#deletion-email", demoEmail);
    expect(fetchMock).toHaveBeenCalledTimes(attempt);
    expect(find('[role="alert"]').textContent).toContain("We could not confirm delivery");
    expect(container.textContent).not.toContain(demoEmail);
    expect(container.querySelector("#deletion-code")).toBeNull();
    expectDeletionHelp();
  }
});

it("does not present a malformed response as a deletion receipt or pass private data to help", async () => {
  fetchMock
    .mockResolvedValueOnce(Response.json(deletionChallenge(), { status: 202 }))
    .mockResolvedValueOnce(Response.json({ ...deletionReceipt, id: demoEmail }, { status: 202 }));

  await act(async () => root.render(<AccountDeletionPage help={<DeletionHelp />} />));
  await submit("#deletion-email", demoEmail);
  find<HTMLInputElement>('input[name="confirm"]').checked = true;
  await submit("#deletion-code", demoEmailCode);
  expect(find('[role="alert"]').textContent).toContain("deletion may have started");
  expect(container.textContent).not.toContain("Account deletion requested");
  expect(container.textContent).not.toContain(demoEmail);
  expect(find<HTMLInputElement>("#deletion-code").value).toBe("");
  expectDeletionHelp();
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

it("requests an independent email challenge and confirms public deletion without any staff credentials", async () => {
  const challenge = deletionChallenge();
  fetchMock
    .mockResolvedValueOnce(Response.json(challenge, { status: 202 }))
    .mockResolvedValueOnce(Response.json({ error: { code: "AUTH_CHALLENGE_INVALID", private: demoEmail } }, { status: 401 }))
    .mockResolvedValueOnce(Response.json(deletionReceipt, { status: 202 }));

  await act(async () => root.render(<AccountDeletionPage help={<DeletionHelp />} />));
  expect(fetchMock).not.toHaveBeenCalled();
  expect(container.textContent).toContain("within 30 days");
  await submit("#deletion-email", demoEmail);
  expect(container.textContent).toContain("If the address is eligible");
  expect(container.textContent).toContain("your code does not arrive");
  expectDeletionHelp();
  expect(container.textContent).not.toContain(demoEmail);
  await submit("#deletion-code", demoEmailCode);
  expect(fetchMock).toHaveBeenCalledTimes(1);

  find<HTMLInputElement>('input[name="confirm"]').checked = true;
  await submit("#deletion-code", demoRejectedMfaCode);
  expect(container.textContent).toContain("The email code could not be verified.");
  expect(container.textContent).not.toContain(demoEmail);
  expect(find<HTMLInputElement>("#deletion-code").value).toBe("");
  expect(find<HTMLInputElement>('input[name="confirm"]').checked).toBe(false);

  find<HTMLInputElement>('input[name="confirm"]').checked = true;
  await submit("#deletion-code", demoEmailCode);
  expect(container.textContent).toContain("Account deletion requested");
  expect(container.textContent).toContain(deletionJobId);
  expect(container.textContent).toContain("Legal requirements");
  expect(container.textContent).toContain("Keep this receipt");
  expect(container.querySelector(`time[datetime="${deletionReceipt.requested_at}"]`)).not.toBeNull();
  expectDeletionHelp();
  expect(container.querySelector(`time[datetime="${deletionDue}"]`)).not.toBeNull();
  expect(container.querySelector("#deletion-code")).toBeNull();

  const exact = [
    ["email/challenge", { email: demoEmail, locale: "en" }],
    ["request", { challenge_id: challenge.challenge_id, code: demoRejectedMfaCode, confirm: true }],
    ["request", { challenge_id: challenge.challenge_id, code: demoEmailCode, confirm: true }],
  ];
  expect(fetchMock).toHaveBeenCalledTimes(exact.length);
  exact.forEach(([path, body], index) => {
    const [url, options] = fetchMock.mock.calls[index];
    expect(url).toBe(`/api/v1/account-deletion/${path}`);
    expect(options).toMatchObject({ method: "POST", cache: "no-store", credentials: "omit", redirect: "error", body: JSON.stringify(body) });
    const headers = new Headers(options?.headers);
    expect(headers.get("Authorization")).toBeNull();
    expect(headers.get("X-CSRF-Token")).toBeNull();
  });
});

it("limits the deletion queue to the scoped request and carries filters into the cursor page", async () => {
  const filters = `/deletion-jobs?region_id=${demoRegionId}&status=failed`;
  const cursor = "demo-cleanup-cursor";
  fetchMock.mockImplementation(async (url, options) => {
    if (url === "/api/v1/admin/me") return sessionResponse("moderator");
    if (url === "/api/v1/admin/audit" || url === "/api/v1/admin/operator-tasks" || url === "/api/v1/admin/deletion-jobs") return page([]);
    if (url === `/api/v1/admin${filters}`) {
      expect(options).toMatchObject({ cache: "no-store", credentials: "same-origin" });
      return page([{ ...deletionReceipt, status: "failed", completed_at: null, email: demoEmail }], cursor);
    }
    if (url === `/api/v1/admin${filters}&cursor=${cursor}`) return page([]);
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Operations");
  await clickButton("Deletion jobs");
  expect(container.querySelector("#deletion-account-id")).toBeNull();
  const regions = find<HTMLSelectElement>("#deletion-jobs-region");
  expect(Array.from(regions.options).map((option) => option.value)).toEqual(["", demoRegionId]);
  regions.value = demoRegionId;
  find<HTMLSelectElement>("#deletion-jobs-status").value = "failed";
  await clickButton("Apply deletion filters");
  expect(container.textContent).toContain("Failed");
  expect(container.textContent).toContain(deletionJobId);
  expect(container.textContent).not.toContain(demoEmail);
  expect(container.querySelector(`time[datetime="${deletionDue}"]`)).not.toBeNull();
  await clickButton("Next page");
  expect(requests(`${filters}&cursor=${cursor}`, "GET")).toHaveLength(1);
  expect(container.textContent).not.toContain(deletionJobId);
});

it("requires explicit confirmation and fresh MFA before account deletion and retries with the same idempotency key", async () => {
  const detailPath = `/users/${deletionAccountId}`;
  const commandPath = `${detailPath}/deletion-request`;
  let attempts = 0;
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("admin");
    if (url === "/api/v1/admin/audit" || url === "/api/v1/admin/operator-tasks" || url === "/api/v1/admin/deletion-jobs") return page([]);
    if (url === `/api/v1/admin${detailPath}`) return Response.json({ id: deletionAccountId, status: "active", display_name: "DEMO account" });
    if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
    if (url === `/api/v1/admin${commandPath}`) {
      attempts++;
      if (attempts === 1) throw new Error("DEMO lost response");
      return Response.json(deletionReceipt, { status: 202 });
    }
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Operations");
  await clickButton("Deletion jobs");
  await submit("#deletion-account-id", deletionAccountId);
  expect(container.textContent).toContain("DEMO account");
  await clickButton("Request account deletion");
  const reason = "DEMO verified deletion request";
  find<HTMLTextAreaElement>("#account-deletion-reason").value = reason;
  await submit("#account-deletion-code", demoMfaCode);
  expect(requests("/auth/step-up", "POST")).toHaveLength(0);
  expect(requests(commandPath, "POST")).toHaveLength(0);
  find<HTMLInputElement>('input[name="confirm"]').checked = true;
  await submit("#account-deletion-code", demoMfaCode);
  await clickButton("Retry this change");
  const [first, retried] = requests(commandPath, "POST");
  expect(first.body).toBe(JSON.stringify({ reason, confirm: true }));
  expect(retried.body).toBe(first.body);
  const headers = new Headers(first.headers);
  expect(headers.get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(headers.get("If-Match")).toBeNull();
  expect(headers.get("Idempotency-Key")).toBeTruthy();
  expect(new Headers(retried.headers).get("Idempotency-Key")).toBe(headers.get("Idempotency-Key"));
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  expect(container.textContent).toContain("Account deletion requested");
  expect(container.textContent).not.toContain("DEMO account");
  expect(container.textContent).toContain(deletionJobId);
  expect(container.querySelector(`time[datetime="${deletionDue}"]`)).not.toBeNull();
});

it("removes a case with the displayed version and clears the detail when deletion is accepted", async () => {
  const detailPath = `/cases/${caseID}`;
  const commandPath = `${detailPath}/deletion-request`;
  let removed = false;
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/v1/admin/me") return sessionResponse("admin");
    if (url === "/api/v1/admin/audit" || url === `/api/v1/admin${detailPath}/events`) return page([]);
    if (url === `/api/v1/admin${detailPath}/outreach`) return noStalledTask();
    if (url === "/api/v1/admin/regions") return page([demoRegion]);
    if (url === "/api/v1/admin/cases") return page(removed ? [] : [{ ...caseDetail, assigned: true }]);
    if (url === `/api/v1/admin${detailPath}`) return Response.json(caseDetail);
    if (url === "/api/v1/admin/auth/step-up") return new Response(null, { status: 204 });
    if (url === `/api/v1/admin${commandPath}`) {
      removed = true;
      return new Response(null, { status: 204 });
    }
    throw new Error(`Unexpected request ${url}`);
  });

  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  await clickButton("Request case removal");
  expect(requests(commandPath, "POST")).toHaveLength(0);
  const reason = "DEMO confirmed removal";
  find<HTMLInputElement>('input[name="confirm"]').checked = true;
  find<HTMLTextAreaElement>("#case-deletion-reason").value = reason;
  await submit("#case-deletion-code", demoMfaCode);
  const [command] = requests(commandPath, "POST");
  const headers = new Headers(command.headers);
  expect(command.body).toBe(JSON.stringify({ reason, confirm: true }));
  expect(headers.get("If-Match")).toBe('"4"');
  expect(headers.get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(headers.get("Idempotency-Key")).toBeTruthy();
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  expect(container.querySelector('[aria-label="Case detail"]')).toBeNull();
  expect(container.textContent).toContain("Case removal requested");
  expect(window.location.hash).toBe("#cases");
});
