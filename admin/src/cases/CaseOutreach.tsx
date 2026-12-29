import { useEffect, useState } from "react";
import { CommandForm, ReasonInput, reason } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { staffErrorMessage, staffRequest, StaffRequestError } from "../staffApi";
import type { Wire } from "./wire.generated";

type Outreach = Wire["StaffCaseOutreach"];
type Recipient = Wire["StaffCasePrompt"]["recipient"];
type Choice = { recipient: Recipient; action: "remind" | "contact" };
type View = { kind: "loading" } | { kind: "failed"; message: string } | { kind: "loaded"; data: Outreach };

const recipients = ["reporter", "current_assignee"] as const;
const labels = { reporter: "Reporter", current_assignee: "Current assignee" };
const fallback = "Ask the duty operator to review the assignment and arrange follow-up.";
export const channelUnavailable = `The participant inbox is unavailable. Refresh the case. ${fallback}`;

type OutreachProps = CoverageSession & {
  id: string;
  version: number;
  refresh: () => void;
  onUnavailable: (failure: StaffRequestError) => void;
  recheckCase: () => void;
};

export function CaseOutreach({ id, version, refresh, onUnavailable, recheckCase, ...session }: OutreachProps) {
  const [view, setView] = useState<View>({ kind: "loading" });
  const [choice, setChoice] = useState<Choice | null>(null);
  const { onSessionExpired } = session;
  const path = `/cases/${id}`;

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const response = await staffRequest(`${path}/outreach`, { signal: controller.signal });
        const data: Outreach = await response.json();
        if (controller.signal.aborted) return;
        if (data.version !== version) {
          setView({ kind: "failed", message: "The case changed. Refresh the case before contacting a participant." });
          return;
        }
        if (!Array.isArray(data.recipients) || !Array.isArray(data.messages) || data.messages.some((item) => !item)) {
          setView({ kind: "failed", message: `The follow-up status is incomplete. Refresh the case. ${fallback}` });
          return;
        }
        setView({ kind: "loaded", data });
      } catch (failure) {
        if (controller.signal.aborted) return;
        if (failure instanceof StaffRequestError) {
          if (failure.status === 401 || (failure.status === 403 && failure.code === "ACCESS_DENIED")) {
            onSessionExpired();
            return;
          }
          if (failure.status === 404) {
            onUnavailable(failure);
            return;
          }
        }
        setView({ kind: "failed", message: `Could not check the private inbox. ${staffErrorMessage(failure)} Refresh the case. ${fallback}` });
      }
    }
    void load();
    return () => controller.abort();
  }, [path, version, onSessionExpired, onUnavailable]);

  function rejected(failure: StaffRequestError) {
    if (failure.status === 409) {
      setView({ kind: "failed", message: "The case or task changed, or a request was already posted. Refresh the case to check." });
    } else if (failure.status === 404) {
      recheckCase();
    }
  }

  if (view.kind === "loading") return <p role="status">Checking for a stalled task…</p>;
  if (view.kind === "failed")
    return (
      <p role="alert" className="staff-error">
        {view.message}
      </p>
    );
  const { task_id, messages, recipients: available } = view.data;
  if (!task_id) return <p className="muted">No private follow-up is available. If a stalled task is open, ask the duty operator to review the assignment.</p>;
  const contact = choice?.action === "contact";
  return (
    <section aria-label="Stalled case follow-up" className="coverage-section">
      <h4>Stalled case follow-up</h4>
      <p>Each participant can receive one request for this task in their private app inbox. No push alert is sent. Refresh the case to check for replies.</p>
      <ul className="coverage-items">
        {recipients.map((recipient) => {
          const message = messages.find((item) => item.recipient === recipient);
          const label = labels[recipient];
          return (
            <li className="coverage-item" key={recipient}>
              <strong>{label}</strong>
              {message ? (
                <Posted message={message} />
              ) : !available.includes(recipient) ? (
                <p>Inbox unavailable. {fallback}</p>
              ) : choice ? (
                <p>Private inbox available.</p>
              ) : (
                <div className="staff-actions">
                  <button type="button" className="secondary" onClick={() => setChoice({ recipient, action: "remind" })}>
                    Remind {label.toLowerCase()}
                  </button>
                  <button type="button" className="secondary" onClick={() => setChoice({ recipient, action: "contact" })}>
                    Contact {label.toLowerCase()}
                  </button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {choice && (
        <CommandForm
          {...session}
          id="case-outreach"
          title={`${contact ? "Contact request" : "Reminder"} for ${labels[choice.recipient].toLowerCase()}`}
          label={contact ? "Post contact request" : "Post reminder"}
          freshProof={contact}
          onSaved={refresh}
          onRejected={rejected}
          onCancel={(changed) => (changed ? refresh() : setChoice(null))}
          readCommand={(data) => ({
            path: `${path}/${choice.action}`,
            method: "POST",
            version,
            outreachCaseID: id,
            body: { task_id, recipient: choice.recipient, reason: reason(data) } satisfies Wire["StaffCasePrompt"],
          })}
        >
          <p>
            {contact ? "Ask whether the participant needs help from an operator." : "Ask the participant whether they are still active."} The fixed message
            excludes case details, phone numbers and your internal reason.
          </p>
          <ReasonInput id="case-outreach-reason" />
        </CommandForm>
      )}
    </section>
  );
}

function Posted({ message }: { message: Outreach["messages"][number] }) {
  const replies = { need_help: "Replied asking for help.", still_active: "Replied that they are still active." };
  return (
    <p role="status">
      {message.type === "operator_reminder" ? "Reminder" : "Contact request"} posted to inbox{" "}
      <time dateTime={message.created_at}>{new Date(message.created_at).toLocaleString()}</time>.{" "}
      <strong>{message.reply ? replies[message.reply] : "No reply yet."}</strong>
    </p>
  );
}
