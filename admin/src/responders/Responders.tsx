import { type FormEvent, useEffect, useState } from "react";
import { CommandForm, PageStatus, ReasonInput, field, reason, uuidPattern } from "../regional/CoverageFields";
import { type CoverageSession, type Point, useStaffPages } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";
import { VerificationContact } from "./VerificationContact";

const statuses = {
  pending_review: "Pending review",
  approved: "Approved",
  rejected: "Rejected",
  suspended: "Suspended",
};
const capabilities = {
  basic_assistance: "Basic assistance",
  transport: "Transport",
  wildlife_handling: "Wildlife handling",
  veterinary_care: "Veterinary care",
};
const reviewLabels = {
  approved: "Approve verification",
  rejected: "Reject application",
  suspended: "Suspend verification",
};
type Status = keyof typeof statuses;
type Capability = keyof typeof capabilities;
type Outcome = keyof typeof reviewLabels;

type ResponderSummary = {
  id: string;
  region_id: string;
  verification_status: Status;
  requested_capabilities: Capability[];
  updated_at: string;
};

type ResponderItem = ResponderSummary & { area_review_pending: boolean };
type Responder = ResponderSummary & {
  display_name: string;
  organization_name: string | null;
  area_center: Point | null;
  radius_m: number | null;
  approved_capabilities: Capability[];
  availability: "available" | "paused";
  requested_area: { id: string; area_center: Point; radius_m: number } | null;
};

