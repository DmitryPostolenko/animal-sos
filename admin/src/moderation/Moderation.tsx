import { type FormEvent, useState } from "react";
import type { Wire } from "../cases/wire.generated";
import { field, PageStatus, uuidPattern } from "../regional/CoverageFields";
import { type CoverageSession, useStaffPages } from "../regional/staffCoverage";
import { PhotoModeration } from "./ModerationActions";
import { type ReportSummary, ReportView, reportStatuses, reportTargets } from "./ReportView";

export function Moderation(session: CoverageSession) {
  const [queue, setQueue] = useState<"reports" | "photos">("reports");
  return (
    <section aria-label="Moderation">
      <h2>Moderation</h2>
      <nav className="staff-actions" aria-label="Moderation queues">
        <button type="button" className={queue === "reports" ? undefined : "secondary"} aria-pressed={queue === "reports"} onClick={() => setQueue("reports")}>
          Reports
        </button>
        <button type="button" className={queue === "photos" ? undefined : "secondary"} aria-pressed={queue === "photos"} onClick={() => setQueue("photos")}>
          Photos
        </button>
      </nav>
      {queue === "reports" ? <ReportQueue {...session} /> : <PhotoQueue {...session} />}
    </section>
  );
}

function FilterSelect({ label, name, values }: { label: string; name: string; values: readonly string[] }) {
  return (
    <label>
      {label}
      <select name={name} defaultValue="">
        <option value="">All</option>
        {values.map((value) => (
          <option key={value} value={value}>
            {name === "target_type" ? reportTargets[value as keyof typeof reportTargets] : value.replaceAll("_", " ")}
          </option>
        ))}
      </select>
    </label>
  );
}

function queueFilters(event: FormEvent<HTMLFormElement>, names: string[]) {
  event.preventDefault();
  const data = new FormData(event.currentTarget);
  const params = new URLSearchParams();
  for (const name of names) {
    const value = field(data, name);
    if (value) params.set(name, value);
  }
  return params.toString();
}

function ReportQueue(session: CoverageSession) {
  const list = useStaffPages<ReportSummary>("/reports", session.onSessionExpired);
  const [report, setReport] = useState("");
  return (
    <>
      <form
        className="coverage-editor"
        onSubmit={(event) => {
          setReport("");
          list.load(queueFilters(event, ["region_id", "status", "target_type", "appeal_status"]));
        }}
      >
        <label>
          Region ID
          <input name="region_id" pattern={uuidPattern} />
        </label>
        <FilterSelect label="Report status" name="status" values={reportStatuses} />
        <FilterSelect label="Reported item type" name="target_type" values={Object.keys(reportTargets)} />
        <FilterSelect label="Appeal status" name="appeal_status" values={reportStatuses} />
        <button type="submit">Filter reports</button>
      </form>
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul aria-label="Reports queue">
          {list.view.page.items.map((row) => (
            <li key={row.id}>
              <button type="button" className="secondary" onClick={() => setReport(row.id)} aria-expanded={report === row.id}>
                {row.id}
              </button>{" "}
              {reportTargets[row.target_type]} · {row.category.replaceAll("_", " ")} · {row.status.replaceAll("_", " ")} ·{" "}
              <time dateTime={row.created_at}>{new Date(row.created_at).toLocaleString()}</time> · Region {row.region_id}
              {row.appeal_status && <> · Appeal {row.appeal_status.replaceAll("_", " ")}</>}
            </li>
          ))}
        </ul>
      )}
      <PageStatus
        list={{
          ...list,
          load: (filters, cursor) => {
            setReport("");
            list.load(filters, cursor);
          },
        }}
        label="reports"
      />
      {report && (
        <ReportView
          key={report}
          id={report}
          onClose={() => setReport("")}
          onQueueRefresh={() => list.load(list.query.filters, list.query.cursor)}
          {...session}
        />
      )}
    </>
  );
}

type PhotoSummary = Wire["StaffMediaReviewItemPage"]["items"][number];

function PhotoQueue(session: CoverageSession) {
  const list = useStaffPages<PhotoSummary>("/media", session.onSessionExpired);
  const [photo, setPhoto] = useState<PhotoSummary | null>(null);
  const [notice, setNotice] = useState("");

  function refresh() {
    setPhoto(null);
    list.load(list.query.filters, list.query.cursor);
  }

  return (
    <>
      <form
        className="coverage-editor"
        onSubmit={(event) => {
          setPhoto(null);
          setNotice("");
          list.load(queueFilters(event, ["region_id", "moderation_state"]));
        }}
      >
        <label>
          Region ID
          <input name="region_id" pattern={uuidPattern} />
        </label>
        <FilterSelect label="Moderation state" name="moderation_state" values={["pending", "allowed_restricted", "blocked"]} />
        <button type="submit">Filter photos</button>
      </form>
      {notice && <p role="status">{notice}</p>}
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul aria-label="Photos queue">
          {list.view.page.items.map((row) => (
            <li key={row.id}>
              <button
                type="button"
                className="secondary"
                aria-expanded={photo?.id === row.id}
                onClick={() => {
                  setNotice("");
                  setPhoto(row);
                }}
              >
                {row.id}
              </button>{" "}
              Case {row.case_id} · Region {row.region_id} · {row.processing_state} · {row.moderation_state.replaceAll("_", " ")} ·{" "}
              {row.sensitivity.replaceAll("_", " ")} · <time dateTime={row.created_at}>{new Date(row.created_at).toLocaleString()}</time>
            </li>
          ))}
        </ul>
      )}
      <PageStatus
        list={{
          ...list,
          load: (filters, cursor) => {
            setPhoto(null);
            setNotice("");
            list.load(filters, cursor);
          },
        }}
        label="photos"
      />
      {photo && (
        <article aria-label="Photo detail">
          <h3>Photo {photo.id}</h3>
          <button type="button" className="secondary" onClick={() => setPhoto(null)}>
            Close photo
          </button>
          <PhotoModeration
            key={photo.id}
            id={photo.id}
            canReview={photo.processing_state === "ready" && photo.moderation_state !== "blocked" && photo.sensitivity !== "prohibited"}
            onSaved={(message) => {
              setNotice(message);
              refresh();
            }}
            onRefresh={refresh}
            {...session}
          />
        </article>
      )}
    </>
  );
}
