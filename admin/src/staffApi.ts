const staffApi = "/api/v1/admin";

export type StaffRole = { role: string; region_id: string | null };

export class StaffRequestError extends Error {
  constructor(
    readonly status: number,
    readonly code: string | undefined,
  ) {
    super("Staff request failed");
  }
}

type RequestOptions = {
  method?: "GET" | "POST" | "PATCH" | "DELETE";
  body?: object;
  csrf?: string;
  idempotencyKey?: string;
  version?: number;
  signal?: AbortSignal;
  mediaGrant?: string;
};

export async function staffRequest(path: string, options: RequestOptions = {}): Promise<Response> {
  const { method = "GET", body, csrf, idempotencyKey, version, signal, mediaGrant } = options;
  const headers = new Headers({ Accept: "application/json" });
  if (body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (csrf !== undefined) {
    headers.set("X-CSRF-Token", csrf);
  }

  if (idempotencyKey !== undefined) {
    headers.set("Idempotency-Key", idempotencyKey);
  }

  if (version !== undefined) {
    headers.set("If-Match", `"${version}"`);
  }

  if (mediaGrant !== undefined) {
    headers.set("X-Staff-Media-Grant", mediaGrant);
  }

  const timeout = AbortSignal.timeout(10000);
  const response = await fetch(`${staffApi}${path}`, {
    method,
    headers,
    body: JSON.stringify(body),
    cache: "no-store",
    credentials: "same-origin",
    redirect: "error",
    signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
  });

  if (!response.ok) {
    const payload = await response.json().catch(() => null);
    throw new StaffRequestError(response.status, payload?.error?.code);
  }
  return response;
}

export function staffErrorMessage(error: unknown, accessDeniedMessage?: string): string {
  if (error instanceof StaffRequestError) {
    switch (error.code) {
      case "AUTH_CHALLENGE_INVALID":
        return "The email code or sign-in attempt is no longer valid. Check the code or start again.";
      case "STAFF_MFA_INVALID":
        return "The verification code could not be accepted. Try a fresh code or start again.";
      case "CSRF_INVALID":
        return "This sign-in or session could not be verified. Start again or refresh your session.";
      case "STAFF_STEP_UP_REQUIRED":
        return "Enter a fresh authenticator code to continue.";
      case "RESPONDER_AREA_REQUEST_CONFLICT":
        return "The proposed or approved service area is no longer valid for this decision. Refresh the application and check the current area.";
      case "RESPONDER_REVIEW_CONFLICT":
        return "The current verification state does not allow this action. Refresh the application.";
      case "JOB_NOT_RETRYABLE":
        return "This job cannot be requeued with its current status or delivery access. Refresh the queue.";
      case "VERSION_CONFLICT":
        return "The case changed. Refresh the case and check its current version before submitting again.";
      case "TRANSITION_NOT_ALLOWED":
      case "CASE_ALREADY_ASSIGNED":
        return "This action conflicts with the current case or assignment. Refresh the case before continuing.";
      case "ACCESS_DENIED":
        return error.status === 403 && accessDeniedMessage ? accessDeniedMessage : "Your current staff access does not allow this request.";
    }
    if (error.status === 404) {
      return "This item is no longer available within your staff scope.";
    }
    if (error.status === 429) {
      return "Too many attempts. Wait before trying again.";
    }
    if (error.status === 400) {
      return "Check the submitted information and try again.";
    }
  }
  return "The request could not be completed. Try again.";
}
