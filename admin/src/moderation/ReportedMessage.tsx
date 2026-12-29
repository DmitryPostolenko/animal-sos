import { type FormEvent, useLayoutEffect, useRef, useState } from "react";
import { field } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

type MessageView = { kind: "closed"; error?: string } | { kind: "loading" } | { kind: "open"; text: string; sentAt: string };

export function ReportedMessage({ reportId, messageId, csrf, onSessionExpired }: CoverageSession & { reportId: string; messageId: string }) {
  const [view, setView] = useState<MessageView>({ kind: "closed" });
  const request = useRef<AbortController | null>(null);

  useLayoutEffect(() => () => request.current?.abort(), []);

  function close() {
    request.current?.abort();
    request.current = null;
    setView({ kind: "closed" });
  }

  async function read(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (request.current || view.kind !== "closed") return;
    const reason = field(new FormData(event.currentTarget), "reason");
    if (!reason) {
      setView({ kind: "closed", error: "Enter a reason for reading this message." });
      return;
    }

    const controller = new AbortController();
    request.current = controller;
    setView({ kind: "loading" });
    try {
      const response = await staffRequest(`/reports/${reportId}/message/access`, {
        method: "POST",
        csrf,
        body: { reason },
        signal: controller.signal,
      });
      const result: { message_id: unknown; plain_text: unknown; sent_at: unknown } = await response.json();
      if (controller.signal.aborted) return;
      const { message_id, plain_text, sent_at } = result;
      if (
        response.status !== 200 ||
        typeof message_id !== "string" ||
        message_id !== messageId ||
        typeof plain_text !== "string" ||
        !plain_text.trim() ||
        Array.from(plain_text).length > 2000 ||
        typeof sent_at !== "string" ||
        !Number.isFinite(Date.parse(sent_at))
      ) {
        setView({ kind: "closed", error: "The reported message could not be verified." });
        return;
      }
      setView({ kind: "open", text: plain_text, sentAt: sent_at });
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof StaffRequestError && failure.status === 401) {
        onSessionExpired();
        return;
      }
      const unavailable = failure instanceof StaffRequestError && failure.status === 404;
      setView({ kind: "closed", error: unavailable ? "The reported message is no longer available for review." : staffErrorMessage(failure) });
    } finally {
      if (!controller.signal.aborted) request.current = null;
    }
  }

  return (
    <section aria-labelledby="reported-message-heading">
      <h5 id="reported-message-heading">Reported message</h5>
      {view.kind === "closed" ? (
        <form method="post" className="coverage-editor" onSubmit={read}>
          <label htmlFor="reported-message-reason">Reason for reading this message</label>
          <textarea id="reported-message-reason" name="reason" rows={2} maxLength={500} required autoComplete="off" aria-describedby="reported-message-help" />
          <p id="reported-message-help" className="field-hint muted">
            Each successful read is audited. Describe the review purpose without message text or personal data.
          </p>
          {view.error && (
            <p role="alert" className="staff-error">
              {view.error}
            </p>
          )}
          <button type="submit">Read reported message</button>
        </form>
      ) : (
        <>
          {view.kind === "loading" ? (
            <p role="status">Loading reported message…</p>
          ) : (
            <>
              <p role="status">
                Message sent <time dateTime={view.sentAt}>{new Date(view.sentAt).toLocaleString()}</time>
              </p>
              <p className="case-chat-message" dir="auto">
                {view.text}
              </p>
            </>
          )}
          <button type="button" className="secondary" onClick={close}>
            Close message
          </button>
        </>
      )}
    </section>
  );
}
