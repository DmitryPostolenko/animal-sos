import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import type { StaffRole } from "../staffApi";

type AuditEvent = {
  id: string;
  actor_id: string | null;
  action: string;
  target_type: string;
  target_id: string | null;
  region_id: string | null;
  reason: string | null;
  request_id: string;
  created_at: string;
};

type AuditPage = { items: AuditEvent[]; next_cursor: string | null };
type AuditView = { kind: "loading" } | { kind: "loaded"; page: AuditPage } | { kind: "failed"; message: string };
type Query = { region: string; cursor: string | null };

const uuidPattern = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";

const actions = new Set([
  "sign_in",
  "sign_out",
  "mfa_enroll",
  "step_up",
  "grant_role",
  "revoke_role",
  "read_private",
  "grant_media_access",
  "deny_access",
  "change_status",
  "change_assignment",
  "moderate",
  "change_config",
  "requeue",
  "resolve_task",
  "request_deletion",
  "send_reply",
  "send_reminder",
  "warn_account",
]);
const targetTypes = new Set([
  "staff_session",
  "staff_grant",
  "case",
  "message",
  "media",
  "user",
  "responder",
  "report",
  "region",
  "contact",
  "job",
  "operator_task",
  "deletion",
  "config",
]);

function labelFor(value: string, knownValues: Set<string>, fallback: string) {
  return knownValues.has(value) ? value.replaceAll("_", " ") : fallback;
}

export function AuditLog({ roles, onSessionExpired }: { roles: StaffRole[]; onSessionExpired: () => void }) {
  const [query, setQuery] = useState<Query>({ region: "", cursor: null });
  const [view, setView] = useState<AuditView>({ kind: "loading" });
  const isAdmin = roles.some(({ role, region_id }) => role === "admin" && region_id === null);
  const regions = roles.flatMap(({ role, region_id }) => (role === "moderator" && region_id ? [region_id] : []));

  useEffect(() => {
    const controller = new AbortController();
    const params = new URLSearchParams();
    if (query.region) {
      params.set("region_id", query.region);
    }
    if (query.cursor) {
      params.set("cursor", query.cursor);
    }

    async function loadAudit() {
      try {
        const path = params.size ? `/audit?${params}` : "/audit";
        const response = await staffRequest(path, { signal: controller.signal });
        const page: AuditPage = await response.json();
        if (!controller.signal.aborted) {
          setView({ kind: "loaded", page });
        }
      } catch (error) {
        if (controller.signal.aborted) {
          return;
        }
        if (error instanceof StaffRequestError && error.status === 401) {
          onSessionExpired();
          return;
        }
        setView({ kind: "failed", message: staffErrorMessage(error) });
      }
    }

    void loadAudit();
    return () => controller.abort();
  }, [onSessionExpired, query]);

  function load(region: string, cursor: string | null) {
    setView({ kind: "loading" });
    setQuery({ region, cursor });
  }

  function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const region = new FormData(event.currentTarget).get("region");
    load(typeof region === "string" ? region.trim() : "", null);
  }

  const page = view.kind === "loaded" ? view.page : null;
  return (
    <section className="audit-log" aria-labelledby="audit-heading">
      <h3 id="audit-heading">Audit log</h3>
      <p>Events are limited to your current staff scope.</p>
      {(isAdmin || regions.length > 0) && (
        <form method="post" onSubmit={filter}>
          <fieldset disabled={view.kind === "loading"}>
            {isAdmin ? (
              <>
                <label htmlFor="audit-region">Region ID (optional)</label>
                <input id="audit-region" name="region" pattern={uuidPattern} maxLength={36} autoComplete="off" />
              </>
            ) : (
              <>
                <label htmlFor="audit-region">Region</label>
                <select id="audit-region" name="region">
                  <option value="">All assigned regions</option>
                  {regions.map((region) => (
                    <option key={region} value={region}>
                      {region}
                    </option>
                  ))}
                </select>
              </>
            )}
            <button type="submit">Apply region filter</button>
          </fieldset>
        </form>
      )}
      {view.kind === "loading" && <p role="status">Loading audit events…</p>}
      {view.kind === "failed" && (
        <p className="staff-error" role="alert">
          {view.message}
        </p>
      )}
      {page &&
        (page.items.length === 0 ? (
          <p role="status">No audit events found.</p>
        ) : (
          <ul className="audit-events">
            {page.items.map((event) => (
              <AuditEntry key={event.id} event={event} />
            ))}
          </ul>
        ))}
      {view.kind !== "loading" && (
        <div className="staff-actions">
          <button type="button" className="secondary" onClick={() => load(query.region, null)}>
            {query.cursor ? "First page" : "Refresh audit log"}
          </button>
          {page?.next_cursor && (
            <button type="button" onClick={() => load(query.region, page.next_cursor)}>
              Next page
            </button>
          )}
        </div>
      )}
    </section>
  );
}

function AuditEntry({ event }: { event: AuditEvent }) {
  return (
    <li className="audit-event">
      <h4>{labelFor(event.action, actions, "Unknown action")}</h4>
      <p>
        <time dateTime={event.created_at}>{new Date(event.created_at).toLocaleString()}</time>
      </p>
      <dl>
        <dt>Actor</dt>
        <dd>{event.actor_id ?? "—"}</dd>
        <dt>Region</dt>
        <dd>{event.region_id ?? "—"}</dd>
        <dt>Target</dt>
        <dd>
          {labelFor(event.target_type, targetTypes, "Unknown target")} {event.target_id}
        </dd>
        <dt>Reason</dt>
        <dd>{event.reason ?? "—"}</dd>
        <dt>Request ID</dt>
        <dd>{event.request_id}</dd>
      </dl>
    </li>
  );
}
