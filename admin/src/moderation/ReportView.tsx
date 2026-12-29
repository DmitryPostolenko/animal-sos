import { useEffect, useState } from "react";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import { ModerationActions, PhotoModeration } from "./ModerationActions";
import { ReportedMessage } from "./ReportedMessage";

export const reportStatuses = ["pending_review", "resolved", "dismissed"] as const;
export const reportTargets = { case: "Case", media: "Photo", message: "Message", user: "User" } as const;
export type ReportStatus = (typeof reportStatuses)[number];
type TargetType = keyof typeof reportTargets;

export type ReportSummary = {
  id: string;
  region_id: string;
  target_type: TargetType;
  target_id: string;
  category: string;
  status: ReportStatus;
  created_at: string;
  appeal_status: ReportStatus | null;
};

type ReportDetail = Omit<ReportSummary, "appeal_status"> & {
  reporter_id: string;
  explanation: string | null;
  appeal: { id: string; status: ReportStatus; explanation: string; created_at: string } | null;
};

function useModerationDetail<T>(path: string, onSessionExpired: () => void) {
  const [detail, setDetail] = useState<T | null>(null);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);

  // biome-ignore lint/correctness/useExhaustiveDependencies: The revision requests the same scoped detail again.
  useEffect(() => {
    const controller = new AbortController();
    void staffRequest(path, { signal: controller.signal })
      .then((response) => response.json() as Promise<T>)
      .then((result) => {
        if (!controller.signal.aborted) setDetail(result);
      })
      .catch((failure) => {
        if (controller.signal.aborted) return;
        if (failure instanceof StaffRequestError && failure.status === 401) {
          onSessionExpired();
          return;
        }
        setError(staffErrorMessage(failure));
      });
    return () => controller.abort();
  }, [onSessionExpired, path, revision]);

  function refresh() {
    setDetail(null);
    setError("");
    setRevision((value) => value + 1);
  }
  return { detail, error, refresh };
}

function DetailStatus({ item, error, refresh }: { item: string; error: string; refresh: () => void }) {
  if (!error) return <p role="status">Loading {item}…</p>;
  return (
    <>
      <p role="alert">{error}</p>
      <button type="button" className="secondary" onClick={refresh}>
        Retry {item}
      </button>
    </>
  );
}

const replyTemplates = {
  pending_review: [["reports.received", "Report received"]],
  resolved: [
    ["reports.review_complete", "Review complete"],
    ["reports.action_taken", "Action taken"],
  ],
  dismissed: [
    ["reports.review_complete", "Review complete"],
    ["reports.dismissed", "Report dismissed"],
  ],
} as const;

