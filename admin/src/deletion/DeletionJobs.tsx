import type { FormEvent } from "react";
import { field, PageStatus, uuidPattern } from "../regional/CoverageFields";
import { type CoverageSession, useStaffPages } from "../regional/staffCoverage";
import { DeletionDate, DeletionExceptions, type DeletionStatus, deletionStatuses } from "./deletionStatus";
import { StaffAccountDeletion } from "./StaffAccountDeletion";

export function DeletionJobs({ isAdmin, scopedRegions, ...session }: CoverageSession & { isAdmin: boolean; scopedRegions: string[] }) {
  const list = useStaffPages<DeletionStatus>("/deletion-jobs", session.onSessionExpired);

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const filters = new URLSearchParams();
    for (const name of ["region_id", "status"]) {
      const value = field(data, name);
      if (value) filters.set(name, value);
    }
    list.load(filters.toString());
  }

  return (
    <section className="coverage-section" aria-labelledby="deletion-jobs-heading">
      <h3 id="deletion-jobs-heading">Account cleanup queue</h3>
      <form method="post" className="coverage-editor" onSubmit={applyFilters}>
        <fieldset disabled={list.view.kind === "loading"}>
          <label htmlFor="deletion-jobs-region">Region {isAdmin ? "ID (optional)" : ""}</label>
          {isAdmin ? (
            <input id="deletion-jobs-region" name="region_id" pattern={uuidPattern} maxLength={36} autoComplete="off" />
          ) : (
            <select id="deletion-jobs-region" name="region_id" defaultValue="">
              <option value="">All assigned regions</option>
              {scopedRegions.map((id) => (
                <option key={id} value={id}>
                  {id}
                </option>
              ))}
            </select>
          )}
          <label htmlFor="deletion-jobs-status">Cleanup status</label>
          <select id="deletion-jobs-status" name="status" defaultValue="">
            <option value="">All statuses</option>
            {Object.entries(deletionStatuses).map(([status, label]) => (
              <option key={status} value={status}>
                {label}
              </option>
            ))}
          </select>
          <button type="submit">Apply deletion filters</button>
        </fieldset>
      </form>
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul className="coverage-items">
          {list.view.page.items.map((item) => (
            <li className="coverage-item" key={item.id}>
              <h4>{Object.hasOwn(deletionStatuses, item.status) ? deletionStatuses[item.status] : "Unknown cleanup status"}</h4>
              <dl>
                <dt>Job ID</dt>
                <dd>
                  <code>{item.id}</code>
                </dd>
                <dt>Requested</dt>
                <dd>
                  <DeletionDate value={item.requested_at} />
                </dd>
                <dt>Cleanup due</dt>
                <dd>
                  <DeletionDate value={item.cleanup_due_at} />
                </dd>
                {item.completed_at && (
                  <>
                    <dt>Completed</dt>
                    <dd>
                      <DeletionDate value={item.completed_at} />
                    </dd>
                  </>
                )}
              </dl>
              <DeletionExceptions codes={item.exception_codes} />
            </li>
          ))}
        </ul>
      )}
      <PageStatus list={list} label="deletion jobs" />
      {isAdmin && <StaffAccountDeletion {...session} onRequested={() => list.load()} />}
    </section>
  );
}
