import { type FormEvent, useEffect, useRef, useState } from "react";
import { field } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

type ChatPage = {
  items: { id: string; sender_id: string; plain_text: string; sent_at: string }[];
  next_cursor: string | null;
  after_cursor: string;
};

export function CaseChat({ id, reporterID, csrf, onSessionExpired }: CoverageSession & { id: string; reporterID: string }) {
  const request = useRef<AbortController | null>(null);
  const [page, setPage] = useState<ChatPage | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => () => request.current?.abort(), []);

  async function load(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (request.current || (page && !page.next_cursor)) return;
    const reason = field(new FormData(event.currentTarget), "reason");
    if (!reason) {
      setError("Enter an operational reason for reading this chat.");
      return;
    }

    const controller = new AbortController();
    request.current = controller;
    setPage(null);
    setBusy(true);
    setError("");

    try {
      const response = await staffRequest(`/cases/${id}/messages/access`, {
        method: "POST",
        csrf,
        body: page ? { reason, after_cursor: page.after_cursor } : { reason },
        signal: controller.signal,
      });
      const result: ChatPage = await response.json();
      if (!controller.signal.aborted) setPage(result);
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof StaffRequestError && failure.status === 401) {
        onSessionExpired();
        return;
      }
      setError(staffErrorMessage(failure));
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setBusy(false);
      }
    }
  }

  function close(form: HTMLFormElement | null) {
    request.current?.abort();
    request.current = null;
    setBusy(false);
    setError("");
    setPage(null);
    form?.reset();
  }

  return (
    <section aria-labelledby="case-chat-heading">
      <h4 id="case-chat-heading">Private chat</h4>
      <form method="post" className="coverage-editor" onSubmit={load}>
        <label htmlFor="case-chat-reason">Reason for reading chat</label>
        <textarea
          id="case-chat-reason"
          name="reason"
          rows={2}
          maxLength={500}
          required
          autoComplete="off"
          readOnly={busy || page !== null}
          aria-describedby="case-chat-help"
        />
        <p id="case-chat-help" className="field-hint muted">
          Enter the complaint or coordination purpose without personal data. Each page is recorded in the staff audit log.
        </p>
        <div className="staff-actions">
          {(!page || page.next_cursor) && (
            <button type="submit" disabled={busy}>
              {page ? "Next chat page" : "Read private chat"}
            </button>
          )}
          {(busy || page) && (
            <button type="button" className="secondary" onClick={(event) => close(event.currentTarget.form)}>
              Close chat
            </button>
          )}
        </div>
      </form>
      {busy && <p role="status">Loading chat…</p>}
      {error && (
        <p role="alert" className="staff-error">
          {error}
        </p>
      )}
      {page &&
        (page.items.length ? (
          <ol>
            {page.items.map((message) => (
              <li key={message.id}>
                {message.sender_id === reporterID ? "Reporter" : "Responder"} ·{" "}
                <time dateTime={message.sent_at}>{new Date(message.sent_at).toLocaleString()}</time>
                <p className="case-chat-message">{message.plain_text}</p>
              </li>
            ))}
          </ol>
        ) : (
          <p role="status">No retained messages on this page.</p>
        ))}
    </section>
  );
}
