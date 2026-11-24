import { useState } from "react";
import {
  type CommandCallbacks,
  CommandForm,
  HoursInput,
  HoursSummary,
  PageStatus,
  ReasonInput,
  changes,
  field,
  readHours,
  reason,
} from "../regional/CoverageFields";
import type { Command, CoverageSession, Point, StaffPages, StaffRegion } from "../regional/staffCoverage";

type RegionData = Omit<StaffRegion, "id">;

const emptyRegion: RegionData = {
  name: "",
  enabled: false,
  timezone: "",
  locale: "",
  polygon: [],
  operator_hours: [],
  public_grid_m: 500,
  responder_radius_max_m: 50000,
};

export function Regions({ list, isAdmin, ...session }: CoverageSession & { list: StaffPages<StaffRegion>; isAdmin: boolean }) {
  const [editor, setEditor] = useState<{ region?: StaffRegion } | null>(null);
  const [notice, setNotice] = useState("");

  function open(region?: StaffRegion) {
    setNotice("");
    setEditor({ region });
  }

  return (
    <section className="coverage-section" aria-labelledby="regions-heading">
      <h3 id="regions-heading">Service regions</h3>
      {notice && <p role="status">{notice}</p>}
      {isAdmin && editor === null && (
        <button type="button" onClick={() => open()}>
          Add region
        </button>
      )}
      {isAdmin && editor && (
        <RegionEditor
          region={editor.region}
          onCancel={(needsRefresh) => {
            setEditor(null);
            if (needsRefresh) {
              list.load();
            }
          }}
          onSaved={() => {
            setNotice(editor.region ? "Region updated." : "Region created.");
            setEditor(null);
            list.load();
          }}
          {...session}
        />
      )}
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul className="coverage-items">
          {list.view.page.items.map((region) => (
            <li key={region.id} className="coverage-item">
              <h4>{region.name}</h4>
              <dl>
                <dt>Region ID</dt>
                <dd>
                  <code>{region.id}</code>
                </dd>
                <dt>Service</dt>
                <dd>{region.enabled ? "Enabled" : "Disabled"}</dd>
                <dt>Time zone</dt>
                <dd>{region.timezone}</dd>
                <dt>Locale</dt>
                <dd>{region.locale}</dd>
                <dt>Operator hours</dt>
                <dd>
                  <HoursSummary hours={region.operator_hours} />
                </dd>
                <dt>Public grid</dt>
                <dd>{region.public_grid_m} m</dd>
                <dt>Maximum responder radius</dt>
                <dd>{region.responder_radius_max_m} m</dd>
              </dl>
              <details>
                <summary>Coverage polygon</summary>
                <pre>{JSON.stringify(region.polygon, null, 2)}</pre>
              </details>
              {isAdmin && editor === null && (
                <button type="button" className="secondary" onClick={() => open(region)}>
                  Edit region<span className="visually-hidden"> {region.name}</span>
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      <PageStatus list={list} label="regions" />
    </section>
  );
}

function isPoint(point: unknown): point is Point {
  return (
    typeof point === "object" &&
    point !== null &&
    Object.keys(point).length === 2 &&
    "lat" in point &&
    typeof point.lat === "number" &&
    Math.abs(point.lat) <= 90 &&
    "lon" in point &&
    typeof point.lon === "number" &&
    Math.abs(point.lon) <= 180
  );
}

function readPolygon(raw: string): Point[][] {
  let polygon: unknown;
  try {
    polygon = JSON.parse(raw);
  } catch {
    throw new Error("Enter the coverage polygon as valid JSON.");
  }
  if (!Array.isArray(polygon) || !polygon.length || polygon.length > 16) {
    throw new Error("Enter one exterior ring and up to 15 optional holes.");
  }
  for (const ring of polygon) {
    if (!Array.isArray(ring) || ring.length < 4 || ring.length > 2000 || !ring.every(isPoint)) {
      throw new Error("Each ring needs 4 to 2000 points with numeric lat and lon coordinates.");
    }
    const first = ring[0];
    const last = ring[ring.length - 1];
    if (first.lat !== last.lat || first.lon !== last.lon) {
      throw new Error("Close each ring by repeating the first point at the end.");
    }
  }
  return polygon;
}

function RegionEditor({ region, ...formProps }: CoverageSession & CommandCallbacks & { region?: StaffRegion }) {
  const initial = region ?? emptyRegion;

  function readCommand(data: FormData): Command {
    const name = field(data, "name");
    const timezone = field(data, "timezone");
    if (!name || !timezone) {
      throw new Error("Enter a name and an IANA time zone.");
    }
    const values: RegionData = {
      name,
      timezone,
      locale: field(data, "locale"),
      enabled: data.has("enabled"),
      polygon: readPolygon(field(data, "polygon")),
      operator_hours: readHours(field(data, "hours")),
      public_grid_m: Number(field(data, "public_grid_m")),
      responder_radius_max_m: Number(field(data, "responder_radius_max_m")),
    };
    const write = region ? changes(values, region) : values;
    if (Object.keys(write).length === 0) {
      throw new Error("Change at least one region setting before saving.");
    }
    return {
      method: region ? "PATCH" : "POST",
      path: region ? `/regions/${encodeURIComponent(region.id)}` : "/regions",
      body: { ...write, reason: reason(data) },
    };
  }

  return (
    <CommandForm
      id="region"
      title={region ? `Edit ${region.name}` : "Add region"}
      label={region ? "Save region" : "Create region"}
      freshProof
      readCommand={readCommand}
      {...formProps}
    >
      <label htmlFor="region-name">Region name</label>
      <input id="region-name" name="name" defaultValue={initial.name} maxLength={120} required />
      <label htmlFor="region-timezone">IANA time zone</label>
      <input id="region-timezone" name="timezone" defaultValue={initial.timezone} placeholder="Europe/Sofia" maxLength={64} required />
      <label htmlFor="region-locale">Locale tag</label>
      <input
        id="region-locale"
        name="locale"
        defaultValue={initial.locale}
        placeholder="en"
        maxLength={35}
        pattern="[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*"
        required
      />
      <label className="inline-choice">
        <input type="checkbox" name="enabled" defaultChecked={initial.enabled} /> Enable service in this region
      </label>
      <label htmlFor="region-polygon">Coverage polygon (JSON)</label>
      <p id="region-polygon-help" className="field-hint muted">
        Enter an array of rings with points like {'{"lat": 0, "lon": 0}'}. Put the exterior ring first, followed by any holes. Repeat the first point as the
        last point of each ring.
      </p>
      <textarea
        id="region-polygon"
        className="coverage-polygon"
        name="polygon"
        rows={7}
        aria-describedby="region-polygon-help"
        defaultValue={region ? JSON.stringify(region.polygon, null, 2) : ""}
        required
      />
      <HoursInput id="region-hours" hours={initial.operator_hours} />
      <label htmlFor="region-grid">Public location grid (m)</label>
      <input id="region-grid" type="number" name="public_grid_m" min={250} max={5000} defaultValue={initial.public_grid_m} required />
      <label htmlFor="region-radius">Maximum responder radius (m)</label>
      <input id="region-radius" type="number" name="responder_radius_max_m" min={1000} max={50000} defaultValue={initial.responder_radius_max_m} required />
      <ReasonInput id="region-reason" />
    </CommandForm>
  );
}
