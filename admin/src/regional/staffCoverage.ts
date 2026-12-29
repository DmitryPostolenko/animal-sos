import { createContext, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

export type Hours = { day_of_week: number; opens_at: string; closes_at: string }[];
export type Point = { lat: number; lon: number };
export type StaffRegion = {
  id: string;
  name: string;
  polygon: Point[][];
  enabled: boolean;
  timezone: string;
  operator_hours: Hours;
  locale: string;
  public_grid_m: number;
  responder_radius_max_m: number;
};

export type CoverageSession = { csrf: string; onSessionExpired: () => void };
export type CommandSession = CoverageSession & { onRejected?: (failure: StaffRequestError) => void };

type Page<T> = { items: T[]; next_cursor: string | null };
type PageView<T> = { kind: "loading" } | { kind: "loaded"; page: Page<T> } | { kind: "failed"; message: string };

type PageOptions = { enabled?: boolean; version?: number; initialFilters?: string };

export function useStaffPages<T>(path: string, onSessionExpired: () => void, { enabled = true, version, initialFilters = "" }: PageOptions = {}) {
  const [query, setQuery] = useState(() => ({ filters: initialFilters, cursor: null as string | null }));
  const [view, setView] = useState<PageView<T>>({ kind: "loading" });

  useEffect(() => {
    if (!enabled) {
      return;
    }
    const controller = new AbortController();
    const params = new URLSearchParams(query.filters);
    if (query.cursor) {
      params.set("cursor", query.cursor);
    }

    async function fetchPage() {
      try {
        const response = await staffRequest(params.size ? `${path}?${params}` : path, { signal: controller.signal, version });
        const page: Page<T> = await response.json();
        if (!controller.signal.aborted) {
          setView({ kind: "loaded", page });
        }
      } catch (error) {
        if (controller.signal.aborted) {
          return;
        }
        if (error instanceof StaffRequestError && error.status === 401) {
          onSessionExpired();
          return;
        }
        setView({ kind: "failed", message: staffErrorMessage(error) });
      }
    }

    void fetchPage();
    return () => controller.abort();
  }, [enabled, onSessionExpired, path, query, version]);

  function load(filters = query.filters, cursor: string | null = null) {
    setView({ kind: "loading" });
    setQuery({ filters, cursor });
  }

  return { query, view, load };
}

export type StaffPages<T> = ReturnType<typeof useStaffPages<T>>;

export type Command = {
  path: string;
  method: "POST" | "PATCH" | "DELETE";
  body: object;
  version?: number;
  accessDeniedMessage?: string;
  outreachCaseID?: string;
};

type Attempt = { key: string; command: Command; label: string };
export type UnconfirmedWrite = { attempt: Attempt; writing: boolean; needsProof: boolean };
export type WriteNotice = UnconfirmedWrite | { key: string; label: string; message: string; failed: boolean; recheckCaseID?: string };

export const StaffWrites = createContext<{
  notices: WriteNotice[];
  publish: (notice: WriteNotice) => void;
  sessionActive: () => boolean;
}>({ notices: [], publish: () => {}, sessionActive: () => false });

function unconfirmed(error: unknown) {
  return !(error instanceof StaffRequestError) || error.status >= 500 || error.status === 408 || error.code === "REQUEST_IN_PROGRESS";
}

export function useStaffCommand(
  { csrf, onSessionExpired, onRejected }: CommandSession,
  requiresProof: boolean,
  onSaved: (response: Response) => void | Promise<void>,
  label: string,
  recovery?: UnconfirmedWrite,
) {
  const { notices, publish, sessionActive } = useContext(StaffWrites);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(!!recovery);
  const [needsProof, setNeedsProof] = useState(recovery?.needsProof ?? requiresProof);
  const attempt = useRef<Attempt | null>(recovery?.attempt ?? null);
  const outstanding = useRef<UnconfirmedWrite | null>(null);
  const view = useRef<AbortController | null>(null);
  const inFlight = useRef(false);

  // The form owns proof. After dispatch, the signed-in workspace owns any
  // unresolved result if the form closes. Never transfer proof or callbacks.
  useLayoutEffect(() => {
    const controller = new AbortController();
    view.current = controller;
    return () => {
      controller.abort();
      if (outstanding.current) publish(outstanding.current);
    };
  }, [publish]);

  async function submit(command: Command | null, code: string) {
    const signal = view.current?.signal;
    if (!signal || signal.aborted || inFlight.current) {
      return;
    }
    if (!retry && command) {
      if (notices.some((entry) => "attempt" in entry && entry.attempt.command.path === command.path && entry.attempt.command.method === command.method)) {
        setError("An earlier change is still unconfirmed. Check its result above before submitting another change.");
        return;
      }
      if (JSON.stringify(attempt.current?.command) !== JSON.stringify(command)) {
        // Only use a resource ID in the workspace notice. Never copy a body, reason or query.
        const target = /^\/[a-z-]+\/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:\/|$)/i.exec(command.path)?.[1];
        attempt.current = { key: crypto.randomUUID(), command, label: target ? `${label} · ${target}` : label };
      }
    }
    const pending = attempt.current;
    if (!pending) {
      return;
    }

    inFlight.current = true;
    setBusy(true);
    setError("");
    let writing = false;
    try {
      if (needsProof) {
        await staffRequest("/auth/step-up", { method: "POST", body: { code }, csrf, signal });
        if (signal.aborted) return;
        setNeedsProof(false);
      }
      writing = true;
      outstanding.current = { attempt: pending, writing: true, needsProof: false };
      const { path, method, body, version } = pending.command;
      const response = await staffRequest(path, { method, body, version, csrf, idempotencyKey: pending.key });
      outstanding.current = null;
      if (signal.aborted) {
        publish({
          key: pending.key,
          label: pending.label,
          message: "Earlier change confirmed. Refresh the affected item to see its current state.",
          failed: false,
        });
        return;
      }
      await onSaved(response);
    } catch (requestError) {
      if (!writing && signal.aborted) return;
      const needsStepUp = requestError instanceof StaffRequestError && requestError.code === "STAFF_STEP_UP_REQUIRED";
      const expired = requestError instanceof StaffRequestError && requestError.status === 401 && requestError.code !== "STAFF_MFA_INVALID";
      const ambiguous = writing && unconfirmed(requestError);
      if (writing) {
        // A rate limit or expired authorization on replay says nothing about the first attempt.
        const deferred = retry && (expired || needsStepUp || (requestError instanceof StaffRequestError && requestError.status === 429));
        outstanding.current = ambiguous || deferred ? { attempt: pending, writing: false, needsProof: needsStepUp } : null;
      }
      if (expired) {
        if (writing && !outstanding.current) {
          publish({ key: pending.key, label: pending.label, message: "The change requires a valid staff session.", failed: true });
        } else if (signal.aborted && outstanding.current) {
          publish(outstanding.current);
        }
        if (!signal.aborted || sessionActive()) onSessionExpired();
        return;
      }
      // The command retains this policy when the workspace retries it without the original form.
      const { outreachCaseID } = pending.command;
      if (outreachCaseID && requestError instanceof StaffRequestError && requestError.status === 403 && requestError.code === "ACCESS_DENIED") {
        if (!signal.aborted && sessionActive()) onSessionExpired();
      }
      if (signal.aborted || (recovery && writing && !outstanding.current)) {
        const recheckCaseID = requestError instanceof StaffRequestError && requestError.status === 404 ? outreachCaseID : undefined;
        const message = recheckCaseID ? "The case or participant inbox is unavailable. Check current access." : staffErrorMessage(requestError);
        publish(outstanding.current ?? { key: pending.key, label: pending.label, message, failed: true, recheckCaseID });
        return;
      }
      if (ambiguous) {
        setRetry(true);
        setError("The save could not be confirmed. Retry this same change to check its result.");
        return;
      }
      if (requiresProof && (!retry || needsStepUp)) {
        setNeedsProof(true);
      }
      if (writing && !outstanding.current && !needsStepUp && requestError instanceof StaffRequestError) onRejected?.(requestError);
      setError(staffErrorMessage(requestError, writing ? pending.command.accessDeniedMessage : undefined));
    } finally {
      inFlight.current = false;
      if (!signal.aborted) setBusy(false);
    }
  }

  return { busy, error, needsProof, retry, setError, submit };
}