export function Responders({
  userId,
  isAdmin,
  scopedRegions,
  ...session
}: CoverageSession & {
  userId: string;
  isAdmin: boolean;
  scopedRegions: string[];
}) {
  const list = useStaffPages<ResponderItem>("/responders", session.onSessionExpired);
  const [selected, setSelected] = useState<string | null>(null);

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSelected(null);
    const data = new FormData(event.currentTarget);
    const filters = new URLSearchParams();
    for (const name of ["region_id", "verification_status", "area_review_pending"]) {
      const value = field(data, name);
      if (value) {
        filters.set(name, value);
      }
    }
    list.load(filters.toString());
  }

  return (
    <section className="coverage-section" aria-labelledby="responders-heading">
      <h3 id="responders-heading">Responder verification</h3>
      {selected && (
        <ResponderDetail
          key={selected}
          id={selected}
          isOwnApplication={selected === userId}
          onClose={() => setSelected(null)}
          onSaved={() => list.load()}
          {...session}
        />
      )}
      <form method="post" onSubmit={applyFilters}>
        <fieldset disabled={list.view.kind === "loading"}>
          <label htmlFor="responders-region-filter">Region {isAdmin ? "ID (optional)" : ""}</label>
          {isAdmin ? (
            <input id="responders-region-filter" name="region_id" pattern={uuidPattern} maxLength={36} autoComplete="off" />
          ) : (
            <select id="responders-region-filter" name="region_id">
              <option value="">All assigned regions</option>
              {scopedRegions.map((regionId) => (
                <option key={regionId} value={regionId}>
                  {regionId}
                </option>
              ))}
            </select>
          )}
          <label htmlFor="responders-status-filter">Verification status</label>
          <select id="responders-status-filter" name="verification_status">
            <option value="">All verification states</option>
            {Object.entries(statuses).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
          <label htmlFor="responders-area-filter">Service area review</label>
          <select id="responders-area-filter" name="area_review_pending">
            <option value="">All service areas</option>
            <option value="true">Proposal pending</option>
            <option value="false">No proposal pending</option>
          </select>
          <button type="submit" className="secondary">
            Apply responder filters
          </button>
        </fieldset>
      </form>
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul className="coverage-items">
          {list.view.page.items.map((item) => (
            <li key={item.id} className="coverage-item">
              <h4>{statuses[item.verification_status] ?? "Unknown verification state"}</h4>
              <dl>
                <dt>Responder</dt>
                <dd>
                  <code>{item.id}</code>
                </dd>
                <dt>Region</dt>
                <dd>
                  <code>{item.region_id}</code>
                </dd>
                <dt>Requested capabilities</dt>
                <dd>{formatCapabilities(item.requested_capabilities)}</dd>
                <dt>Area review</dt>
                <dd>{item.area_review_pending ? "Proposal pending" : "No proposal pending"}</dd>
                <dt>Updated</dt>
                <dd>
                  <time dateTime={item.updated_at}>{item.updated_at}</time>
                </dd>
              </dl>
              <button type="button" className="secondary" aria-pressed={selected === item.id} onClick={() => setSelected(item.id)}>
                View application<span className="visually-hidden"> {item.id}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      <PageStatus list={list} label="responder applications" />
    </section>
  );
}

function formatCapabilities(values: Capability[]) {
  return values.length ? values.map((value) => capabilities[value] ?? "Unknown capability").join(", ") : "None";
}

function formatArea(center: Point | null, radius: number | null) {
  return center && radius !== null ? `${center.lat}, ${center.lon} · ${radius.toLocaleString()} m radius` : "None";
}

type DetailView = { kind: "loading" } | { kind: "loaded"; responder: Responder } | { kind: "failed"; message: string };

function ResponderDetail({
  id,
  isOwnApplication,
  onClose,
  onSaved,
  ...session
}: CoverageSession & {
  id: string;
  isOwnApplication: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [view, setView] = useState<DetailView>({ kind: "loading" });
  const [query, setQuery] = useState({ id });
  const [notice, setNotice] = useState("");
  const { onSessionExpired } = session;

  useEffect(() => {
    const controller = new AbortController();
    async function load() {
      try {
        const response = await staffRequest(`/responders/${query.id}`, { signal: controller.signal });
        const responder: Responder = await response.json();
        if (!controller.signal.aborted) {
          setView({ kind: "loaded", responder });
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
    void load();
    return () => controller.abort();
  }, [query, onSessionExpired]);

  function refresh() {
    setView({ kind: "loading" });
    setQuery({ id });
  }

  function saved() {
    setNotice("Verification decision saved.");
    onSaved();
    refresh();
  }

  return (
    <section className="coverage-item" aria-labelledby="responder-detail-heading">
      <h4 id="responder-detail-heading">Application detail</h4>
      <div className="staff-actions">
        <button type="button" className="secondary" onClick={onClose}>
          Close application
        </button>
        {view.kind !== "loading" && (
          <button type="button" className="secondary" onClick={refresh}>
            Refresh application
          </button>
        )}
      </div>
      {notice && <p role="status">{notice}</p>}
      {view.kind === "loading" && <p role="status">Loading responder application…</p>}
      {view.kind === "failed" && (
        <p className="staff-error" role="alert">
          {view.message}
        </p>
      )}
      {view.kind === "loaded" && (
        <LoadedDetail responder={view.responder} isOwnApplication={isOwnApplication} onRefresh={refresh} onSaved={saved} {...session} />
      )}
    </section>
  );
}

function LoadedDetail({
  responder,
  isOwnApplication,
  onRefresh,
  onSaved,
  ...session
}: CoverageSession & {
  responder: Responder;
  isOwnApplication: boolean;
  onRefresh: () => void;
  onSaved: () => void;
}) {
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const { verification_status: status, requested_area: proposal } = responder;
  const contactAllowed = status === "pending_review" || (status === "approved" && proposal !== null);
  const approvalAllowed = status === "pending_review" || status === "approved" || status === "suspended";
  return (
    <>
      <dl>
        <dt>Responder</dt>
        <dd>{responder.display_name}</dd>
        {responder.organization_name && (
          <>
            <dt>Stated organization</dt>
            <dd>{responder.organization_name}</dd>
          </>
        )}
        <dt>Region</dt>
        <dd>
          <code>{responder.region_id}</code>
        </dd>
        <dt>Verification</dt>
        <dd>{statuses[status] ?? "Unknown verification state"}</dd>
        <dt>Availability</dt>
        <dd>{responder.availability === "available" ? "Available" : responder.availability === "paused" ? "Paused" : "Unknown"}</dd>
        <dt>Requested capabilities</dt>
        <dd>{formatCapabilities(responder.requested_capabilities)}</dd>
        <dt>Approved capabilities</dt>
        <dd>{formatCapabilities(responder.approved_capabilities)}</dd>
        <dt>Approved service area</dt>
        <dd>{formatArea(responder.area_center, responder.radius_m)}</dd>
        <dt>Proposed service area</dt>
        <dd>{proposal ? formatArea(proposal.area_center, proposal.radius_m) : "No pending proposal"}</dd>
      </dl>
      {isOwnApplication && <p>Your application requires review by another staff member.</p>}
      {!isOwnApplication && !outcome && (
        <>
          {contactAllowed && <VerificationContact id={responder.id} reviewArea={status === "approved"} {...session} />}
          <div className="staff-actions">
            {approvalAllowed && (
              <button type="button" onClick={() => setOutcome("approved")}>
                {reviewLabels.approved}
              </button>
            )}
            {status === "pending_review" && (
              <button type="button" className="secondary" onClick={() => setOutcome("rejected")}>
                {reviewLabels.rejected}
              </button>
            )}
            {status === "approved" && (
              <button type="button" className="secondary" onClick={() => setOutcome("suspended")}>
                {reviewLabels.suspended}
              </button>
            )}
          </div>
        </>
      )}
      {outcome && (
        <ReviewForm
          outcome={outcome}
          responder={responder}
          onCancel={(needsRefresh) => {
            setOutcome(null);
            if (needsRefresh) {
              onRefresh();
            }
          }}
          onSaved={onSaved}
          {...session}
        />
      )}
    </>
  );
}

function ReviewForm({
  outcome,
  responder,
  ...props
}: CoverageSession & {
  outcome: Outcome;
  responder: Responder;
  onCancel: (needsRefresh: boolean) => void;
  onSaved: () => void;
}) {
  const approves = outcome === "approved";
  const proposal = responder.requested_area;
  const hasActiveArea = responder.area_center !== null && responder.radius_m !== null;
  const requiresProposal = responder.verification_status === "pending_review" || !hasActiveArea;
  function readCommand(data: FormData) {
    const body = { outcome, reason: reason(data) };
    if (!approves) {
      return { path: `/responders/${responder.id}/review`, method: "POST" as const, body };
    }
    const approved = data.getAll("capability").map(String);
    if (!approved.length) {
      throw new Error("Select at least one verified capability.");
    }
    const includesProposal = !hasActiveArea || data.get("approve_area") === "yes";
    if (requiresProposal && !proposal) {
      throw new Error("Refresh the application to read the pending service area.");
    }
    if (requiresProposal && !includesProposal) {
      throw new Error("Confirm the proposed service area for initial verification.");
    }
    return {
      path: `/responders/${responder.id}/review`,
      method: "POST" as const,
      body: { ...body, approved_capabilities: approved, ...(includesProposal && proposal ? { approved_area_request_id: proposal.id } : {}) },
    };
  }
  return (
    <CommandForm id="responder-review" title={reviewLabels[outcome]} label="Save verification decision" freshProof readCommand={readCommand} {...props}>
      {approves && (
        <>
          <fieldset>
            <legend>Verified capabilities</legend>
            {responder.requested_capabilities
              .filter((value) => Object.hasOwn(capabilities, value))
              .map((value) => (
                <label className="responder-choice" key={value}>
                  <input type="checkbox" name="capability" value={value} defaultChecked={responder.approved_capabilities.includes(value)} />
                  {capabilities[value]}
                </label>
              ))}
          </fieldset>
          {proposal &&
            (!hasActiveArea ? (
              <p>Approval activates the proposed service area.</p>
            ) : (
              <label className="responder-choice">
                <input type="checkbox" name="approve_area" value="yes" required={requiresProposal} />
                {requiresProposal ? "Approve the proposed service area (required for initial verification)" : "Approve the proposed service area"}
              </label>
            ))}
        </>
      )}
      <ReasonInput id="responder-review-reason" />
    </CommandForm>
  );
}
