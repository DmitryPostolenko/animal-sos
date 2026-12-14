import type { Wire } from "./wire.generated";

export const caseStatuses: readonly Wire["CaseStatus"][] = ["open", "accepted", "in_progress", "completed", "cancelled"];
const flags = ["unassigned", "urgent", "stale"] as const;

export type CaseFilters = {
  regionID?: string;
  status?: Wire["CaseStatus"];
  unassigned?: true;
  urgent?: true;
  stale?: true;
};

export type CaseRoute = { caseID?: string; filters: CaseFilters };

function uuid(value: string | undefined) {
  return typeof value === "string" && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(value) ? value.toLowerCase() : undefined;
}

// Do not choose a winner when a link or form repeats a field.
function single(data: URLSearchParams | FormData, name: string) {
  const values = data.getAll(name);
  return values.length === 1 && typeof values[0] === "string" ? values[0] : undefined;
}

function readFilters(data: URLSearchParams | FormData): CaseFilters {
  const filters: CaseFilters = {};
  const regionID = uuid(single(data, "region_id"));
  if (regionID) filters.regionID = regionID;
  const status = single(data, "status");
  const known = caseStatuses.find((value) => value === status);
  if (known) filters.status = known;
  for (const name of flags) {
    const value = single(data, name);
    if (value === "true" || (value === "on" && data instanceof FormData)) filters[name] = true;
  }
  return filters;
}

export function caseFiltersFromForm(data: FormData): CaseFilters {
  return readFilters(data);
}

export function parseCaseRoute(hash: string): CaseRoute | null {
  if (hash !== "#cases" && !hash.startsWith("#cases?")) return null;
  const params = new URLSearchParams(hash.slice("#cases".length));
  const caseID = uuid(single(params, "case_id"));
  const filters = readFilters(params);
  return caseID ? { caseID, filters } : { filters };
}

// Rebuild both URLs from allowed fields. Pagination and detail data never travel with a link.
function encode(filters: CaseFilters, id?: string): string {
  const params = new URLSearchParams();
  const caseID = uuid(id);
  if (caseID) params.set("case_id", caseID);
  const regionID = uuid(filters.regionID);
  if (regionID) params.set("region_id", regionID);
  if (filters.status && caseStatuses.includes(filters.status)) params.set("status", filters.status);
  for (const name of flags) {
    if (filters[name] === true) params.set(name, "true");
  }
  return params.toString();
}

export function caseFilterQuery(filters: CaseFilters): string {
  return encode(filters);
}

export function caseRouteHash(route: CaseRoute): string {
  const query = encode(route.filters, route.caseID);
  return query ? `#cases?${query}` : "#cases";
}
