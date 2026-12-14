type ServiceStatus = "ready" | "unavailable";

export type Readiness = {
  status: ServiceStatus;
  database: ServiceStatus;
  worker: ServiceStatus;
};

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

export async function getReadiness(signal: AbortSignal): Promise<Readiness> {
  const response = await fetch("/api/readyz", { cache: "no-store", signal });
  if (response.status !== 200 && response.status !== 503) {
    throw new Error("Unexpected readiness response");
  }

  const readiness: unknown = await response.json();
  const expectedStatus = response.status === 200 ? "ready" : "unavailable";
  if (
    !isReadiness(readiness) ||
    readiness.status !== expectedStatus ||
    (readiness.database === "ready" && readiness.worker === "ready") !== (expectedStatus === "ready")
  ) {
    throw new Error("Invalid readiness response");
  }
  return readiness;
}
