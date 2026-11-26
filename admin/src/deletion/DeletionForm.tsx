import { type CommandCallbacks, CommandForm, ReasonInput, reason } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";

type Target = { kind: "account"; id: string } | { kind: "case"; id: string; version: number };

export function DeletionForm({ target, ...props }: CoverageSession & CommandCallbacks & { target: Target }) {
  const isCase = target.kind === "case";
  const id = `${target.kind}-deletion`;
  return (
    <CommandForm
      id={id}
      title={isCase ? "Request case removal" : "Request account deletion"}
      label={isCase ? "Confirm case removal" : "Confirm account deletion"}
      freshProof
      {...props}
      readCommand={(data) => {
        if (!data.has("confirm")) throw new Error("Confirm the removal before continuing.");
        return {
          path: `/${isCase ? "cases" : "users"}/${target.id}/deletion-request`,
          method: "POST",
          version: isCase ? target.version : undefined,
          body: { reason: reason(data), confirm: true },
        };
      }}
    >
      <p>
        {isCase
          ? "The case will leave public view, its active coordination will end, and an operator task will be created if a handoff is needed."
          : "The account will lose access immediately. Active coordination is handed to an operator and personal data cleanup is queued."}
      </p>
      <p>
        Target ID <code>{target.id}</code>
      </p>
      <ReasonInput id={`${id}-reason`} />
      <label className="inline-choice">
        <input type="checkbox" name="confirm" required />
        {isCase ? "I confirm removal of this case." : "I confirm deletion of this account."}
      </label>
    </CommandForm>
  );
}
