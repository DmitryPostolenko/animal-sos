import { useEffect, useState } from "react";
import { getReadiness, type Readiness } from "./readiness";

type StatusView = { kind: "loading" } | { kind: "loaded"; readiness: Readiness } | { kind: "failed" };

const serviceLabels = { ready: "Ready", unavailable: "Unavailable", unknown: "Unknown" };

const serviceNames = [
  ["database", "Database"],
  ["worker", "Worker"],
] as const;

export function ReadinessPanel() {
  const [view, setView] = useState<StatusView>({ kind: "loading" });
  const [request, setRequest] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: The request counter triggers manual refreshes of the same endpoint.
  useEffect(() => {
    const controller = new AbortController();
    const timeout = window.setTimeout(() => {
      controller.abort();
      setView({ kind: "failed" });
    }, 8000);

    void getReadiness(controller.signal)
      .then(
        (readiness) => {
          if (!controller.signal.aborted) {
            setView({ kind: "loaded", readiness });
          }
        },
        () => {
          if (!controller.signal.aborted) {
            setView({ kind: "failed" });
          }
        },
      )
      .finally(() => window.clearTimeout(timeout));

    return () => {
      window.clearTimeout(timeout);
      controller.abort();
    };
  }, [request]);

  function refresh() {
    if (view.kind === "loading") {
      return;
    }
    setView({ kind: "loading" });
    setRequest((previous) => previous + 1);
  }

  const readiness = view.kind === "loaded" ? view.readiness : null;
  const summary = {
    loading: "Checking API readiness…",
    failed: "No valid readiness response. Try refreshing.",
    ready: "The API responded. Database and worker are ready.",
    unavailable: "The API responded, but one or more services are unavailable.",
  };
  const state = readiness?.status ?? (view.kind === "loading" ? "loading" : "failed");

  return (
    <section className="status-card" aria-labelledby="readiness-heading">
      <h2 id="readiness-heading">API readiness</h2>
      <p className="summary" data-state={state} role="status">
        {summary[state]}
      </p>
      <p>This check does not measure notification delays.</p>
      <dl className="services">
        {serviceNames.map(([key, label]) => {
          const status = readiness?.[key];
          return (
            <div className="service" key={key}>
              <dt>{label}</dt>
              <dd data-state={status}>{serviceLabels[status ?? "unknown"]}</dd>
            </div>
          );
        })}
      </dl>
      <button type="button" aria-disabled={view.kind === "loading"} onClick={refresh}>
        Refresh status
      </button>
    </section>
  );
}
