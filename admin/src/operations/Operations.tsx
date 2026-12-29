import { type FormEvent, useEffect, useState } from "react";
import { words } from "../cases/Cases";
import type { Wire } from "../cases/wire.generated";
import { DeletionJobs } from "../deletion/DeletionJobs";
import { CommandForm, field, PageStatus, ReasonInput, reason, uuidPattern } from "../regional/CoverageFields";
import { type CoverageSession, useStaffPages } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

type OperatorTask = {
  id: string;
  region_id: string;
  kind: string;
  case_id: string | null;
  created_at: string;
  due_at: string | null;
  state: "open" | "resolved";
};

type Job = {
  id: string;
  region_id: string | null;
  kind: string;
  state: "ready" | "running" | "retrying" | "failed" | "succeeded" | "cancelled";
  attempts: number;
  due_at: string;
  last_safe_error: string | null;
};

type Summary = Wire["StaffOperationsSummary"];

const taskKinds = [
  "no_candidates",
  "no_response",
  "stalled",
  "restricted_review",
  "assignment_hold",
  "voluntary_release",
  "assignment_handoff",
  "account_deletion_review",
  "case_reopen_review",
  "moderation_appeal",
];
const jobKinds = ["dispatch", "notification_delivery", "media_processing", "case_escalation", "deletion", "retention"];
const retryableFailures = ["ATTEMPTS_EXHAUSTED", "TRANSIENT", "THROTTLED", "PROVIDER_AUTH", "TOKEN_UNAVAILABLE"];

export function Operations(props: CoverageSession & { onCase: (id: string) => void; isAdmin: boolean; scopedRegions: string[] }) {
  const [tab, setTab] = useState<"tasks" | "jobs" | "deletion">("tasks");
  const canViewDeletion = props.isAdmin || props.scopedRegions.length > 0;
  return (
    <section aria-label="Operations">
      <h2>Operations</h2>
      <nav className="staff-actions" aria-label="Operations views">
        <button type="button" aria-pressed={tab === "tasks"} className={tab === "tasks" ? undefined : "secondary"} onClick={() => setTab("tasks")}>
          Operator tasks
        </button>
        <button type="button" aria-pressed={tab === "jobs"} className={tab === "jobs" ? undefined : "secondary"} onClick={() => setTab("jobs")}>
          Delivery jobs
        </button>
        {canViewDeletion && (
          <button type="button" aria-pressed={tab === "deletion"} className={tab === "deletion" ? undefined : "secondary"} onClick={() => setTab("deletion")}>
            Deletion jobs
          </button>
        )}
      </nav>
      {tab === "tasks" && <OperatorTasks {...props} />}
      {tab === "jobs" && <JobQueue csrf={props.csrf} onSessionExpired={props.onSessionExpired} />}
      {tab === "deletion" && canViewDeletion && <DeletionJobs {...props} />}
    </section>
  );
}

function QueueFilters({ kinds, states, onFilter }: { kinds: string[]; states: string[]; onFilter: (query: string) => void }) {
  function apply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const params = new URLSearchParams();
    for (const name of ["region_id", "kind", "state"]) {
      const value = field(data, name);
      if (value) params.set(name, value);
    }
    onFilter(params.toString());
  }
  return (
    <form onSubmit={apply} className="coverage-editor">
      <label>
        Region ID <input name="region_id" pattern={uuidPattern} />
      </label>
      <label>
        Type{" "}
        <select name="kind" defaultValue="">
          <option value="">All types</option>
          {kinds.map((kind) => (
            <option value={kind} key={kind}>
              {words(kind)}
            </option>
          ))}
        </select>
      </label>
      <label>
        State{" "}
        <select name="state" defaultValue="">
          <option value="">All states</option>
          {states.map((state) => (
            <option value={state} key={state}>
              {words(state)}
            </option>
          ))}
        </select>
      </label>
      <button type="submit">Apply filters</button>
    </form>
  );
}