export function ReportView({ id, onQueueRefresh, onClose, ...session }: CoverageSession & { id: string; onQueueRefresh: () => void; onClose: () => void }) {
  const path = `/reports/${id}`;
  const { detail, error, refresh } = useModerationDetail<ReportDetail>(path, session.onSessionExpired);
  const [notice, setNotice] = useState("");
  const [targetOpen, setTargetOpen] = useState(false);

  function reloadReport() {
    refresh();
    onQueueRefresh();
  }

  const decisionActions =
    detail?.status === "pending_review"
      ? [
          {
            label: "Uphold report",
            path: `${path}/decision`,
            effect:
              "This resolves the report and queues a review-complete message for the reporter. Any change to the reported target requires a separate action.",
            result: "Report upheld.",
            body: { action: "uphold" },
          },
          {
            label: "Dismiss report",
            path: `${path}/decision`,
            effect: "This dismisses the report and queues a review-complete message for the reporter.",
            result: "Report dismissed.",
            body: { action: "dismiss" },
          },
        ]
      : [];
  const appealActions =
    detail?.appeal?.status === "pending_review"
      ? [
          {
            label: "Affirm report decision",
            path: `${path}/appeal/decision`,
            effect: "This closes the appeal and upholds the existing report decision.",
            result: "Report decision affirmed.",
            body: { action: "affirm" },
          },
          {
            label: "Reopen report review",
            path: `${path}/appeal/decision`,
            effect: "This closes the appeal and returns the report to the review queue.",
            result: "Report reopened for review.",
            body: { action: "reopen_review" },
          },
        ]
      : [];
  const replyActions =
    detail?.status && replyTemplates[detail.status]
      ? replyTemplates[detail.status].map(([key, label]) => ({
          label: `Reply: ${label}`,
          path: `${path}/reply`,
          effect: `Queue the approved “${label}” template for the reporter’s in-app inbox.`,
          result: "Reply queued for the reporter.",
          body: { message_key: key },
          freshProof: false,
        }))
      : [];

  return (
    <article aria-label="Report detail">
      <h3>Report {id}</h3>
      <div className="staff-actions">
        <button type="button" className="secondary" onClick={onClose}>
          Close report
        </button>
      </div>
      {notice && <p role="status">{notice}</p>}
      {detail && detail.id === id ? (
        <>
          <dl>
            <dt>Reported item</dt>
            <dd>
              {reportTargets[detail.target_type]} · {detail.target_id}
            </dd>
            <dt>Region</dt>
            <dd>{detail.region_id}</dd>
            <dt>Category</dt>
            <dd>{detail.category.replaceAll("_", " ")}</dd>
            <dt>Status</dt>
            <dd>{detail.status.replaceAll("_", " ")}</dd>
            <dt>Reporter ID</dt>
            <dd>{detail.reporter_id}</dd>
            <dt>Explanation</dt>
            <dd className="case-chat-message">{detail.explanation ?? "No explanation provided"}</dd>
          </dl>
          {detail.appeal && (
            <section aria-label="Report appeal">
              <h4>Appeal</h4>
              <p>
                {detail.appeal.status.replaceAll("_", " ")} ·{" "}
                <time dateTime={detail.appeal.created_at}>{new Date(detail.appeal.created_at).toLocaleString()}</time>
              </p>
              <p className="case-chat-message">{detail.appeal.explanation}</p>
            </section>
          )}
          {targetOpen ? (
            <section aria-label="Reported target">
              <h4>Target moderation</h4>
              <button type="button" className="secondary" onClick={() => setTargetOpen(false)}>
                Close target
              </button>
              <TargetReview
                key={`${detail.id}:${detail.region_id}:${detail.target_type}:${detail.target_id}`}
                report={detail}
                onSaved={setNotice}
                onRefresh={reloadReport}
                {...session}
              />
            </section>
          ) : (
            <ModerationActions
              id="report-command"
              actions={[...decisionActions, ...appealActions, ...replyActions]}
              onSaved={(message) => {
                setNotice(message);
                reloadReport();
              }}
              onRefresh={reloadReport}
              {...session}
            >
              <button type="button" className="secondary" onClick={() => setTargetOpen(true)}>
                Open reported {reportTargets[detail.target_type].toLowerCase()}
              </button>
            </ModerationActions>
          )}
        </>
      ) : (
        <DetailStatus item="report" error={detail ? "The requested report could not be verified." : error} refresh={refresh} />
      )}
    </article>
  );
}

type TargetProps = CoverageSession & { id: string; onSaved: (message: string) => void };

function TargetReview({ report, onRefresh, ...props }: Omit<TargetProps, "id"> & { report: ReportDetail; onRefresh: () => void }) {
  const id = report.target_id;
  switch (report.target_type) {
    case "case":
      return <CaseModeration id={id} {...props} />;
    case "media":
      return <PhotoModeration id={id} canReview onRefresh={onRefresh} {...props} />;
    case "message":
      return <MessageModeration report={report} onRefresh={onRefresh} {...props} />;
    case "user":
      return <UserModeration id={id} {...props} />;
  }
}

