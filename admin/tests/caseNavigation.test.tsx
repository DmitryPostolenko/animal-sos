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
  demoRegionId,
  demoSessionCsrf,
  fetchMock,
  find,
  page,
  renderConsole,
  requests,
  sessionResponse,
} from "./staffFixtures";

const filters = `region_id=${demoRegionId}&status=open&unassigned=true&urgent=true&stale=true`;
const queue = `/cases?${filters}`;
const detail = `/cases/${caseID}`;
const link = `#cases?case_id=${caseID}&${filters}`;
const summary: Wire["StaffCaseSummary"] = {
  id: caseID,
  region_id: demoRegionId,
  animal_type: "dog",
  situation: "injured",
  status: "open",
  urgency: "urgent",
  assigned: false,
  stale: true,
  version: 4,
  updated_at: caseDetail.observed_at,
};
const openCase = { ...caseDetail, status: "open", urgency: "urgent", assignment: null };

// Deliberately resolve even aborted requests: a late reply must not reopen a private view.
function pendingResponse() {
  let resolve!: (response: Response) => void;
  const promise = new Promise<Response>((done) => {
    resolve = done;
  });
  return { promise, reply: (response: Response) => act(async () => resolve(response)) };
}

type Read = () => Response | Promise<Response>;
function mockCases({ me, read, regions }: { me?: Read; read?: Read; regions?: Read } = {}) {
  fetchMock.mockImplementation(async (url) => {
    const route = String(url).replace("/api/v1/admin", "");
    if (route === "/me") return me ? me() : sessionResponse("moderator");
    if (route === "/regions") return regions ? regions() : page([demoRegion]);
    if (route === "/regions?cursor=demo-regions") return page([demoRegion]);
    if (route === "/audit" || route === `${detail}/events`) return page([]);
    if (route === "/cases") return page([summary]);
    if (route === queue) return page([summary], "demo-cases");
    if (route === `${queue}&cursor=demo-cases`) return page([]);
    if (route === detail) return read ? read() : Response.json(openCase);
    throw new Error(`Unexpected admin request ${route}`);
  });
}

function expectFilters(applied: boolean) {
  expect(find<HTMLSelectElement>("select[name=region_id]").value).toBe(applied ? demoRegionId : "");
  expect(find<HTMLSelectElement>("select[name=status]").value).toBe(applied ? "open" : "");
  for (const name of ["unassigned", "urgent", "stale"]) {
    expect(find<HTMLInputElement>(`input[name=${name}]`).checked).toBe(applied);
  }
}

function expectClosed() {
  expect(container.querySelector('[aria-label="Case detail"]')).toBeNull();
  expect(container.textContent).not.toContain(caseDetail.description);
  expect(container.querySelector("#case-action-code")).toBeNull();
}

it("waits for a current session and a separate scoped read before restoring a case or its history", async () => {
  const session = pendingResponse();
  const record = pendingResponse();
  window.history.replaceState(null, "", `${link}&cursor=demo-cases&reason=DEMO&proof=demo`);
  mockCases({ me: () => session.promise, read: () => record.promise });
  await renderConsole();
  expect(fetchMock).toHaveBeenCalledTimes(1);
  expect(requests("/me", "GET")).toHaveLength(1);
  expectClosed();

  await session.reply(sessionResponse("moderator"));
  expect(requests("/cases", "GET")).toHaveLength(0);
  expect(requests(queue, "GET")).toHaveLength(1);
  expect(requests(detail, "GET")).toEqual([expect.objectContaining({ cache: "no-store", credentials: "same-origin" })]);
  expect(requests(`${detail}/events`, "GET")).toHaveLength(0);
  expectFilters(true);
  expectClosed();

  await record.reply(Response.json(openCase));
  expect(find('[aria-label="Case detail"]').textContent).toContain(caseDetail.description);
  expect(requests(`${detail}/events`, "GET")).toHaveLength(1);
  expect(window.location.hash).toBe(link);
});

it("uses named regions from the scoped directory and keeps the queue cursor out of the link", async () => {
  const other = { ...demoRegion, id: "00000000-0000-4000-8000-000000000002", name: "DEMO second region" };
  mockCases({ me: () => sessionResponse("admin"), regions: () => page([other], "demo-regions") });
  await renderConsole();
  await clickButton("Case coordination");
  expect(window.location.hash).toBe("#cases");
  const select = find<HTMLSelectElement>("select[name=region_id]");
  expect(select.textContent).toContain(other.name);
  expect(select.textContent).toContain(demoRegion.name);
  expect(requests("/regions?cursor=demo-regions", "GET")).toHaveLength(1);
  await act(async () => {
    select.value = demoRegionId;
    select.dispatchEvent(new Event("change", { bubbles: true }));
    const status = find<HTMLSelectElement>("select[name=status]");
    status.value = "open";
    status.dispatchEvent(new Event("change", { bubbles: true }));
    for (const name of ["unassigned", "urgent", "stale"]) find<HTMLInputElement>(`input[name=${name}]`).click();
  });
  await clickButton("Filter cases");
  expect(requests(queue, "GET")).toHaveLength(1);
  expect(window.location.hash).toBe(`#cases?${filters}`);
  await clickButton("Next page");
  expect(requests(`${queue}&cursor=demo-cases`, "GET")).toHaveLength(1);
  expect(window.location.hash).toBe(`#cases?${filters}`);
  expect(window.location.search).toBe("");
  expectFilters(true);
  await act(async () => window.history.back());
  expect(window.location.hash).toBe("#cases");
  expectFilters(false);
  await act(async () => window.history.forward());
  expectFilters(true);
  expect(requests(queue, "GET")).toHaveLength(2);
  expect(requests(`${queue}&cursor=demo-cases`, "GET")).toHaveLength(1);
});

