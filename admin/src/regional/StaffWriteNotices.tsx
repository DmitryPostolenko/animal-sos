import { type FormEvent, type ReactNode, useCallback, useId, useLayoutEffect, useRef, useState } from "react";
import { type CoverageSession, StaffWrites, type UnconfirmedWrite, type WriteNotice, useStaffCommand } from "./staffCoverage";

function keyOf(notice: WriteNotice) {
  return "attempt" in notice ? notice.attempt.key : notice.key;
}

// Only dispatched requests outlive a form, and only inside this workspace.
export function StaffWriteNotices({ children, suspended, ...session }: CoverageSession & { children: ReactNode; suspended: boolean }) {
  const [notices, setNotices] = useState<WriteNotice[]>([]);
  const active = useRef(false);
  useLayoutEffect(() => {
    active.current = !suspended;
    return () => {
      active.current = false;
    };
  }, [suspended]);
  const publish = useCallback((notice: WriteNotice) => {
    setNotices((current) => {
      const index = current.findIndex((item) => keyOf(item) === keyOf(notice));
      return index < 0 ? [...current, notice] : current.map((item, i) => (i === index ? notice : item));
    });
  }, []);

  if (suspended) return null;

  return (
    <StaffWrites.Provider value={{ notices, publish, sessionActive: () => active.current }}>
      {notices.map((notice) => (
        <section key={keyOf(notice)} aria-label="Earlier staff change">
          {"attempt" in notice ? (
            <>
              <strong>{notice.attempt.label}</strong>
              {notice.writing ? (
                <p role="status">Change sent. Waiting for confirmation…</p>
              ) : (
                <RetryChange
                  pending={notice}
                  saved={() =>
                    publish({
                      key: notice.attempt.key,
                      label: notice.attempt.label,
                      failed: false,
                      message: "Earlier change confirmed. Refresh the affected item.",
                    })
                  }
                  {...session}
                />
              )}
            </>
          ) : (
            <>
              <strong>{notice.label}</strong>
              <p role={notice.failed ? "alert" : "status"}>{notice.message}</p>
              <button type="button" className="secondary" onClick={() => setNotices((current) => current.filter((entry) => entry !== notice))}>
                Dismiss result
              </button>
            </>
          )}
        </section>
      ))}
      {children}
    </StaffWrites.Provider>
  );
}

function RetryChange({ pending, saved, ...session }: CoverageSession & { pending: UnconfirmedWrite; saved: () => void }) {
  const command = useStaffCommand(session, true, saved, pending.attempt.label, pending);
  const id = useId();

  function retry(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const code = String(new FormData(event.currentTarget).get("code") ?? "");
    event.currentTarget.reset();
    void command.submit(null, code);
  }

  return (
    <form method="post" className="coverage-editor" onSubmit={retry}>
      <p role="status">{command.busy ? "Checking earlier change…" : "The save could not be confirmed. Retry the original request in this session."}</p>
      {command.needsProof && (
        <>
          <label htmlFor={id}>Fresh authenticator code</label>
          <input id={id} name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" required disabled={command.busy} />
        </>
      )}
      {command.error && <p role="alert">{command.error}</p>}
      <button type="submit" disabled={command.busy}>
        Retry earlier change
      </button>
    </form>
  );
}
