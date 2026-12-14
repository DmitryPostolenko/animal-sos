import { expect, it } from "vitest";
import { type CaseRoute, caseFilterQuery, caseFiltersFromForm, caseRouteHash, parseCaseRoute } from "./caseRoute";

const caseID = "6a1e15be-903b-4941-ab79-045449d846aa";
const regionID = "debc8a6f-9bc7-44f4-a704-4c96190d0ef0";

it("distinguishes the default list from unrelated fragments", () => {
  for (const hash of ["", "#audit", "#cases-extra", "#cases/other", "cases?status=open"]) {
    expect(parseCaseRoute(hash)).toBeNull();
  }
  expect(parseCaseRoute("#cases")).toStrictEqual({ filters: {} });
  expect(caseRouteHash({ filters: {} })).toBe("#cases");
  expect(caseFilterQuery({})).toBe("");
});

it("canonicalizes opaque IDs and keeps the case ID out of queue requests", () => {
  const route: CaseRoute = { caseID, filters: { regionID, status: "in_progress", unassigned: true, urgent: true, stale: true } };
  const query = `region_id=${regionID}&status=in_progress&unassigned=true&urgent=true&stale=true`;
  const hash = `#cases?case_id=${caseID}&${query}`;
  const mixed = `#cases?stale=true&status=in_progress&case_id=${caseID.toUpperCase()}&unassigned=true&urgent=true&region_id=${regionID.toUpperCase()}`;
  expect(parseCaseRoute(mixed)).toStrictEqual(route);
  expect(caseRouteHash(route)).toBe(hash);
  expect(parseCaseRoute(hash)).toStrictEqual(route);
  expect(caseFilterQuery(route.filters)).toBe(query);
});

it("drops ambiguous keys, including encoded duplicates, without losing distinct filters", () => {
  const link = `#cases?case_id=${caseID}&case%5Fid=${regionID}&region_id=${regionID}&region_id=${regionID}&status=open&st%61tus=completed&urgent=true&urgent=true&stale=true`;
  expect(parseCaseRoute(link)).toStrictEqual({ filters: { stale: true } });
});

it("does not restore noncanonical values or private fields", () => {
  const link = `#cases?case_id=${caseID}%2Fchat&region_id=${regionID}%0A&status=open%26stale=true&urgent=on&unassigned=1&stale=false`;
  expect(parseCaseRoute(`${link}&cursor=demo&proof=demo&person=demo&body=demo`)).toStrictEqual({ filters: {} });
  const extras = { cursor: "demo", proof: "demo", person: "demo", body: "demo", regionID: "demo", urgent: true as const };
  expect(caseRouteHash({ caseID: "demo", filters: extras })).toBe("#cases?urgent=true");
  expect(caseFilterQuery(extras)).toBe("urgent=true");
});

it("accepts checkbox form values but never copies a form wholesale", () => {
  const data = new FormData();
  data.set("case_id", caseID);
  data.set("region_id", regionID.toUpperCase());
  data.set("status", "cancelled");
  data.set("unassigned", "on");
  data.set("urgent", "true");
  data.append("stale", "on");
  data.append("stale", "on");
  data.set("reason", "DEMO only");
  expect(caseFiltersFromForm(data)).toStrictEqual({ regionID, status: "cancelled", unassigned: true, urgent: true });
});
