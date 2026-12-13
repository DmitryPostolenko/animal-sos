import { CommandForm, field, PageStatus, ReasonInput, reason } from "../regional/CoverageFields";
import { type CoverageSession, useStaffPages } from "../regional/staffCoverage";
import type { CaseDetail } from "./Cases";
import type { Wire } from "./wire.generated";

type Candidate = Wire["StaffAssignmentCandidatePage"]["items"][number];
type AssignmentProps = CoverageSession & { detail: CaseDetail; refresh: () => void; close: () => void };

export function AssignmentForm({ detail, refresh, close, ...session }: AssignmentProps) {
  const path = `/cases/${detail.id}`;
  const candidates = useStaffPages<Candidate>(`${path}/assignment-candidates`, session.onSessionExpired, { version: detail.version });
  const title = detail.assignment ? "Replace responder" : "Assign responder";
  const status = <PageStatus list={candidates} label="eligible responders" />;
  if (candidates.view.kind !== "loaded" || candidates.view.page.items.length === 0) {
    return (
      <section aria-label={title}>
        <h4>{title}</h4>
        {status}
        <button type="button" className="secondary" onClick={close}>
          Cancel
        </button>
      </section>
    );
  }

  const { items } = candidates.view.page;
  return (
    <CommandForm
      id="case-action"
      title={title}
      label={title}
      freshProof
      {...session}
      onSaved={refresh}
      onCancel={(needsRefresh) => (needsRefresh ? refresh() : close())}
      readCommand={(data) => {
        const responder = field(data, "responder_id");
        if (!items.some((item) => item.responder_id === responder)) throw new Error("Choose an eligible responder.");
        return {
          path: `${path}/assign`,
          method: "POST",
          body: {
            responder_id: responder,
            reason: reason(data),
            ...(detail.assignment && { replace_active_assignment: true }),
          } satisfies Wire["StaffCaseAssignRequest"],
          version: detail.version,
          accessDeniedMessage: "Eligibility or staff access may have changed. Refresh the list and check your access before trying again.",
        };
      }}
    >
      <label>
        Eligible responder
        <select name="responder_id" defaultValue="" required>
          <option value="" disabled>
            Choose a responder
          </option>
          {items.map((item) => (
            <option key={item.responder_id} value={item.responder_id}>
              {item.display_name || "Volunteer"} · {item.responder_id.slice(0, 8)}
            </option>
          ))}
        </select>
      </label>
      {status}
      <ReasonInput id="case-action-reason" />
    </CommandForm>
  );
}
