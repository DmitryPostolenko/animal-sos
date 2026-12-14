import { useEffect, useRef, useState } from "react";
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
};

export function useStaffCommand({ csrf, onSessionExpired }: CoverageSession, requiresProof: boolean, onSaved: (response: Response) => void | Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(false);
  const [needsProof, setNeedsProof] = useState(requiresProof);
  const attempt = useRef<{ signature: string; key: string; command: Command } | null>(null);
  const inFlight = useRef(false);

  async function submit(command: Command | null, code: string) {
    if (inFlight.current) {
      return;
    }
    if (!retry && command) {
      const signature = JSON.stringify(command);
      if (attempt.current?.signature !== signature) {
        attempt.current = { signature, key: crypto.randomUUID(), command };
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
        await staffRequest("/auth/step-up", { method: "POST", body: { code }, csrf });
        setNeedsProof(false);
      }
      writing = true;
      const { path, method, body, version } = pending.command;
      const response = await staffRequest(path, { method, body, version, csrf, idempotencyKey: pending.key });
      await onSaved(response);
    } catch (requestError) {
      if (requestError instanceof StaffRequestError && requestError.status === 401 && requestError.code !== "STAFF_MFA_INVALID") {
        onSessionExpired();
        return;
      }
      const ambiguous = writing && (!(requestError instanceof StaffRequestError) || requestError.status >= 500 || requestError.code === "REQUEST_IN_PROGRESS");
      if (ambiguous) {
        setRetry(true);
        setError("The save could not be confirmed. Retry this same change to check its result.");
        return;
      }
      if (requiresProof && (!retry || (requestError instanceof StaffRequestError && requestError.code === "STAFF_STEP_UP_REQUIRED"))) {
        setNeedsProof(true);
      }
      setError(staffErrorMessage(requestError, writing ? pending.command.accessDeniedMessage : undefined));
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  }

  return { busy, error, needsProof, retry, setError, submit };
}
