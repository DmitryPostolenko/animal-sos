import { type FormEvent, type ReactNode, useEffect, useRef, useState } from "react";
import { DeletionDate, DeletionExceptions, type DeletionReceipt } from "../deletion/deletionStatus";

type Challenge = {
  challenge_id: string;
  expires_at: string;
  resend_after: string;
};

type Stage = { kind: "email" } | { kind: "confirm"; email: string; challenge: Challenge } | { kind: "received"; receipt: DeletionReceipt };

class DeletionRequestError extends Error {
  constructor(readonly status: number) {
    super("Account deletion request failed");
  }
}

async function request<T>(path: "email/challenge" | "request", payload: object): Promise<T> {
  const response = await fetch(`/api/v1/account-deletion/${path}`, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json" },
    body: JSON.stringify(payload),
    cache: "no-store",
    credentials: "omit",
    redirect: "error",
    signal: AbortSignal.timeout(10000),
  });
  if (response.status !== 202) throw new DeletionRequestError(response.status);
  return response.json();
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function validTime(value: string) {
  return typeof value === "string" && Number.isFinite(Date.parse(value));
}

export function DeletionHelp() {
  return (
    <aside aria-label="Privacy and deletion help">
      <p>
        <a href="/privacy" target="_blank" rel="noopener noreferrer">
          Privacy Notice
        </a>
      </p>
      <p>
        If you cannot access your email, your code does not arrive or you are unsure whether your request went through, see{" "}
        <a href="/deletion-help" target="_blank" rel="noopener noreferrer">
          account deletion help
        </a>
        . Never share a verification code with support.
      </p>
    </aside>
  );
}

export function AccountDeletionPage({ help }: { help?: ReactNode }) {
  const [stage, setStage] = useState<Stage>({ kind: "email" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const inFlight = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const challenge = stage.kind === "confirm" ? stage.challenge : null;
  const [resendReady, setResendReady] = useState<Challenge | null>(null);

  useEffect(() => {
    if (!challenge) return;
    const delay = Math.max(0, Date.parse(challenge.resend_after) - Date.now());
    const timer = window.setTimeout(() => setResendReady(challenge), delay);
    return () => window.clearTimeout(timer);
  }, [challenge]);

  useEffect(() => {
    if (stage.kind !== "email") heading.current?.focus();
  }, [stage]);

  async function run(action: () => Promise<void>, messages: { rejected: string; unavailable: string }) {
    if (inFlight.current) return;
    inFlight.current = true;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (failure) {
      if (failure instanceof DeletionRequestError && failure.status === 429) {
        setError("Too many attempts. Wait before trying again.");
      } else {
        setError(failure instanceof DeletionRequestError && failure.status < 500 ? messages.rejected : messages.unavailable);
      }
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  function sendCode(email: string) {
    void run(
      async () => {
        const challenge = await request<Challenge>("email/challenge", { email, locale: "en" });
        if (
          typeof challenge.challenge_id !== "string" ||
          !uuid.test(challenge.challenge_id) ||
          !validTime(challenge.expires_at) ||
          !validTime(challenge.resend_after)
        ) {
          throw new Error("Invalid deletion challenge");
        }
        setStage({ kind: "confirm", email, challenge });
      },
      { rejected: "Check the email address and try again.", unavailable: "We could not confirm delivery. Wait before requesting a new code." },
    );
  }

  function submitEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = String(new FormData(event.currentTarget).get("email") ?? "").trim();
    sendCode(email);
  }

  function confirm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (stage.kind !== "confirm" || inFlight.current) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    if (!data.has("confirm")) {
      setError("Confirm that you want to delete your account.");
      return;
    }
    const code = String(data.get("code") ?? "").trim();
    if (!/^[0-9]{6}$/.test(code)) {
      setError("Enter the six-digit email code.");
      return;
    }
    form.reset();
    const challengeId = stage.challenge.challenge_id;
    void run(
      async () => {
        const receipt = await request<DeletionReceipt>("request", { challenge_id: challengeId, code, confirm: true });
        if (
          typeof receipt.id !== "string" ||
          !uuid.test(receipt.id) ||
          receipt.status !== "requested" ||
          !validTime(receipt.requested_at) ||
          !validTime(receipt.cleanup_due_at) ||
          !Array.isArray(receipt.exception_codes)
        ) {
          throw new Error("Invalid deletion receipt");
        }
        setStage({ kind: "received", receipt });
      },
      {
        rejected: "The email code could not be verified. Check the code or request a new one.",
        unavailable: "We could not confirm the deletion request. If the code was already used, deletion may have started.",
      },
    );
  }

  return (
    <>
      <header className="site-header">
        <div className="page-width header-content">
          <span className="wordmark">Animal SOS</span>
        </div>
      </header>
      <main className="page-width">
        <h1>Delete your Animal SOS account</h1>
        <section className="status-card account-deletion-card">
          {stage.kind !== "received" && (
            <>
              <p>Confirming deletion immediately signs you out on all devices and stops notifications. Any active coordination is handed to an operator.</p>
              <p>
                Your profile, private chat and photos you uploaded are removed as part of cleanup, which is due within 30 days. Minimum case and audit records
                may be kept for operations or where the law requires it.
              </p>
            </>
          )}
          {stage.kind === "email" && (
            <form method="post" onSubmit={submitEmail}>
              <fieldset disabled={busy}>
                <label htmlFor="deletion-email">Account email address</label>
                <input id="deletion-email" name="email" type="email" autoComplete="email" maxLength={254} required />
                <button type="submit">Send deletion code</button>
              </fieldset>
            </form>
          )}
          {stage.kind === "confirm" && (
            <form key={stage.challenge.challenge_id} method="post" onSubmit={confirm}>
              <h2 ref={heading} tabIndex={-1}>
                Confirm account deletion
              </h2>
              <p>
                If the address is eligible, a deletion code will arrive by email. The code expires at <DeletionDate value={stage.challenge.expires_at} />.
              </p>
              <fieldset disabled={busy}>
                <label htmlFor="deletion-code">Deletion code</label>
                <input id="deletion-code" name="code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} required />
                <label className="inline-choice">
                  <input type="checkbox" name="confirm" required />I want to permanently delete my Animal SOS account.
                </label>
                <button type="submit">Delete my account</button>
              </fieldset>
              <div className="deletion-actions">
                <button type="button" className="secondary" disabled={busy || challenge !== resendReady} onClick={() => sendCode(stage.email)}>
                  Send a new code
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busy}
                  onClick={() => {
                    setError("");
                    setStage({ kind: "email" });
                  }}
                >
                  Use a different email
                </button>
              </div>
            </form>
          )}
          {stage.kind === "received" && (
            <>
              <h2 ref={heading} tabIndex={-1}>
                Account deletion requested
              </h2>
              <p>
                Your account access has ended. Cleanup is due by <DeletionDate value={stage.receipt.cleanup_due_at} />.
              </p>
              <p>
                Keep this receipt. Request ID <code>{stage.receipt.id}</code>, received <DeletionDate value={stage.receipt.requested_at} />.
              </p>
              <DeletionExceptions codes={stage.receipt.exception_codes} />
            </>
          )}
          {busy && <p role="status">Submitting…</p>}
          {error && (
            <p className="deletion-error" role="alert">
              {error}
            </p>
          )}
        </section>
        {help}
      </main>
    </>
  );
}
