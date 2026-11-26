import { type FormEvent, useEffect, useState } from "react";
import { field, uuidPattern } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import { DeletionForm } from "./DeletionForm";
import { DeletionDate, type DeletionReceipt } from "./deletionStatus";

type Account = { id: string; status: string; display_name: string | null };
type View = { kind: "idle" } | { kind: "loading" } | { kind: "found"; account: Account } | { kind: "failed"; message: string };

export function StaffAccountDeletion({ onRequested, ...session }: CoverageSession & { onRequested: () => void }) {
  const [query, setQuery] = useState<{ id: string } | null>(null);
  const [view, setView] = useState<View>({ kind: "idle" });
  const [confirming, setConfirming] = useState(false);
  const [receipt, setReceipt] = useState<DeletionReceipt | null>(null);
  const { onSessionExpired } = session;

  useEffect(() => {
    if (!query) return;
    const abort = new AbortController();
    void staffRequest(`/users/${query.id}`, { signal: abort.signal })
      .then((response) => response.json() as Promise<Account>)
      .then((account) => {
        if (!abort.signal.aborted) setView({ kind: "found", account });
      })
      .catch((failure) => {
        if (abort.signal.aborted) return;
        if (failure instanceof StaffRequestError && failure.status === 401) {
          onSessionExpired();
          return;
        }
        setView({ kind: "failed", message: staffErrorMessage(failure) });
      });
    return () => abort.abort();
  }, [onSessionExpired, query]);

  function lookup(id: string) {
    setConfirming(false);
    setReceipt(null);
    setView({ kind: "loading" });
    setQuery({ id });
  }

  function submitLookup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const id = field(new FormData(event.currentTarget), "user_id");
    if (!new RegExp(`^${uuidPattern}$`).test(id)) return;
    lookup(id);
  }

  return (
    <section className="coverage-section" aria-labelledby="staff-account-deletion-heading">
      <h3 id="staff-account-deletion-heading">Delete an account</h3>
      {!confirming && (
        <form method="post" className="coverage-editor" onSubmit={submitLookup}>
          <fieldset disabled={view.kind === "loading"}>
            <label htmlFor="deletion-account-id">Account ID</label>
            <input id="deletion-account-id" name="user_id" pattern={uuidPattern} maxLength={36} autoComplete="off" required />
            <button type="submit" className="secondary">
              Find account
            </button>
          </fieldset>
        </form>
      )}
      {receipt && (
        <p role="status">
          Account deletion requested. Job <code>{receipt.id}</code> is due by <DeletionDate value={receipt.cleanup_due_at} />.
        </p>
      )}
      {view.kind === "loading" && <p role="status">Loading account…</p>}
      {view.kind === "failed" && (
        <p role="alert" className="staff-error">
          {view.message}
        </p>
      )}
      {view.kind === "found" && (
        <div className="coverage-item">
          <dl>
            <dt>Account ID</dt>
            <dd>
              <code>{view.account.id}</code>
            </dd>
            <dt>Display name</dt>
            <dd>{view.account.display_name ?? "Unavailable"}</dd>
            <dt>Status</dt>
            <dd>{view.account.status.replaceAll("_", " ")}</dd>
          </dl>
          {confirming ? (
            <DeletionForm
              target={{ kind: "account", id: view.account.id }}
              {...session}
              onCancel={(needsRefresh) => (needsRefresh ? lookup(view.account.id) : setConfirming(false))}
              onSaved={async (response) => {
                const result: DeletionReceipt = await response.json();
                setConfirming(false);
                setQuery(null);
                setView({ kind: "idle" });
                setReceipt(result);
                onRequested();
              }}
            />
          ) : (
            (view.account.status === "active" || view.account.status === "suspended") && (
              <button type="button" className="secondary" onClick={() => setConfirming(true)}>
                Request account deletion
              </button>
            )
          )}
        </div>
      )}
    </section>
  );
}
