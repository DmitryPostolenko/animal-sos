import { expect, it } from "vitest";
import {
  caseDetail,
  caseID,
  clickButton,
  container,
  demoMfaCode,
  demoRegion,
  demoRegionId,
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
const candidates = `${path}/assignment-candidates`;
const assign = `${path}/assign`;
const openCase = { ...caseDetail, status: "open", assignment: null };
const specialist = { responder_id: "9351f8da-dbaa-4d1c-822c-2b5f4befa631", display_name: "DEMO specialist" };
const reason = "DEMO regional coordination";
const denied = () => Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 });

function mockWorkspace(detail: () => typeof caseDetail | typeof openCase, respond: (route: string) => Response, kind = "assignment_handoff") {
  fetchMock.mockImplementation(async (url) => {
    const route = String(url).replace("/api/v1/admin", "");
    if (route === "/me") return sessionResponse("moderator");
    if (route === "/regions") return page([demoRegion]);
    if (route === "/audit" || route === `${path}/events`) return page([]);
    if (route === `${path}/outreach`) return noStalledTask(detail().version);
    if (route === "/operator-tasks")
      return page([{ id: "demo-task", region_id: demoRegionId, kind, case_id: caseID, created_at: caseDetail.observed_at, state: "open" }]);
    if (route === "/cases") return page([{ ...detail(), assigned: !!detail().assignment }]);
    if (route === path) return Response.json(detail());
    return respond(route);
  });
}

async function openAssignment() {
  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  await clickButton("Assign responder");
}

it("opens a monitored hold from operations and restores visibility using current proof and version", async () => {
  let restored = false;
  mockWorkspace(
    () => ({ ...caseDetail, visibility: restored ? "listed" : "restricted", moderation_state: restored ? "normal" : "under_review" }),
    (route) => {
      if (route === "/auth/step-up") return new Response(null, { status: 204 });
      if (route === `${path}/moderation`) {
        restored = true;
        return new Response(null, { status: 204 });
      }
      return denied();
    },
    "assignment_hold",
  );
  await renderConsole();
  await clickButton("Operations");
  const tasks = find('[aria-label="Operator task queue"]');
  expect(tasks.textContent).toContain("The primary slot remains occupied");
  expect(tasks.textContent).not.toContain("Resolve");
  await clickButton(`Open case ${caseID}`);
  await clickButton("Restore case visibility");
  find<HTMLTextAreaElement>("#restore-visibility-reason").value = reason;
  await submit("#restore-visibility-code", demoMfaCode);
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
  const [write] = requests(`${path}/moderation`, "POST");
  expect(new Headers(write.headers).get("If-Match")).toBe('"4"');
  expect(JSON.parse(String(write.body))).toEqual({ action: "restore", reason });
  expect(container.textContent).not.toContain("Restore case visibility");
});

it.each([
  ["restricted_review", "outside public matching"],
  ["voluntary_release", "Check the current assignment"],
  ["stalled", "Resolving this task ends follow-up and does not confirm contact"],
])("explains the %s notice and offers acknowledgement", async (kind, expected) => {
  mockWorkspace(() => openCase, denied, kind);
  await renderConsole();
  await clickButton("Operations");
  expect(find('[aria-label="Operator task queue"]').textContent).toContain(expected);
  await clickButton("Resolve");
  expect(container.querySelector("#operator-task-reason")).not.toBeNull();
});

function chooseFirst() {
  const select = find<HTMLSelectElement>("select[name=responder_id]");
  expect(select.value).toBe("");
  select.selectedIndex = 1;
  find<HTMLTextAreaElement>("#case-action-reason").value = reason;
}

