import { type FormEvent, useEffect, useRef, useState } from "react";
import { DeletionForm } from "../deletion/DeletionForm";
import { CommandForm, field, ReasonInput, reason, uuidPattern } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import { AssignmentForm } from "./AssignmentForm";
import { type CaseDetail, CaseFacts, words } from "./Cases";
import type { Wire } from "./wire.generated";

const titles = {
  assign: "Assign responder",
  release: "Release assignment",
  progress: "Record progress",
  complete: "Complete case",
  cancel: "Cancel case",
  reopen: "Reopen case",
  compare: "Compare duplicates",
  remove: "Request case removal",
} as const;
type Action = keyof typeof titles;

export function CaseActions({
  detail,
  refresh,
  canRemoveCase,
  onRemoved,
  ...session
}: CoverageSession & {
  detail: CaseDetail;
  refresh: () => void;
  canRemoveCase: boolean;
  onRemoved: () => void;
}) {
  const [action, setAction] = useState<Action | null>(null);
  const terminal = detail.status === "completed" || detail.status === "cancelled";
  const mayRemove =
    canRemoveCase && (terminal || ["open", "accepted", "in_progress"].includes(detail.status)) && Number.isSafeInteger(detail.version) && detail.version > 0;
  const actions: Action[] = terminal
    ? ["reopen", "compare"]
    : detail.assignment
      ? ["assign", "release", "progress", "complete", "cancel", "compare"]
      : ["assign", "complete", "cancel", "compare"];
  if (!action)
    return (
      <div className="staff-actions">
        {(mayRemove ? [...actions, "remove" as const] : actions).map((value) => (
          <button type="button" className="secondary" key={value} onClick={() => setAction(value)}>
            {value === "assign" && detail.assignment ? "Replace responder" : titles[value]}
          </button>
        ))}
      </div>
    );
  if (action === "remove")
    return mayRemove ? (
      <DeletionForm
        target={{ kind: "case", id: detail.id, version: detail.version }}
        {...session}
        onSaved={onRemoved}
        onCancel={(needsRefresh) => (needsRefresh ? refresh() : setAction(null))}
      />
    ) : null;
  if (action === "compare") return <Compare detail={detail} refresh={refresh} close={() => setAction(null)} {...session} />;
  if (action === "assign") return <AssignmentForm detail={detail} refresh={refresh} close={() => setAction(null)} {...session} />;
  const title = titles[action];
  return (
    <CommandForm
      id="case-action"
      title={title}
      label={title}
      freshProof
      {...session}
      onSaved={refresh}
      onCancel={(needsRefresh) => (needsRefresh ? refresh() : setAction(null))}
      readCommand={(data) => {
        const body: Record<string, string> = { reason: reason(data) };
        if (action === "progress") body.event = field(data, "event");
        if (action === "cancel") body.cancel_reason = field(data, "cancel_reason");
        if (action === "complete") {
          body.outcome = field(data, "outcome");
          body.outcome_note = field(data, "outcome_note");
          if (!body.outcome_note) throw new Error("Enter a short outcome note.");
        }
        return {
          path: `/cases/${detail.id}/${action}`,
          method: "POST",
          body,
          version: detail.version,
        };
      }}
    >
      {action === "progress" && (
        <Choice
          name="event"
          label="Milestone"
          values={["departed", "arrived", "animal_located", "animal_secured", "specialist_requested", "handover_recorded"]}
        />
      )}
      {action === "complete" && (
        <>
          <Choice
            name="outcome"
            label="Outcome"
            values={["assistance_provided", "handed_over", "not_found", "resolved_without_intervention", "deceased", "other"]}
          />
          <label>
            Outcome note
            <textarea name="outcome_note" required maxLength={1000} />
          </label>
        </>
      )}
      {action === "cancel" && (
        <Choice name="cancel_reason" label="Cancellation reason" values={["duplicate", "mistake", "withdrawn", "policy_violation", "other"]} />
      )}
      <ReasonInput id="case-action-reason" />
    </CommandForm>
  );
}

