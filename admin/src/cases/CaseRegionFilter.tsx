import { useEffect, useState } from "react";
import type { StaffRegion } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

type Region = Pick<StaffRegion, "id" | "name">;

export function CaseRegionFilter({ initialRegion, onSessionExpired }: { initialRegion?: string; onSessionExpired: () => void }) {
  const [selected, setSelected] = useState(initialRegion ?? "");
  const [regions, setRegions] = useState<Region[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const found = new Map<string, Region>();
        const cursors = new Set<string>();
        let cursor: string | null = null;
        do {
          const query = cursor ? `?${new URLSearchParams({ cursor })}` : "";
          const response = await staffRequest(`/regions${query}`, { signal: controller.signal });
          const page: { items: Region[]; next_cursor: string | null } = await response.json();
          if (controller.signal.aborted) return;
          for (const { id, name } of page.items) found.set(id, { id, name });
          cursor = page.next_cursor;
          if (cursor && cursors.has(cursor)) throw new Error("Region paging did not advance");
          if (cursor) cursors.add(cursor);
        } while (cursor);
        setRegions(Array.from(found.values()).sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id)));
        setLoading(false);
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (failure instanceof StaffRequestError && failure.status === 401) {
          onSessionExpired();
          return;
        }
        setError(staffErrorMessage(failure));
        setLoading(false);
      }
    }
    void load();
    return () => controller.abort();
  }, [onSessionExpired]);

  return (
    <>
      <label>
        Region{" "}
        <select name="region_id" value={selected} onChange={(event) => setSelected(event.currentTarget.value)}>
          <option value="">All regions</option>
          {selected && !regions.some(({ id }) => id === selected) && (
            <option value={selected}>{loading ? "Selected region (loading)" : "Selected region (unavailable)"}</option>
          )}
          {regions.map(({ id, name }) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
      </label>
      {loading && <span role="status">Loading regions…</span>}
      {error && <p role="alert">Could not load regions. {error}</p>}
    </>
  );
}
