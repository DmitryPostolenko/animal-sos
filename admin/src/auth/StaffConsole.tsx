import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import { StaffWorkspace } from "../regional/StaffWorkspace";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import type { StaffRole } from "../staffApi";

type EmailChallenge = {
  challenge_id: string;
  expires_at: string;
  resend_after: string;
  csrf_token: string;
};

type LoginState = {
  state: "mfa_required" | "enrollment_required";
  expires_at: string;
  csrf_token: string;
};

type Enrollment = {
  setup_secret: string;
  recovery_codes: string[];
  expires_at: string;
};

type StaffSession = {
  user_id: string;
  roles: StaffRole[];
  expires_at: string;
  csrf_token: string;
};

type Flow =
  | { stage: "checking" | "unavailable"; session?: StaffSession }
  | { stage: "email" }
  | { stage: "email-code"; challenge: EmailChallenge; expiresAt: string }
  | { stage: "enroll"; csrf: string; expiresAt: string }
  | { stage: "mfa"; csrf: string; expiresAt: string; enrollment?: Enrollment }
  | { stage: "signed-in"; session: StaffSession; expiresAt: string };

export function StaffConsole() {
  const [flow, setFlow] = useState<Flow>({ stage: "checking" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const workspace = "session" in flow ? flow.session : undefined;

  const checkSession = useCallback(() => {
    setError("");
    // Keep only the session boundary alive. Its forms and private views close
    // while /me revalidates the owner of any already dispatched requests.
    setFlow((current) => ({ stage: "checking", session: "session" in current ? current.session : undefined }));
  }, []);

  useEffect(() => {
    if (flow.stage !== "checking") {
      return;
    }
    const controller = new AbortController();
    const previous = flow.session;

    async function loadSession() {
      try {
        const response = await staffRequest("/me", { signal: controller.signal });
        const session: StaffSession = await response.json();
        if (!controller.signal.aborted) {
          setFlow({ stage: "signed-in", session, expiresAt: session.expires_at });
        }
      } catch (error) {
        if (!controller.signal.aborted) {
          const signedOut = error instanceof StaffRequestError && (error.status === 401 || error.status === 403);
          setFlow(signedOut ? { stage: "email" } : { stage: "unavailable", session: previous });
        }
      }
    }

    void loadSession();
    return () => controller.abort();
  }, [flow]);

  useEffect(() => {
    const expiresAt = "expiresAt" in flow ? flow.expiresAt : workspace?.expires_at;
    if (!expiresAt || busy) {
      return;
    }
    const timer = window.setTimeout(
      () => {
        setError(workspace ? "Your session expired. Sign in again." : "This sign-in attempt expired. Start again.");
        setFlow({ stage: "email" });
      },
      Math.max(0, Date.parse(expiresAt) - Date.now()),
    );
    return () => window.clearTimeout(timer);
  }, [busy, flow, workspace]);

  useEffect(() => {
    function checkRestoredPage(event: PageTransitionEvent) {
      if (event.persisted) {
        checkSession();
      }
    }
    window.addEventListener("pageshow", checkRestoredPage);
    return () => window.removeEventListener("pageshow", checkRestoredPage);
  }, [checkSession]);

  async function run(operation: () => Promise<Flow>) {
    if (busy) {
      return;
    }
    setBusy(true);
    setError("");
    try {
      const next = await operation();
      setFlow((current) => (current === flow ? next : current));
    } catch (error) {
      setError(staffErrorMessage(error));
    } finally {
      setBusy(false);
    }
  }

  function requestCode(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = String(new FormData(event.currentTarget).get("email")).trim();
    void run(async () => {
      const response = await staffRequest("/auth/email/challenge", {
        method: "POST",
        body: { email, locale: "en" },
      });
      const challenge: EmailChallenge = await response.json();
      return { stage: "email-code", challenge, expiresAt: challenge.expires_at };
    });
  }

  function verifyEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (flow.stage !== "email-code") {
      return;
    }
    const form = event.currentTarget;
    const code = String(new FormData(form).get("code"));
    form.reset();
    void run(async () => {
      const response = await staffRequest("/auth/email/verify", {
        method: "POST",
        body: { challenge_id: flow.challenge.challenge_id, code },
        csrf: flow.challenge.csrf_token,
      });
      const next: LoginState = await response.json();
      switch (next.state) {
        case "enrollment_required":
          return { stage: "enroll", csrf: next.csrf_token, expiresAt: next.expires_at };
        case "mfa_required":
          return { stage: "mfa", csrf: next.csrf_token, expiresAt: next.expires_at };
        default:
          throw new Error("Unknown staff login stage");
      }
    });
  }

  function enroll() {
    if (flow.stage !== "enroll") {
      return;
    }
    void run(async () => {
      try {
        const response = await staffRequest("/auth/mfa/enroll", { method: "POST", csrf: flow.csrf });
        const enrollment: Enrollment = await response.json();
        return { stage: "mfa", csrf: flow.csrf, expiresAt: enrollment.expires_at, enrollment };
      } catch (error) {
        if (error instanceof StaffRequestError && error.status === 409) {
          setError("Setup was already started. Wait for this sign-in attempt to expire, then start again.");
          return flow;
        }
        throw error;
      }
    });
  }

  function verifyMfa(proof: { code: string } | { recovery_code: string }) {
    if (flow.stage !== "mfa") {
      return;
    }
    void run(async () => {
      await staffRequest("/auth/mfa/verify", { method: "POST", csrf: flow.csrf, body: proof });
      return { stage: "checking" };
    });
  }

  function logout() {
    if (flow.stage !== "signed-in") {
      return;
    }
    void run(async () => {
      try {
        await staffRequest("/auth/logout", { method: "POST", csrf: flow.session.csrf_token });
      } catch (error) {
        if (!(error instanceof StaffRequestError) || error.status !== 401) {
          setError("Sign-out could not be confirmed. If the session is still active, try signing out again.");
        }
        return { stage: "checking", session: flow.session };
      }
      return { stage: "email" };
    });
  }

  function restart() {
    setError("");
    setFlow({ stage: "email" });
  }

  return (
    <section className="status-card staff-card" aria-labelledby="staff-heading">
      <h2 id="staff-heading">{flow.stage === "signed-in" ? "Staff session" : "Staff sign-in"}</h2>
      {flow.stage === "checking" && <p role="status">Checking staff session…</p>}
      {flow.stage === "unavailable" && (
        <>
          <p role="status">The staff session could not be checked.</p>
          <button type="button" onClick={checkSession}>
            Try again
          </button>
        </>
      )}
      {flow.stage === "email" && (
        <form method="post" onSubmit={requestCode}>
          <fieldset disabled={busy}>
            <label htmlFor="staff-email">Staff email address</label>
            <input id="staff-email" name="email" type="email" autoComplete="email" maxLength={254} required />
            <button type="submit">Send email code</button>
          </fieldset>
        </form>
      )}
      {flow.stage === "email-code" && (
        <>
          <p>If this address is eligible for staff sign-in, a code will arrive by email.</p>
          <p className="muted">You can request another code after {new Date(flow.challenge.resend_after).toLocaleTimeString()}.</p>
          <form method="post" onSubmit={verifyEmail}>
            <fieldset disabled={busy}>
              <label htmlFor="staff-email-code">Email code</label>
              <CodeInput id="staff-email-code" />
              <button type="submit">Verify email code</button>
            </fieldset>
          </form>
        </>
      )}
      {flow.stage === "enroll" && (
        <>
          <p>Set up an authenticator app to finish your first staff sign-in.</p>
          <button type="button" disabled={busy} onClick={enroll}>
            Begin MFA setup
          </button>
        </>
      )}
      {flow.stage === "mfa" && <MfaForm busy={busy} enrollment={flow.enrollment} onVerify={verifyMfa} />}
      {(flow.stage === "email-code" || flow.stage === "enroll" || flow.stage === "mfa") && (
        <div className="staff-actions">
          <p className="muted">This step expires at {new Date(flow.expiresAt).toLocaleTimeString()}.</p>
          <button className="secondary" type="button" disabled={busy} onClick={restart}>
            Start sign-in again
          </button>
        </div>
      )}
      {flow.stage === "signed-in" && (
        <>
          <dl className="services">
            <div className="service">
              <dt>Staff ID</dt>
              <dd>{flow.session.user_id}</dd>
            </div>
            <div className="service">
              <dt>Session expires</dt>
              <dd>{new Date(flow.expiresAt).toLocaleString()}</dd>
            </div>
          </dl>
          <h3>Current grants</h3>
          <ul>
            {flow.session.roles.map((grant) => (
              <li key={`${grant.role}:${grant.region_id}`}>{grantLabel(grant)}</li>
            ))}
          </ul>
          <div className="staff-actions">
            <button type="button" disabled={busy} onClick={logout}>
              Sign out
            </button>
            <button className="secondary" type="button" disabled={busy} onClick={checkSession}>
              Refresh session
            </button>
          </div>
        </>
      )}
      {busy && <p role="status">Working…</p>}
      {error && (
        <p className="staff-error" role="alert">
          {error}
        </p>
      )}
      {workspace && (
        <StaffWorkspace
          userId={workspace.user_id}
          roles={workspace.roles}
          csrf={workspace.csrf_token}
          onSessionExpired={checkSession}
          suspended={flow.stage !== "signed-in" || busy}
        />
      )}
    </section>
  );
}

function grantLabel({ role, region_id }: StaffRole) {
  if (role === "admin" && region_id === null) {
    return "Admin · all regions";
  }
  if (role === "moderator" && region_id !== null) {
    return (
      <>
        Moderator · <code>{region_id}</code>
      </>
    );
  }
  return "Unknown grant";
}

function CodeInput({ id }: { id: string }) {
  return <input id={id} name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" required />;
}

function MfaForm({
  busy,
  enrollment,
  onVerify,
}: {
  busy: boolean;
  enrollment?: Enrollment;
  onVerify: (proof: { code: string } | { recovery_code: string }) => void;
}) {
  const [useRecovery, setUseRecovery] = useState(false);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const proof = String(new FormData(form).get("code")).trim();
    form.reset();
    onVerify(useRecovery ? { recovery_code: proof } : { code: proof });
  }

  return (
    <>
      {enrollment && (
        <section className="setup-details" aria-labelledby="setup-heading">
          <h3 id="setup-heading">Authenticator setup</h3>
          <p>Add a time-based account named Animal SOS in your authenticator app and enter this setup key manually.</p>
          <p>
            <code className="setup-secret">{enrollment.setup_secret}</code>
          </p>
          <h4>Recovery codes</h4>
          <p>Save these codes somewhere safe before continuing. This is the only time they are shown. Each code can be used once.</p>
          <ul className="recovery-codes">
            {enrollment.recovery_codes.map((code) => (
              <li key={code}>
                <code>{code}</code>
              </li>
            ))}
          </ul>
        </section>
      )}
      <form method="post" onSubmit={submit}>
        <fieldset disabled={busy}>
          {useRecovery ? (
            <>
              <label htmlFor="staff-recovery-code">Recovery code</label>
              <input id="staff-recovery-code" name="code" type="password" autoComplete="off" minLength={16} maxLength={64} required />
            </>
          ) : (
            <>
              <label htmlFor="staff-authenticator-code">Authenticator code</label>
              <CodeInput id="staff-authenticator-code" />
            </>
          )}
          <button type="submit">Verify and sign in</button>
        </fieldset>
      </form>
      {!enrollment && (
        <button className="secondary" type="button" disabled={busy} onClick={() => setUseRecovery(!useRecovery)}>
          {useRecovery ? "Use an authenticator code" : "Use a recovery code"}
        </button>
      )}
    </>
  );
}
