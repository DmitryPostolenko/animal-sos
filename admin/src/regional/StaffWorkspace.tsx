import { useEffect, useRef, useState } from "react";
import { AuditLog } from "../audit/AuditLog";
import { Cases } from "../cases/Cases";
import { caseFilterQuery, type CaseRoute, caseRouteHash, parseCaseRoute } from "../cases/caseRoute";
import { Contacts } from "../contacts/Contacts";
import { Moderation } from "../moderation/Moderation";
import { Operations } from "../operations/Operations";
import { Regions } from "../regions/Regions";
import { Responders } from "../responders/Responders";
import type { StaffRole } from "../staffApi";
import { StaffWriteNotices } from "./StaffWriteNotices";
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

function panelFromHistory(): Panel {
  const panel: unknown = window.history.state?.staffPanel;
  return panels.find(([name]) => name !== "cases" && name === panel)?.[0] ?? "audit";
}

type WorkspaceProps = CoverageSession & { userId: string; roles: StaffRole[] };

export function StaffWorkspace({ suspended = false, ...props }: WorkspaceProps & { suspended?: boolean }) {
  const { csrf, roles, userId, onSessionExpired } = props;
  const scope = JSON.stringify([userId, roles.map(({ role, region_id }) => JSON.stringify([role, region_id])).sort()]);
  const [session, setSession] = useState({ scope, csrf, revision: 0 });
  if (session.scope !== scope || session.csrf !== csrf) {
    setSession({ scope, csrf, revision: session.revision + 1 });
    return null;
  }
  return (
    <StaffWriteNotices key={session.revision} csrf={csrf} onSessionExpired={onSessionExpired} suspended={suspended}>
      <WorkspacePanels {...props} />
    </StaffWriteNotices>
  );
}

function WorkspacePanels({ userId, roles, csrf, onSessionExpired }: WorkspaceProps) {
  const [panel, setPanel] = useState<Panel>(() => (parseCaseRoute(window.location.hash) ? "cases" : panelFromHistory()));
  const [caseRoute, setCaseRoute] = useState<CaseRoute>(() => parseCaseRoute(window.location.hash) ?? { filters: {} });
  const [historyRevision, setHistoryRevision] = useState(0);
  const lastLocation = useRef(window.location.href);
  const [visited, setVisited] = useState({ audit: true, regions: false, contacts: false });
  const isAdmin = roles.some(({ role, region_id }) => role === "admin" && region_id === null);
  const scopedRegions = roles.flatMap(({ role, region_id }) => (role === "moderator" && region_id ? [region_id] : []));
  const regions = useStaffPages<StaffRegion>("/regions", onSessionExpired, { enabled: visited.regions || visited.contacts });
  const regionPage = regions.view.kind === "loaded" ? regions.view.page.items : [];

  useEffect(() => {
    function restoreLocation(event?: Event) {
      // A traversal can emit both events. Only actual changes restart the view.
      if (event && lastLocation.current === window.location.href) return;
      lastLocation.current = window.location.href;
      if (event) setHistoryRevision((revision) => revision + 1);
      const route = parseCaseRoute(window.location.hash);
      if (route) {
        const hash = caseRouteHash(route);
        if (hash !== window.location.hash) {
          const url = window.location.pathname + hash;
          lastLocation.current = new URL(url, window.location.href).href;
          window.history.replaceState(null, "", url);
        }
        setCaseRoute(route);
        setPanel("cases");
      } else {
        const restored = panelFromHistory();
        setCaseRoute({ filters: {} });
        setVisited((current) => ({ ...current, [restored]: true }));
        setPanel(restored);
      }
    }
    restoreLocation();
    window.addEventListener("popstate", restoreLocation);
    window.addEventListener("hashchange", restoreLocation);
    return () => {
      window.removeEventListener("popstate", restoreLocation);
      window.removeEventListener("hashchange", restoreLocation);
    };
  }, []);

  function openCases(route: CaseRoute) {
    const hash = caseRouteHash(route);
    if (hash !== window.location.hash) {
      const url = window.location.pathname + hash;
      lastLocation.current = new URL(url, window.location.href).href;
      window.history.pushState(null, "", url);
    }
    setCaseRoute(parseCaseRoute(hash) ?? { filters: {} });
    setPanel("cases");
  }

  function selectPanel(next: Panel) {
    setVisited((current) => ({ ...current, [next]: true }));
    if (next === "cases") {
      openCases({ filters: panel === "cases" ? caseRoute.filters : {} });
    } else {
      const state = { staffPanel: next };
      const url = window.location.pathname;
      lastLocation.current = new URL(url, window.location.href).href;
      if (parseCaseRoute(window.location.hash)) {
        window.history.pushState(state, "", url);
      } else {
        window.history.replaceState(state, "", url);
      }
      setPanel(next);
    }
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
      {panel === "cases" && (
        <Cases
          key={`${userId}:${caseFilterQuery(caseRoute.filters)}:${historyRevision}`}
          route={caseRoute}
          onRoute={openCases}
          canRemoveCase={isAdmin}
          csrf={csrf}
          onSessionExpired={onSessionExpired}
        />
      )}
      {panel === "moderation" && <Moderation csrf={csrf} onSessionExpired={onSessionExpired} />}
      {panel === "operations" && (
        <Operations
          isAdmin={isAdmin}
          scopedRegions={scopedRegions}
          csrf={csrf}
          onSessionExpired={onSessionExpired}
          onCase={(id) => openCases({ caseID: id, filters: {} })}
        />
      )}
      {panel === "regions" && <Regions list={regions} isAdmin={isAdmin} csrf={csrf} onSessionExpired={onSessionExpired} />}
      {panel === "responders" && <Responders userId={userId} isAdmin={isAdmin} scopedRegions={scopedRegions} csrf={csrf} onSessionExpired={onSessionExpired} />}
      {panel === "contacts" && (
        <Contacts isAdmin={isAdmin} scopedRegions={scopedRegions} regionPage={regionPage} csrf={csrf} onSessionExpired={onSessionExpired} />
      )}
    </>
  );
}
