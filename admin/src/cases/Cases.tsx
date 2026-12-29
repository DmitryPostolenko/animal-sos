import { type FormEvent, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { PageStatus } from "../regional/CoverageFields";
import { type CoverageSession, StaffWrites, useStaffPages } from "../regional/staffCoverage";
import { staffErrorMessage, staffRequest, StaffRequestError } from "../staffApi";
import { ModerationActions } from "../moderation/ModerationActions";
import { CaseActions } from "./CaseActions";
import { CaseChat } from "./CaseChat";
import { CaseOutreach, channelUnavailable } from "./CaseOutreach";
import { StaffCasePhotos } from "./CasePhotos";
import { CaseRegionFilter } from "./CaseRegionFilter";
import { caseFilterQuery, caseFiltersFromForm, type CaseRoute, caseRouteHash, caseStatuses } from "./caseRoute";
import type { Wire } from "./wire.generated";

type CaseItem = Wire["StaffCaseSummaryPage"]["items"][number];
export type CaseDetail = Wire["StaffCase"];
type CaseEvent = Wire["CaseEventList"]["items"][number];

export function words(value: string) {
  return value.replaceAll("_", " ");
}
function date(value: string) {
  return new Date(value).toLocaleString();
}

export function Cases({
  route,
  onRoute,
  canRemoveCase,
  ...session
}: CoverageSession & { route: CaseRoute; onRoute: (route: CaseRoute) => void; canRemoveCase: boolean }) {
  const queue = useStaffPages<CaseItem>("/cases", session.onSessionExpired, { initialFilters: caseFilterQuery(route.filters) });
  const id = route.caseID;
  const [revision, setRevision] = useState(0);
  const [notice, setNotice] = useState("");
  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const filters = caseFiltersFromForm(new FormData(event.currentTarget));
    onRoute({ filters });
    if (caseFilterQuery(filters) === caseFilterQuery(route.filters)) queue.load();
  }
  function refresh() {
    setRevision((n) => n + 1);
    queue.load(queue.query.filters, queue.query.cursor);
  }
  function removed() {
    onRoute({ filters: route.filters });
    setNotice("Case removal requested.");
    queue.load();
  }
  return (
    <section aria-label="Case coordination">
      <h2>Case coordination</h2>
      {notice && <p role="status">{notice}</p>}
      <form onSubmit={applyFilters} className="coverage-editor">
        <CaseRegionFilter initialRegion={route.filters.regionID} onSessionExpired={session.onSessionExpired} />
        <label>
          Status{" "}
          <select name="status" defaultValue={route.filters.status ?? ""}>
            <option value="">All statuses</option>
            {caseStatuses.map((value) => (
              <option value={value} key={value}>
                {words(value)}
              </option>
            ))}
          </select>
        </label>
        {(["unassigned", "urgent", "stale"] as const).map((name) => (
          <label key={name}>
            <input type="checkbox" name={name} defaultChecked={route.filters[name]} /> {words(name)}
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
                  onRoute({ ...route, caseID: item.id });
                  if (item.id === id) setRevision((n) => n + 1);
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
      {id && <CaseView key={`${caseRouteHash(route)}:${revision}`} id={id} refresh={refresh} canRemoveCase={canRemoveCase} onRemoved={removed} {...session} />}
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
  const [rechecks, setRechecks] = useState(0);
  const outreachUnavailable = useCallback((failure: StaffRequestError) => {
    setDetail(null);
    setError(staffErrorMessage(failure));
  }, []);
  // A 404 on POST can also mean lost case scope. Clear the old card before checking the case once.
  const recheckCase = useCallback(() => {
    setDetail(null);
    setRechecks((count) => count + 1);
  }, []);
  const { notices } = useContext(StaffWrites);
  const previous = useRef(notices);
  useLayoutEffect(() => {
    // A workspace retry has no original form. Only react to new results for this open case.
    const changed = notices.some((item) => "recheckCaseID" in item && item.recheckCaseID === id && !previous.current.includes(item));
    previous.current = notices;
    if (changed) recheckCase();
  }, [notices, id, recheckCase]);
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
        if (failure instanceof StaffRequestError && (failure.status === 401 || (rechecks > 0 && failure.status === 403 && failure.code === "ACCESS_DENIED"))) {
          onSessionExpired();
          return;
        }
        setError(staffErrorMessage(failure));
      }
    }
    void load();
    return () => controller.abort();
  }, [id, onSessionExpired, rechecks]);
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
      {detail.moderation_state === "under_review" && detail.visibility === "restricted" && (
        <ModerationActions
          id="restore-visibility"
          {...session}
          onSaved={refresh}
          onRefresh={refresh}
          actions={[
            {
              label: "Restore case visibility",
              path: `/cases/${id}/moderation`,
              version: detail.version,
              effect:
                "Reapply the normal visibility rules. An eligible responder on hold can regain access. Cases restricted by their situation remain private.",
              result: "Normal visibility rules restored.",
              body: { action: "restore" },
            },
          ]}
        />
      )}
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
      {rechecks > 0 ? (
        <p role="alert" className="staff-error">
          {channelUnavailable}
        </p>
      ) : (
        (detail.status === "accepted" || detail.status === "in_progress") && (
          <CaseOutreach id={id} version={detail.version} refresh={refresh} onUnavailable={outreachUnavailable} recheckCase={recheckCase} {...session} />
        )
      )}
      <StaffCasePhotos photos={detail.media ?? []} {...session} />
      {detail.reporter_id && <CaseChat id={id} reporterID={detail.reporter_id} {...session} />}
      <History id={id} onSessionExpired={onSessionExpired} />
    </article>
  );
}

export function CaseFacts({ detail: d }: { detail: CaseDetail }) {
  const facts = [
    ["Region", d.region_id],
    ["Visibility", d.visibility && words(d.visibility)],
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