function CaseModeration({ id, onSaved, ...session }: TargetProps) {
  const { detail, error, refresh } = useModerationDetail<{ status: string; moderation_state: string; version: number }>(
    `/cases/${id}`,
    session.onSessionExpired,
  );
  if (!detail) return <DetailStatus item="case" error={error} refresh={refresh} />;
  const path = `/cases/${id}/moderation`;
  return (
    <ModerationActions
      id="case-moderation"
      onRefresh={refresh}
      onSaved={(message) => {
        onSaved(message);
        refresh();
      }}
      {...session}
      actions={[
        {
          label: "Hide case",
          path,
          version: detail.version,
          effect: "This hides the case and may hand active coordination off to the regional operator. Case history is retained.",
          result: "Case hidden.",
          body: { action: "hide" },
        },
        {
          label: "Restrict case",
          path,
          version: detail.version,
          effect:
            "This removes the case from public view. An ordinary responder keeps the primary slot but loses access to the case and chat. The operator must monitor the hold until access returns or the assignment ends. A qualified responder with continuing access can still coordinate.",
          result: "Case restricted.",
          body: { action: "restrict" },
        },
        {
          label: "Restore case visibility",
          path,
          version: detail.version,
          effect: "This returns the case to the normal visibility policy.",
          result: "Case visibility restored.",
          body: { action: "restore" },
        },
      ]}
    >
      <p>
        Case status {detail.status.replaceAll("_", " ")} · Moderation {detail.moderation_state.replaceAll("_", " ")} · Version {detail.version}
      </p>
      <button type="button" className="secondary" onClick={refresh}>
        Refresh case status
      </button>
    </ModerationActions>
  );
}

function MessageModeration({ report, onSaved, onRefresh, ...session }: Omit<TargetProps, "id"> & { report: ReportDetail; onRefresh: () => void }) {
  const path = `/messages/${report.target_id}/moderation`;
  const activeReview = report.status === "pending_review" || report.appeal?.status === "pending_review";
  return (
    <ModerationActions
      id="message-moderation"
      onSaved={onSaved}
      onRefresh={onRefresh}
      {...session}
      actions={[
        {
          label: "Hide message",
          path,
          effect: "This hides the message from participants.",
          result: "Message hidden.",
          body: { action: "hide" },
        },
        {
          label: "Remove message",
          path,
          effect: "This permanently removes the message from participant view. Choose Hide message if you may need to restore it later.",
          result: "Message removed.",
          body: { action: "remove" },
        },
        {
          label: "Restore message",
          path,
          effect: "This returns a hidden message to its usual chat visibility rules.",
          result: "Message restored.",
          body: { action: "restore" },
        },
      ]}
    >
      {activeReview ? (
        <ReportedMessage reportId={report.id} messageId={report.target_id} {...session} />
      ) : (
        <p>Message text is available only while a report or appeal is under review.</p>
      )}
    </ModerationActions>
  );
}

function UserModeration({ id, onSaved, ...session }: TargetProps) {
  type UserSummary = { status: string; display_name: string | null; locale: string | null; created_at: string };
  const { detail, error, refresh } = useModerationDetail<UserSummary>(`/users/${id}`, session.onSessionExpired);
  if (!detail) return <DetailStatus item="account summary" error={error} refresh={refresh} />;
  const path = `/users/${id}`;
  const statusActions =
    detail.status === "active"
      ? [
          {
            label: "Suspend account",
            path: `${path}/status`,
            effect: "This revokes active sessions and device bindings. Incompatible active assignments are handed to the regional operator.",
            result: "Account suspended.",
            body: { status: "suspended" },
          },
        ]
      : detail.status === "suspended"
        ? [
            {
              label: "Restore account",
              path: `${path}/status`,
              effect: "This restores the account to active status. The user can sign in again.",
              result: "Account restored.",
              body: { status: "active" },
            },
          ]
        : [];
  const warningActions =
    detail.status === "active"
      ? [
          ["moderation.safety_warning", "safety"],
          ["moderation.privacy_warning", "privacy"],
          ["moderation.conduct_warning", "conduct"],
        ].map(([key, label]) => ({
          label: `Send ${label} warning`,
          path: `${path}/warn`,
          effect: `Queue an approved ${label} warning in this user’s in-app inbox.`,
          result: "Account warning queued.",
          body: { message_key: key },
          freshProof: false,
        }))
      : [];

  return (
    <ModerationActions
      id="user-moderation"
      actions={[...statusActions, ...warningActions]}
      onSaved={(message) => {
        onSaved(message);
        refresh();
      }}
      onRefresh={refresh}
      {...session}
    >
      <dl>
        <dt>Account status</dt>
        <dd>{detail.status.replaceAll("_", " ")}</dd>
        <dt>Display name</dt>
        <dd>{detail.display_name ?? "Unavailable"}</dd>
        <dt>Locale</dt>
        <dd>{detail.locale ?? "Unavailable"}</dd>
        <dt>Created</dt>
        <dd>{new Date(detail.created_at).toLocaleString()}</dd>
      </dl>
    </ModerationActions>
  );
}
