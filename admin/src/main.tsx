import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { StaffConsole } from "./auth/StaffConsole";
import "./styles.css";

type ServiceStatus = "ready" | "unavailable";

type Readiness = {
  status: ServiceStatus;
  database: ServiceStatus;
  worker: ServiceStatus;
};

type StatusView = { kind: "loading" } | { kind: "loaded"; readiness: Readiness } | { kind: "failed" };

const serviceLabels = { ready: "Ready", unavailable: "Unavailable", unknown: "Unknown" };

const serviceNames = [
  ["database", "Database"],
  ["worker", "Worker"],
] as const;

function isServiceStatus(value: unknown): value is ServiceStatus {
  return value === "ready" || value === "unavailable";
}

function isReadiness(value: unknown): value is Readiness {
  return (
    typeof value === "object" &&
    value !== null &&
    "status" in value &&
    isServiceStatus(value.status) &&
    "database" in value &&
    isServiceStatus(value.database) &&
    "worker" in value &&
    isServiceStatus(value.worker)
  );
}

async function getReadiness(signal: AbortSignal): Promise<Readiness> {
  const response = await fetch("/api/readyz", { cache: "no-store", signal });
  if (response.status !== 200 && response.status !== 503) {
    throw new Error("Unexpected readiness response");
  }

  const readiness: unknown = await response.json();
  const expectedStatus = response.status === 200 ? "ready" : "unavailable";
  if (!isReadiness(readiness) || readiness.status !== expectedStatus) {
    throw new Error("Invalid readiness response");
  }
  return readiness;
}

function ReadinessPanel() {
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
    loading: "Checking service status…",
    failed: "The latest status could not be loaded. Try refreshing.",
    ready: "Backend is ready.",
    unavailable: "Some services are unavailable.",
  };
  const state = readiness?.status ?? (view.kind === "loading" ? "loading" : "failed");

  return (
    <section className="status-card" aria-labelledby="readiness-heading">
      <h2 id="readiness-heading">Service status</h2>
      <p className="summary" data-state={state} role="status">
        {summary[state]}
      </p>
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

function App() {
  return (
    <>
      <header className="site-header">
        <div className="page-width header-content">
          <span className="wordmark">Animal SOS</span>
          <span className="environment">Local environment</span>
        </div>
      </header>
      <main className="page-width">
        <h1>Admin console</h1>
        <ReadinessPanel />
        <StaffConsole />
      </main>
    </>
  );
}

const root = document.getElementById("root");
if (!root) {
  throw new Error("Admin root element is missing");
}

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