it("preserves an unavailable saved region instead of widening the query to all regions", async () => {
  window.history.replaceState(null, "", `#cases?${filters}`);
  mockCases({ regions: () => page([]) });
  await renderConsole();
  expectFilters(true);
  expect(find("select[name=region_id]").textContent).toContain("unavailable");
  await clickButton("Filter cases");
  expect(requests(queue, "GET")).toHaveLength(2);
  expect(requests("/cases", "GET")).toHaveLength(0);
  expect(window.location.hash).toBe(`#cases?${filters}`);
});

it("drops unsaved changes on Back and reads a fresh detail on Forward without replaying a proof", async () => {
  const fresh = pendingResponse();
  let reads = 0;
  window.history.replaceState(null, "", `#cases?${filters}`);
  mockCases({ read: () => (++reads === 1 ? Response.json(openCase) : fresh.promise) });
  await renderConsole();
  await clickButton(caseID);
  expect(window.location.hash).toBe(link);
  await clickButton("Next page");
  expect(requests(`${queue}&cursor=demo-cases`, "GET")).toHaveLength(1);
  await clickButton("Complete case");
  find<HTMLTextAreaElement>("#case-action-reason").value = "DEMO private handover";
  find<HTMLInputElement>("#case-action-code").value = demoMfaCode;
  await act(async () => find<HTMLInputElement>("input[name=urgent]").click());
  expect(find<HTMLInputElement>("input[name=urgent]").checked).toBe(false);
  await act(async () => window.history.back());
  expectClosed();
  expectFilters(true);
  expect(requests(queue, "GET")).toHaveLength(2);
  expect(requests(`${queue}&cursor=demo-cases`, "GET")).toHaveLength(1);
  expect(window.location.hash).toBe(`#cases?${filters}`);
  await act(async () => window.history.forward());
  // A browser may also emit hashchange for the same traversal.
  await act(async () => {
    window.dispatchEvent(new Event("hashchange"));
  });
  expect(window.location.hash).toBe(link);
  expectClosed();
  expect(requests(detail, "GET")).toHaveLength(2);
  await fresh.reply(Response.json({ ...openCase, description: "DEMO revised observation", version: 5 }));
  expect(container.textContent).toContain("DEMO revised observation");
  expect(container.textContent).not.toContain(caseDetail.description);
  expect(container.querySelector("#case-action-code")).toBeNull();
  for (const value of [demoMfaCode, demoSessionCsrf, "DEMO private handover", caseDetail.description, "demo-cases"]) {
    expect(JSON.stringify(window.history.state)).not.toContain(value);
  }
  await act(async () => window.history.back());
  expectClosed();
  expectFilters(true);
  expect(window.location.hash).toBe(`#cases?${filters}`);
  expect(requests("/auth/step-up", "POST")).toHaveLength(0);
});

it("clears a restored page before checking the session and cannot reuse an earlier grant after denial", async () => {
  const session = pendingResponse();
  let restored = false;
  window.history.replaceState(null, "", link);
  mockCases({
    me: () => (restored ? session.promise : sessionResponse("moderator")),
    read: () => (restored ? Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 }) : Response.json(openCase)),
  });
  await renderConsole();
  expect(container.textContent).toContain(caseDetail.description);
  restored = true;
  await act(async () => {
    window.dispatchEvent(Object.assign(new Event("pageshow"), { persisted: true }));
  });
  expectClosed();
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(requests(detail, "GET")).toHaveLength(1);
  await session.reply(sessionResponse("moderator"));
  expect(requests(detail, "GET")).toHaveLength(2);
  expect(requests(`${detail}/events`, "GET")).toHaveLength(1);
  expect(container.textContent).toContain("Your current staff access does not allow this request.");
  expectClosed();
});

it("removes the prior detail on expiry and cannot restore it from the URL after the session check fails", async () => {
  let expired = false;
  const denied = () => new Response(null, { status: 401 });
  window.history.replaceState(null, "", link);
  mockCases({ me: () => (expired ? denied() : sessionResponse("moderator")), read: () => (expired ? denied() : Response.json(openCase)) });
  await renderConsole();
  expect(container.textContent).toContain(caseDetail.description);
  expired = true;
  await clickButton("Refresh case");
  expect(requests("/me", "GET")).toHaveLength(2);
  expect(find("#staff-email")).toBeInstanceOf(HTMLInputElement);
  expectClosed();
  expect(requests(`${detail}/events`, "GET")).toHaveLength(1);
});

it("drops ambiguous case IDs on a hash change and ignores the previous late detail", async () => {
  const record = pendingResponse();
  window.history.replaceState(null, "", link);
  mockCases({ read: () => record.promise });
  await renderConsole();
  expect(requests(detail, "GET")).toHaveLength(1);
  await act(async () => {
    window.history.replaceState(null, "", `#cases?case_id=${caseID}&case_id=${demoRegionId}`);
    window.dispatchEvent(new Event("hashchange"));
  });
  await record.reply(Response.json(openCase));
  expectClosed();
  expectFilters(false);
  expect(window.location.hash).toBe("#cases");
  expect(requests(detail, "GET")).toHaveLength(1);
  expect(requests(`/cases/${demoRegionId}`, "GET")).toHaveLength(0);
  expect(requests("/cases", "GET")).toHaveLength(1);
  expect(requests(`${detail}/events`, "GET")).toHaveLength(0);
});