it("finds a late specialist from an open handoff without a supplied responder ID", async () => {
  let available = false;
  let saved = false;
  mockWorkspace(
    () =>
      saved ? { ...caseDetail, version: 5, assignment: { responder_id: specialist.responder_id, responder_display_name: specialist.display_name } } : openCase,
    (route) => {
      if (route === candidates) return page(available ? [specialist] : []);
      if (route === "/auth/step-up") return new Response(null, { status: 204 });
      if (route === assign) {
        saved = true;
        return Response.json({});
      }
      throw new Error(`Unexpected request ${route}`);
    },
  );

  await renderConsole();
  await clickButton("Operations");
  await clickButton(`Open case ${caseID}`);
  expect(requests(candidates, "GET")).toHaveLength(0);
  await clickButton("Assign responder");
  expect(container.textContent).toContain("No eligible responders found.");
  expect(container.querySelector("[name=responder_id]")).toBeNull();
  expect(container.querySelector("#case-action-code")).toBeNull();

  available = true;
  await clickButton("Refresh eligible responders");
  expect(find("select[name=responder_id]").textContent).toContain(specialist.display_name);
  chooseFirst();
  await submit("#case-action-code", demoMfaCode);
  expect(requests(candidates, "GET")).toHaveLength(2);
  for (const request of requests(candidates, "GET")) {
    expect(new Headers(request.headers).get("If-Match")).toBe('"4"');
    expect(request.cache).toBe("no-store");
  }
  const [command] = requests(assign, "POST");
  expect(JSON.parse(String(command.body))).toEqual({ responder_id: specialist.responder_id, reason });
  expect(new Headers(command.headers).get("If-Match")).toBe('"4"');
  expect(new Headers(command.headers).get("X-CSRF-Token")).toBe(demoSessionCsrf);
  expect(new Headers(command.headers).get("Idempotency-Key")).toBeTruthy();
  expect(requests("/operator-tasks/demo-task/resolve", "POST")).toHaveLength(0);
  expect(container.textContent).toContain("accepted · version 5");
  expect(container.textContent).toContain(specialist.display_name);
});

it("distinguishes failed step-up from a stale selection and lets staff refresh without disclosing the reason", async () => {
  let allowed = false;
  mockWorkspace(
    () => openCase,
    (route) => {
      if (route === candidates) return page(allowed ? [] : [specialist]);
      if (route === "/auth/step-up") return allowed ? new Response(null, { status: 204 }) : denied();
      if (route === assign) return denied();
      throw new Error(`Unexpected request ${route}`);
    },
  );
  await openAssignment();
  chooseFirst();
  await submit("#case-action-code", demoMfaCode);
  expect(requests(assign, "POST")).toHaveLength(0);
  expect(find('[role="alert"]').textContent).toBe("Your current staff access does not allow this request.");

  allowed = true;
  await submit("#case-action-code", demoMfaCode);
  expect(requests(assign, "POST")).toHaveLength(1);
  expect(find('[role="alert"]').textContent).toContain("Eligibility or staff access may have changed");
  await clickButton("Refresh eligible responders");
  expect(container.textContent).toContain("No eligible responders found.");
  expect(container.textContent).not.toContain(specialist.display_name);
  expect(container.querySelector("[name=responder_id]")).toBeNull();
});

it("pages through candidates for explicit replacement and retries the original command after a lost reply", async () => {
  const next = `${candidates}?cursor=demo-next`;
  const volunteer = { responder_id: "a1f88442-eed3-46fe-8183-5a90e1df5011", display_name: null };
  let attempts = 0;
  mockWorkspace(
    () => caseDetail,
    (route) => {
      if (route === candidates) return page([specialist], "demo-next");
      if (route === next) return page([volunteer]);
      if (route === "/auth/step-up") return new Response(null, { status: 204 });
      if (route === assign) {
        if (++attempts === 1) throw new TypeError("DEMO lost reply");
        return Response.json({});
      }
      throw new Error(`Unexpected request ${route}`);
    },
  );
  await renderConsole();
  await clickButton("Case coordination");
  await clickButton(caseID);
  await clickButton("Replace responder");
  chooseFirst();
  await clickButton("Next page");
  expect(new Headers(requests(next, "GET")[0].headers).get("If-Match")).toBe('"4"');
  expect(find("select[name=responder_id]").textContent).toContain("Volunteer · a1f88442");
  chooseFirst();
  await submit("#case-action-code", demoMfaCode);
  await clickButton("Retry this change");
  const [first, retry] = requests(assign, "POST");
  expect(JSON.parse(String(first.body))).toEqual({ responder_id: volunteer.responder_id, reason, replace_active_assignment: true });
  expect(retry.body).toBe(first.body);
  expect(new Headers(retry.headers).get("Idempotency-Key")).toBe(new Headers(first.headers).get("Idempotency-Key"));
  expect(requests("/auth/step-up", "POST")).toHaveLength(1);
});

it("withholds the assignment form when the displayed case version has changed", async () => {
  mockWorkspace(
    () => openCase,
    (route) => {
      if (route === candidates) return Response.json({ error: { code: "VERSION_CONFLICT" } }, { status: 409 });
      throw new Error(`Unexpected request ${route}`);
    },
  );
  await openAssignment();
  expect(find('[role="alert"]').textContent).toContain("Refresh the case");
  expect(container.querySelector("[name=responder_id]")).toBeNull();
  expect(requests("/auth/step-up", "POST")).toHaveLength(0);
});
