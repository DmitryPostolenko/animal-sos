import { useState } from "react";
import { AuditLog } from "../audit/AuditLog";
import { Cases } from "../cases/Cases";
import { Contacts } from "../contacts/Contacts";
import { Moderation } from "../moderation/Moderation";
import { Operations } from "../operations/Operations";
import { Regions } from "../regions/Regions";
import { Responders } from "../responders/Responders";
import type { StaffRole } from "../staffApi";
import { type CoverageSession, type StaffRegion, useStaffPages } from "./staffCoverage";

const panels = [
  ["cases", "Case coordination"],
  ["moderation", "Moderation"],
  ["operations", "Operations"],
  ["audit", "Audit log"],
  ["regions", "Regions"],
  ["contacts", "Regional contacts"],
  ["responders", "Responder verification"],
] as const;

type Panel = (typeof panels)[number][0];

export function StaffWorkspace({ userId, roles, csrf, onSessionExpired }: CoverageSession & { userId: string; roles: StaffRole[] }) {
  const [panel, setPanel] = useState<Panel>("audit");
  const [caseToOpen, setCaseToOpen] = useState<string>();
  const [visited, setVisited] = useState({ audit: true, regions: false, contacts: false });
  const isAdmin = roles.some(({ role, region_id }) => role === "admin" && region_id === null);
  const scopedRegions = roles.flatMap(({ role, region_id }) => (role === "moderator" && region_id ? [region_id] : []));
  const regions = useStaffPages<StaffRegion>("/regions", onSessionExpired, { enabled: visited.regions || visited.contacts });
  const regionPage = regions.view.kind === "loaded" ? regions.view.page.items : [];

  function selectPanel(next: Panel) {
    setVisited((current) => ({ ...current, [next]: true }));
    setCaseToOpen(undefined);
    setPanel(next);
  }

  return (
    <>
      <nav className="staff-actions coverage-nav" aria-label="Staff workspace">
        {panels.map(([key, label]) => (
          <button key={key} type="button" className={panel === key ? undefined : "secondary"} aria-pressed={panel === key} onClick={() => selectPanel(key)}>
            {label}
          </button>
        ))}
      </nav>
      <div hidden={panel !== "audit"}>
        <AuditLog roles={roles} onSessionExpired={onSessionExpired} />
      </div>
      {panel === "cases" && <Cases initialCaseId={caseToOpen} canRemoveCase={isAdmin} csrf={csrf} onSessionExpired={onSessionExpired} />}
      {panel === "moderation" && <Moderation csrf={csrf} onSessionExpired={onSessionExpired} />}
      {panel === "operations" && (
        <Operations
          isAdmin={isAdmin}
          scopedRegions={scopedRegions}
          csrf={csrf}
          onSessionExpired={onSessionExpired}
          onCase={(id) => {
            setCaseToOpen(id);
            setPanel("cases");
          }}
        />
      )}
      {visited.regions && (
        <div hidden={panel !== "regions"}>
          <Regions list={regions} isAdmin={isAdmin} csrf={csrf} onSessionExpired={onSessionExpired} />
        </div>
      )}
      {panel === "responders" && <Responders userId={userId} isAdmin={isAdmin} scopedRegions={scopedRegions} csrf={csrf} onSessionExpired={onSessionExpired} />}
      {visited.contacts && (
        <div hidden={panel !== "contacts"}>
          <Contacts isAdmin={isAdmin} scopedRegions={scopedRegions} regionPage={regionPage} csrf={csrf} onSessionExpired={onSessionExpired} />
        </div>
      )}
    </>
  );
}
