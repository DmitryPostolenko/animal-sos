import { type FormEvent, type ReactNode, useEffect, useRef } from "react";
import { type Command, type CoverageSession, type Hours, type StaffPages, useStaffCommand } from "./staffCoverage";

const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
export const uuidPattern = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";

export function field(data: FormData, name: string): string {
  return String(data.get(name) ?? "").trim();
}

export function reason(data: FormData): string {
  const value = field(data, "reason");
  if (!value) {
    throw new Error("Enter a reason for this change.");
  }
  return value;
}

export function changes<T extends object>(values: T, original: T) {
  return Object.fromEntries(Object.entries(values).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(original[key as keyof T])));
}

export function readHours(raw: string): Hours {
  if (!raw) {
    return [];
  }
  const lines = raw.split("\n");
  if (lines.length > 28) {
    throw new Error("Enter up to 28 hours intervals.");
  }
  return lines.map((line) => {
    const format = /^([1-7])\s+((?:[01][0-9]|2[0-3]):[0-5][0-9])\s+((?:[01][0-9]|2[0-3]):[0-5][0-9]|24:00)$/;
    const match = format.exec(line.trim());
    if (!match || match[2] >= match[3]) {
      throw new Error("Use weekday number, opening time and closing time on each line. Close after opening.");
    }
    return { day_of_week: Number(match[1]), opens_at: match[2], closes_at: match[3] };
  });
}

export function HoursInput({ id, hours }: { id: string; hours: Hours }) {
  return (
    <>
      <label htmlFor={id}>Hours</label>
      <p id={`${id}-help`} className="field-hint muted">
        Use one interval per line in local region time, for example 1 09:00 17:00. Monday is 1 and Sunday is 7. Split overnight hours at 24:00. Leave blank when
        there is no published schedule.
      </p>
      <textarea
        id={id}
        name="hours"
        rows={4}
        aria-describedby={`${id}-help`}
        defaultValue={hours.map(({ day_of_week, opens_at, closes_at }) => [day_of_week, opens_at, closes_at].join(" ")).join("\n")}
      />
    </>
  );
}

export function HoursSummary({ hours }: { hours: Hours }) {
  if (!hours.length) {
    return <>No published schedule</>;
  }
  return (
    <ul className="coverage-hours">
      {hours.map(({ day_of_week, opens_at, closes_at }) => (
        <li key={[day_of_week, opens_at, closes_at].join("-")}>
          {weekdays[day_of_week - 1]} {opens_at}–{closes_at}
        </li>
      ))}
    </ul>
  );
}

export function ReasonInput({ id }: { id: string }) {
  return (
    <>
      <label htmlFor={id}>Reason for change</label>
      <textarea id={id} name="reason" rows={2} maxLength={500} required aria-describedby={`${id}-help`} />
      <p id={`${id}-help`} className="field-hint muted">
        Record the operational reason without personal data.
      </p>
    </>
  );
}

export type CommandCallbacks = { onCancel: (needsRefresh: boolean) => void; onSaved: (response: Response) => void | Promise<void> };

type CommandFormProps = CoverageSession &
  CommandCallbacks & {
    id: string;
    title: string;
    label: string;
    freshProof?: boolean;
    readCommand: (data: FormData) => Command;
    children: ReactNode;
  };

export function CommandForm({ id, title, label, freshProof = false, readCommand, children, onCancel, onSaved, ...session }: CommandFormProps) {
  const command = useStaffCommand(session, freshProof, onSaved, label.replace(/^Confirm: /, ""));
  const heading = useRef<HTMLHeadingElement>(null);
  const proof = useRef<HTMLInputElement>(null);

  useEffect(() => heading.current?.focus(), []);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const code = field(data, "code");
    if (proof.current) {
      proof.current.value = "";
    }
    try {
      void command.submit(command.retry ? null : readCommand(data), code);
    } catch (error) {
      command.setError(error instanceof Error ? error.message : "Check the submitted information.");
    }
  }

  return (
    <form method="post" className="coverage-editor" onSubmit={submit} aria-labelledby={`${id}-title`}>
      <h4 id={`${id}-title`} ref={heading} tabIndex={-1}>
        {title}
      </h4>
      <fieldset disabled={command.busy || command.retry}>{children}</fieldset>
      {command.needsProof && (
        <fieldset className="command-proof" disabled={command.busy}>
          <label htmlFor={`${id}-code`}>Fresh authenticator code</label>
          <input id={`${id}-code`} ref={proof} name="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} autoComplete="one-time-code" required />
        </fieldset>
      )}
      {command.error && (
        <p className="staff-error" role="alert">
          {command.error}
        </p>
      )}
      <div className="staff-actions">
        <button type="submit" disabled={command.busy}>
          {command.retry ? "Retry this change" : label}
        </button>
        <button type="button" className="secondary" disabled={command.busy && !command.needsProof} onClick={() => onCancel(command.retry)}>
          {command.retry ? "Close and refresh list" : "Cancel"}
        </button>
        {command.busy && <p role="status">{command.needsProof ? "Verifying code…" : "Change sent. Waiting for confirmation…"}</p>}
      </div>
    </form>
  );
}

export function PageStatus<T>({ list, label }: { list: StaffPages<T>; label: string }) {
  const { view, query, load } = list;
  if (view.kind === "loading") {
    return <p role="status">Loading {label}…</p>;
  }
  if (view.kind === "failed") {
    return (
      <>
        <p role="alert" className="staff-error">
          {view.message}
        </p>
        <button type="button" className="secondary" onClick={() => load(query.filters, query.cursor)}>
          Retry {label}
        </button>
        {query.cursor && (
          <button type="button" className="secondary" onClick={() => load()}>
            First page
          </button>
        )}
      </>
    );
  }
  return (
    <>
      {view.page.items.length === 0 && <p role="status">No {label} found.</p>}
      <div className="staff-actions">
        <button type="button" className="secondary" onClick={() => load()}>
          {query.cursor ? "First page" : `Refresh ${label}`}
        </button>
        {view.page.next_cursor && (
          <button type="button" className="secondary" onClick={() => load(query.filters, view.page.next_cursor)}>
            Next page
          </button>
        )}
      </div>
    </>
  );
}