type ChoiceProps = { label: string } & (
  | { name: "event"; values: Wire["StaffCaseProgressRequest"]["event"][] }
  | { name: "outcome"; values: Wire["StaffCaseCompleteRequest"]["outcome"][] }
  | { name: "cancel_reason"; values: Wire["StaffCaseCancelRequest"]["cancel_reason"][] }
);

function Choice({ label, name, values }: ChoiceProps) {
  return (
    <label>
      {label}
      <select name={name} defaultValue="" required>
        <option value="" disabled>
          Select an option
        </option>
        {values.map((value) => (
          <option key={value} value={value}>
            {words(value)}
          </option>
        ))}
      </select>
    </label>
  );
}

function Compare({ detail, close, refresh, ...session }: CoverageSession & { detail: CaseDetail; close: () => void; refresh: () => void }) {
  const [pair, setPair] = useState<Wire["StaffCaseComparison"] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);
  async function compare(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const controller = new AbortController();
    pending.current?.abort();
    pending.current = controller;
    setError("");
    setBusy(true);
    try {
      const target = field(data, "target_case_id");
      if (target.toLowerCase() === detail.id.toLowerCase()) throw new Error("Select a different case to compare.");
      const response = await staffRequest(`/cases/${detail.id}/compare`, {
        method: "POST",
        body: { target_case_id: target, reason: reason(data) } satisfies Wire["StaffCaseCompare"],
        csrf: session.csrf,
        signal: controller.signal,
      });
      const result: Wire["StaffCaseComparison"] = await response.json();
      if (!controller.signal.aborted) setPair(result);
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof StaffRequestError && failure.status === 401) {
        session.onSessionExpired();
        return;
      }
      setError(
        failure instanceof StaffRequestError
          ? staffErrorMessage(failure)
          : failure instanceof Error && failure.message === "Select a different case to compare."
            ? failure.message
            : "The comparison could not be completed. Check both cases and the operational reason.",
      );
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  if (!pair)
    return (
      <form onSubmit={compare} className="coverage-editor">
        <h4>Compare duplicates</h4>
        <label>
          Main case ID
          <input name="target_case_id" pattern={uuidPattern} required />
        </label>
        <ReasonInput id="case-compare-reason" />
        {error && <p role="alert">{error}</p>}
        <div className="staff-actions">
          <button type="submit" disabled={busy}>
            Compare cases
          </button>
          <button type="button" className="secondary" onClick={close}>
            Cancel
          </button>
        </div>
      </form>
    );
  const mayMerge = [pair.source, pair.target].every((row) => ["open", "accepted", "in_progress"].includes(row.status));
  return (
    <section aria-label="Duplicate comparison">
      <h4>Source case · {pair.source.id}</h4>
      <CaseFacts detail={pair.source} />
      <h4>Main case · {pair.target.id}</h4>
      <CaseFacts detail={pair.target} />
      {mayMerge ? (
        <CommandForm
          id="case-merge"
          title="Close source as duplicate"
          label="Confirm merge"
          freshProof
          {...session}
          onSaved={refresh}
          onCancel={(needsRefresh) => (needsRefresh ? refresh() : close())}
          readCommand={(data) => ({
            method: "POST",
            path: `/cases/${pair.source.id}/merge`,
            version: pair.source.version,
            body: { target_case_id: pair.target.id, target_version: pair.target.version, reason: reason(data) } satisfies Wire["StaffCaseMergeRequest"],
          })}
        >
          <p>The source case will close as a duplicate of the main case. Its assignment will end.</p>
          <ReasonInput id="case-merge-reason" />
        </CommandForm>
      ) : (
        <>
          <p>Both cases must be active to merge.</p>
          <button type="button" onClick={close}>
            Close comparison
          </button>
        </>
      )}
    </section>
  );
}