function OperatorTasks({ onCase, ...session }: CoverageSession & { onCase: (id: string) => void }) {
  const list = useStaffPages<OperatorTask>("/operator-tasks", session.onSessionExpired);
  const [task, setTask] = useState<OperatorTask | null>(null);
  function refresh() {
    setTask(null);
    list.load();
  }
  return (
    <section aria-label="Operator task queue">
      <QueueFilters
        kinds={taskKinds}
        states={["open", "resolved"]}
        onFilter={(query) => {
          setTask(null);
          list.load(query);
        }}
      />
      {task && (
        <CommandForm
          {...session}
          key={task.id}
          id="resolve-operator-task"
          title={`Resolve ${words(task.kind)} task`}
          label="Resolve task"
          onSaved={refresh}
          onCancel={(changed) => (changed ? refresh() : setTask(null))}
          readCommand={(data) => ({ path: `/operator-tasks/${task.id}/resolve`, method: "POST", body: { reason: reason(data) } })}
        >
          <ReasonInput id="operator-task-reason" />
        </CommandForm>
      )}
      {list.view.kind === "loaded" && (
        <ul>
          {list.view.page.items.map((item) => (
            <li key={item.id}>
              <strong>{words(item.kind)}</strong> · {item.state} · Region {item.region_id}
              {item.state === "open" && item.kind === "assignment_hold" && (
                <p>
                  The primary slot remains occupied. The responder lost access to the case and chat. Review the case and restore visibility when safe. This task
                  closes automatically when access returns or the assignment ends.
                </p>
              )}
              {item.state === "open" && item.kind === "voluntary_release" && (
                <p>A responder stepped down. Check the current assignment before acknowledging this notice.</p>
              )}
              {item.state === "open" && item.kind === "stalled" && (
                <p>Open the case to request an update or check replies. Resolving this task ends follow-up and does not confirm contact.</p>
              )}
              {item.state === "open" && item.kind === "restricted_review" && (
                <p>This case is outside public matching. Review the case before acknowledging it. Resolving this task does not publish the case.</p>
              )}
              <div>
                Created {new Date(item.created_at).toLocaleString()}
                {item.due_at && ` · Due ${new Date(item.due_at).toLocaleString()}`}
              </div>
              <div className="staff-actions">
                {item.case_id && (
                  <button
                    type="button"
                    className="secondary"
                    disabled={!!task}
                    onClick={() => {
                      if (item.case_id) onCase(item.case_id);
                    }}
                  >
                    Open case {item.case_id}
                  </button>
                )}
                {item.state === "open" && item.kind !== "assignment_hold" && (
                  <button type="button" className="secondary" disabled={!!task} onClick={() => setTask(item)}>
                    Resolve
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
      {!task && <PageStatus list={list} label="operator tasks" />}
    </section>
  );
}

function JobQueue(session: CoverageSession) {
  const list = useStaffPages<Job>("/jobs", session.onSessionExpired);
  const [job, setJob] = useState<Job | null>(null);
  const [revision, setRevision] = useState(0);
  const region = new URLSearchParams(list.query.filters).get("region_id");
  function refresh() {
    setJob(null);
    setRevision((n) => n + 1);
    list.load();
  }
  return (
    <section aria-label="Delivery job queue">
      <JobSummary key={`${region}:${revision}`} region={region} onSessionExpired={session.onSessionExpired} onRetry={() => setRevision((n) => n + 1)} />
      <QueueFilters
        kinds={jobKinds}
        states={["ready", "running", "retrying", "failed", "succeeded", "cancelled"]}
        onFilter={(query) => {
          setJob(null);
          list.load(query);
        }}
      />
      {job && (
        <CommandForm
          {...session}
          key={job.id}
          id="retry-job"
          title={`Requeue ${words(job.kind)} job`}
          label="Requeue job"
          freshProof
          onSaved={refresh}
          onCancel={(changed) => (changed ? refresh() : setJob(null))}
          readCommand={(data) => ({ path: `/jobs/${job.id}/requeue`, method: "POST", body: { reason: reason(data) } })}
        >
          <ReasonInput id="job-requeue-reason" />
        </CommandForm>
      )}
      {list.view.kind === "loaded" && (
        <ul>
          {list.view.page.items.map((item) => (
            <li key={item.id}>
              <strong>{words(item.kind)}</strong> · {item.state} · {item.attempts} attempts
              <div>
                {item.id} · {item.region_id ? `Region ${item.region_id}` : "Global"}
              </div>
              <div>
                Due {new Date(item.due_at).toLocaleString()}
                {item.last_safe_error && ` · ${words(item.last_safe_error.toLowerCase())}`}
              </div>
              {item.state === "failed" && item.last_safe_error && retryableFailures.includes(item.last_safe_error) && (
                <button type="button" className="secondary" disabled={!!job} onClick={() => setJob(item)}>
                  Review retry
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {!job && <PageStatus list={list} label="jobs" />}
    </section>
  );
}

function JobSummary({ region, onSessionExpired, onRetry }: { region: string | null; onSessionExpired: () => void; onRetry: () => void }) {
  const [summary, setSummary] = useState<Summary | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    async function fetchSummary() {
      try {
        const path = region ? `/operations?${new URLSearchParams({ region_id: region })}` : "/operations";
        const reply = await staffRequest(path, { signal: controller.signal });
        const result: Summary = await reply.json();
        if (!controller.signal.aborted) setSummary(result);
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (failure instanceof StaffRequestError && failure.status === 401) {
          onSessionExpired();
        } else {
          setError(staffErrorMessage(failure));
        }
      }
    }
    void fetchSummary();
    return () => controller.abort();
  }, [region, onSessionExpired]);
  if (error)
    return (
      <>
        <p role="alert">{error}</p>
        <button type="button" className="secondary" onClick={onRetry}>
          Retry summary
        </button>
      </>
    );
  if (!summary) return <p role="status">Loading delivery summary…</p>;
  return (
    <section aria-label="Delivery summary">
      <h3>Notification backlog</h3>
      <NotificationBacklog snapshot={summary.notification_backlog} />
      <dl className="services">
        <div className="service">
          <dt>Failed jobs</dt>
          <dd>{summary.failed_jobs}</dd>
        </div>
        <div className="service">
          <dt>Undelivered notification jobs (including scheduled and failed)</dt>
          <dd>{summary.undelivered_notifications}</dd>
        </div>
        <div className="service">
          <dt>Oldest pending job due (all types)</dt>
          <dd>{summary.oldest_pending_job_due_at ? new Date(summary.oldest_pending_job_due_at).toLocaleString() : "None"}</dd>
        </div>
      </dl>
      <button type="button" className="secondary" onClick={onRetry}>
        Refresh summary
      </button>
    </section>
  );
}

function NotificationBacklog({ snapshot }: { snapshot: Summary["notification_backlog"] }) {
  // An unavailable or older summary must not look like an empty queue.
  if (
    typeof snapshot?.warning !== "boolean" ||
    !Number.isFinite(Date.parse(snapshot.observed_at)) ||
    ![snapshot.due_jobs, snapshot.oldest_overdue_seconds].every((n) => Number.isSafeInteger(n) && n >= 0) ||
    ![snapshot.warning_jobs, snapshot.warning_seconds].every((n) => Number.isSafeInteger(n) && n > 0)
  ) {
    return <p role="alert">Notification backlog unavailable.</p>;
  }
  return (
    <>
      <p className="summary" data-state={snapshot.warning ? "warning" : undefined} role="status">
        {snapshot.warning ? "Backlog warning" : "Below warning thresholds"}: {snapshot.due_jobs} {snapshot.due_jobs === 1 ? "job" : "jobs"} due
        {snapshot.due_jobs > 0 && ` · oldest ${snapshot.oldest_overdue_seconds} s overdue`}
      </p>
      <p>
        As of <time dateTime={snapshot.observed_at}>{new Date(snapshot.observed_at).toLocaleString()}</time>. Rehearsal warning at {snapshot.warning_jobs} jobs
        or {snapshot.warning_seconds} s overdue. Counts work due in this region or staff scope, not confirmed deliveries.
      </p>
    </>
  );
}
