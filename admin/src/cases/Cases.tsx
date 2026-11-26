import { type FormEvent, useEffect, useState } from "react";
import { field, PageStatus, uuidPattern } from "../regional/CoverageFields";
import { type CoverageSession, useStaffPages } from "../regional/staffCoverage";
import { staffErrorMessage, staffRequest, StaffRequestError } from "../staffApi";
import { CaseActions } from "./CaseActions";
import { CaseChat } from "./CaseChat";
import { type StaffCasePhoto, StaffCasePhotos } from "./CasePhotos";

type CaseItem = {
  id: string;
  region_id: string;
  animal_type: string;
  situation: string;
  status: string;
  urgency: string;
  assigned: boolean;
  stale: boolean;
  review_pending?: boolean;
};
export type CaseDetail = Pick<CaseItem, "id" | "region_id" | "animal_type" | "situation" | "status" | "urgency"> & {
  version: number;
  reporter_id: string | null;
  description: string | null;
  private_landmark: string | null;
  observed_at: string;
  observations: string[];
  location: { lat: number; lon: number } | null;
  assignment: { responder_id: string; responder_display_name: string | null } | null;
  outcome: string | null;
  outcome_note: string | null;
  cancel_reason: string | null;
  duplicate_of_case_id: string | null;
  media?: StaffCasePhoto[];
  review_requests?: { id: string; type: string; reason: string; note: string | null; created_at: string }[];
};

type CaseEvent = {
  id: string;
  type: string;
  created_at: string;
  outcome: string | null;
  observation: { observations: string[]; private_note: string | null } | null;
};

export function words(value: string) {
  return value.replaceAll("_", " ");
}
function date(value: string) {
  return new Date(value).toLocaleString();
}

export function Cases({ initialCaseId, canRemoveCase, ...session }: CoverageSession & { initialCaseId?: string; canRemoveCase: boolean }) {
  const queue = useStaffPages<CaseItem>("/cases", session.onSessionExpired);
  const [id, setID] = useState(initialCaseId ?? "");
  const [revision, setRevision] = useState(0);
  const [notice, setNotice] = useState("");
  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const params = new URLSearchParams();
    for (const name of ["region_id", "status"]) {
      const value = field(data, name);
      if (value) params.set(name, value);
    }
    for (const name of ["unassigned", "urgent", "stale"]) {
      if (data.has(name)) params.set(name, "true");
    }
    setID("");
    queue.load(params.toString());
  }
  function refresh() {
    setRevision((n) => n + 1);
    queue.load(queue.query.filters, queue.query.cursor);
  }
  function removed() {
    setID("");
    setNotice("Case removal requested.");
    queue.load();
  }
  return (
    <section aria-label="Case coordination">
      <h2>Case coordination</h2>
      {notice && <p role="status">{notice}</p>}
      <form onSubmit={applyFilters} className="coverage-editor">
        <label>
          Region ID <input name="region_id" pattern={uuidPattern} />
        </label>
        <label>
          Status{" "}
          <select name="status" defaultValue="">
            <option value="">All statuses</option>
            {["open", "accepted", "in_progress", "completed", "cancelled"].map((value) => (
              <option value={value} key={value}>
                {words(value)}
              </option>
            ))}
          </select>
        </label>
        {["unassigned", "urgent", "stale"].map((name) => (
          <label key={name}>
            <input type="checkbox" name={name} /> {words(name)}
          </label>
        ))}
        <button type="submit">Filter cases</button>
      </form>
      {queue.view.kind === "loaded" && (
        <ul>
          {queue.view.page.items.map((item) => (
            <li key={item.id}>
              <button
                type="button"
                className="secondary"
                onClick={() => {
                  setID(item.id);
                  setRevision((n) => n + 1);
                }}
              >
                {item.id}
              </button>{" "}
              {[
                item.animal_type,
                item.situation,
                item.status,
                item.urgency,
                item.assigned ? "assigned" : "unassigned",
                ...(item.stale ? ["stale"] : []),
                ...(item.review_pending ? ["review requested"] : []),
              ]
                .map(words)
                .join(" · ")}
            </li>
          ))}
        </ul>
      )}
      <PageStatus list={queue} label="cases" />
      {id && <CaseView key={id + revision} id={id} refresh={refresh} canRemoveCase={canRemoveCase} onRemoved={removed} {...session} />}
    </section>
  );
}

