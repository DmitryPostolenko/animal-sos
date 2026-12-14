import { act } from "react";
import { expect, it } from "vitest";
import { App } from "../src/App";
import type { Wire } from "../src/cases/wire.generated";
import { clickButton, container, demoRegionId, fetchMock, find, page, requests, root, sessionResponse, submit } from "./staffFixtures";

const observed = "2026-12-14T12:00:00Z";
const scoped = `/operations?region_id=${demoRegionId}`;

function summary(jobs: number, age: number, warning: boolean) {
  const result: Wire["StaffOperationsSummary"] = {
    failed_jobs: 23,
    undelivered_notifications: 40,
    oldest_pending_job_due_at: "2026-12-13T12:00:00Z",
    notification_backlog: { observed_at: observed, due_jobs: jobs, oldest_overdue_seconds: age, warning_jobs: 20, warning_seconds: 60, warning },
  };
  return Response.json(result);
}

async function openJobs(load: (route: string) => Response) {
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/readyz") return Response.json({ status: "ready", database: "ready", worker: "ready" });
    const route = String(url).replace("/api/v1/admin", "");
    if (route === "/me") return sessionResponse("moderator");
    if (route === "/audit" || route === "/operator-tasks" || route.startsWith("/jobs")) return page([]);
    if (route === "/operations" || route === scoped) return load(route);
    throw new Error(`Unexpected admin request ${route}`);
  });
  await act(async () => root.render(<App />));
  await clickButton("Operations");
  expect(requests("/operations", "GET")).toHaveLength(0);
  await clickButton("Delivery jobs");
}

it("shows a responsive API on degraded readiness without requesting any private delivery metrics before sign-in", async () => {
  fetchMock.mockImplementation(async (url) => {
    if (url === "/api/readyz") return Response.json({ status: "unavailable", database: "ready", worker: "unavailable" }, { status: 503 });
    if (url === "/api/v1/admin/me") return new Response(null, { status: 401 });
    throw new Error("Unexpected request before sign-in");
  });
  await act(async () => root.render(<App />));
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(container.textContent).toContain("The API responded, but one or more services are unavailable.");
  expect(container.textContent).toContain("This check does not measure notification delays.");
  expect(container.textContent).not.toContain("Notification backlog");
});

it("separates a due-work warning from readiness, broader failures and job list filters", async () => {
  let reads = 0;
  await openJobs((route) => {
    if (route === "/operations") return summary(20, 2, true);
    if (++reads === 1) return summary(1, 60, true);
    if (reads === 2) return summary(0, 0, false);
    return Response.json({ error: { code: "ACCESS_DENIED" } }, { status: 403 });
  });
  expect(container.textContent).toContain("Database and worker are ready.");
  expect(container.textContent).toContain("Backlog warning: 20 jobs due · oldest 2 s overdue");
  expect(container.textContent).toContain("Rehearsal warning at 20 jobs or 60 s overdue.");
  expect(find('[aria-label="Delivery summary"] time').getAttribute("datetime")).toBe(observed);
  expect(requests("/operations", "GET")).toEqual([expect.objectContaining({ cache: "no-store", credentials: "same-origin" })]);

  find<HTMLSelectElement>("select[name=state]").value = "failed";
  await submit("input[name=region_id]", demoRegionId);
  expect(requests(`/jobs?region_id=${demoRegionId}&state=failed`, "GET")).toHaveLength(1);
  expect(requests(scoped, "GET")).toHaveLength(1);
  expect(container.textContent).toContain("Backlog warning: 1 job due · oldest 60 s overdue");
  await clickButton("Refresh summary");
  expect(container.textContent).toContain("Below warning thresholds: 0 jobs due");
  expect(container.textContent).not.toContain("Backlog warning");
  await clickButton("Refresh summary");
  expect(container.textContent).toContain("Your current staff access does not allow this request.");
  expect(container.querySelector('[aria-label="Delivery summary"]')).toBeNull();
  expect(requests(scoped, "GET")).toHaveLength(3);
  expect(requests("/operations", "GET")).toHaveLength(1);
});

it("does not infer a healthy queue from an older summary without a backlog", async () => {
  await openJobs(() => Response.json({ failed_jobs: 0, undelivered_notifications: 0, oldest_pending_job_due_at: null }));
  expect(container.textContent).toContain("Notification backlog unavailable.");
  expect(container.textContent).not.toContain("Below warning thresholds");
});
