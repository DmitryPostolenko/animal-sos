import { type FormEvent, useEffect, useRef, useState } from "react";
import { field } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

type Contact = { type: "email" | "phone"; value: string };

export function VerificationContact({ id, reviewArea, csrf, onSessionExpired }: CoverageSession & { id: string; reviewArea: boolean }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [contact, setContact] = useState<Contact | null>(null);
  const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);
  const proof = useRef<HTMLInputElement>(null);

  useEffect(() => () => pending.current?.abort(), []);

  function close() {
    pending.current?.abort();
    pending.current = null;
    setBusy(false);
    setContact(null);
    setError("");
    setOpen(false);
  }

  async function reveal(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending.current) {
      return;
    }
    const data = new FormData(event.currentTarget);
    if (proof.current) {
      proof.current.value = "";
    }
    const purpose = reviewArea ? "Contact for responder area proposal verification" : "Contact for responder application verification";
    const controller = new AbortController();
    const { signal } = controller;
    pending.current = controller;
    setBusy(true);
    setError("");
    try {
      await staffRequest("/auth/step-up", { method: "POST", body: { code: field(data, "code") }, csrf, signal });
      if (signal.aborted) {
        return;
      }
      const response = await staffRequest(`/responders/${id}/contact`, { method: "POST", body: { reason: purpose }, csrf, signal });
      const result: Contact = await response.json();
      if (!signal.aborted) {
        setContact(result);
      }
    } catch (requestError) {
      if (!signal.aborted) {
        if (requestError instanceof StaffRequestError && requestError.status === 401 && requestError.code !== "STAFF_MFA_INVALID") {
          onSessionExpired();
        } else {
          setError(staffErrorMessage(requestError));
        }
      }
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        setBusy(false);
      }
    }
  }

  if (!open) {
    return (
      <button type="button" className="secondary" onClick={() => setOpen(true)}>
        Request verification contact
      </button>
    );
  }
  if (contact) {
    return (
      <div className="coverage-editor">
        <p role="status">
          {contact.type === "email" ? "Verification email" : "Verification phone"} <strong>{contact.value}</strong>
        </p>
        <button type="button" className="secondary" onClick={close}>
          Hide verification contact
        </button>
      </div>
    );
  }
  return (
    <form method="post" className="coverage-editor" aria-labelledby="responder-contact-title" onSubmit={reveal}>
      <h4 id="responder-contact-title">Verify applicant contact</h4>
      <fieldset disabled={busy}>
        <p className="field-hint muted">
          The audit log records that the contact was requested to verify the {reviewArea ? "service area proposal" : "application"}.
        </p>
        <label htmlFor="responder-contact-code">Fresh authenticator code</label>
        <input id="responder-contact-code" ref={proof} name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" required />
      </fieldset>
      {error && (
        <p className="staff-error" role="alert">
          {error}
        </p>
      )}
      <div className="staff-actions">
        <button type="submit" disabled={busy}>
          Reveal verification contact
        </button>
        <button type="button" className="secondary" onClick={close}>
          Cancel
        </button>
        {busy && <p role="status">Checking access…</p>}
      </div>
    </form>
  );
}