function CaseView({
  id,
  refresh,
  canRemoveCase,
  onRemoved,
  ...session
}: CoverageSession & {
  id: string;
  refresh: () => void;
  canRemoveCase: boolean;
  onRemoved: () => void;
}) {
  const [detail, setDetail] = useState<CaseDetail | null>(null);
  const [error, setError] = useState("");
  const { onSessionExpired } = session;
  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const response = await staffRequest(`/cases/${id}`, { signal: controller.signal });
        const result: CaseDetail = await response.json();
        if (!controller.signal.aborted) setDetail(result);
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (failure instanceof StaffRequestError && failure.status === 401) {
          onSessionExpired();
          return;
        }
        setError(staffErrorMessage(failure));
      }
    }
    void load();
    return () => controller.abort();
  }, [id, onSessionExpired]);
  if (error)
    return (
      <>
        <p role="alert">{error}</p>
        <button type="button" onClick={refresh}>
          Retry case
        </button>
      </>
    );
  if (!detail) return <p role="status">Loading case…</p>;
  return (
    <article aria-label="Case detail">
      <h3>Case {id}</h3>
      <CaseFacts detail={detail} />
      <button type="button" className="secondary" onClick={refresh}>
        Refresh case
      </button>
      {!!detail.review_requests?.length && (
        <section>
          <h4>Reporter requests</h4>
          <ul>
            {detail.review_requests.map((r) => (
              <li key={r.id}>
                {words(r.type)} · {date(r.created_at)} · {words(r.reason)} {r.note}
              </li>
            ))}
          </ul>
        </section>
      )}
      <CaseActions detail={detail} refresh={refresh} canRemoveCase={canRemoveCase} onRemoved={onRemoved} {...session} />
      <StaffCasePhotos photos={detail.media ?? []} {...session} />
      {detail.reporter_id && <CaseChat id={id} reporterID={detail.reporter_id} {...session} />}
      <History id={id} onSessionExpired={onSessionExpired} />
    </article>
  );
}

export function CaseFacts({ detail: d }: { detail: CaseDetail }) {
  const facts = [
    ["Region", d.region_id],
    ["Status", `${words(d.status)} · version ${d.version}`],
    ["Report", `${words(d.animal_type)} · ${words(d.situation)} · ${d.urgency}`],
    ["Observed", date(d.observed_at)],
    ["Observations", d.observations.map(words).join(", ")],
    ["Location", d.location ? `${d.location.lat}, ${d.location.lon}` : null],
    ["Landmark", d.private_landmark],
    ["Description", d.description],
    ["Assigned to", d.assignment ? [d.assignment.responder_display_name, d.assignment.responder_id].filter(Boolean).join(" · ") : null],
    ["Outcome", d.outcome && words(d.outcome)],
    ["Outcome note", d.outcome_note],
    ["Cancellation reason", d.cancel_reason && words(d.cancel_reason)],
    ["Duplicate of", d.duplicate_of_case_id],
  ];
  return (
    <dl>
      {facts
        .filter(([, value]) => !!value)
        .map(([key, value]) => (
          <div key={key}>
            <dt>{key}</dt>
            <dd>{value}</dd>
          </div>
        ))}
    </dl>
  );
}

function History({ id, onSessionExpired }: { id: string; onSessionExpired: () => void }) {
  const history = useStaffPages<CaseEvent>(`/cases/${id}/events`, onSessionExpired);
  return (
    <section aria-label="Case history">
      <h4>Case history</h4>
      {history.view.kind === "loaded" && (
        <ol>
          {history.view.page.items.map((e) => (
            <li key={e.id}>
              <time dateTime={e.created_at}>{date(e.created_at)}</time> · {words(e.type)} {e.outcome && words(e.outcome)}
              {e.observation && (
                <p>
                  {e.observation.observations.map(words).join(", ")} {e.observation.private_note}
                </p>
              )}
            </li>
          ))}
        </ol>
      )}
      <PageStatus list={history} label="events" />
    </section>
  );
}
