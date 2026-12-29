import { type FormEvent, useState } from "react";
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
  uuidPattern,
} from "../regional/CoverageFields";
import { type Command, type CoverageSession, type Hours, type StaffRegion, useStaffPages } from "../regional/staffCoverage";

const categories = {
  animal_assistance: "Animal assistance",
  transport: "Transport",
  wildlife: "Wildlife",
  veterinary_care: "Veterinary care",
  operator: "Operator",
};
const capabilities = {
  basic_assistance: "Basic assistance",
  transport: "Transport",
  wildlife_handling: "Wildlife handling",
  veterinary_care: "Veterinary care",
};
type Category = keyof typeof categories;
type Capability = keyof typeof capabilities;

type ContactDetails = {
  category: Category;
  capabilities: Capability[];
  organization_name: string | null;
  name: string | null;
  phone: string | null;
  url: string | null;
  hours: Hours;
};
type Contact = ContactDetails & {
  id: string;
  region_id: string;
  name: string;
  verified_at: string;
  expires_at: string;
  verification_status: "current" | "expired";
  is_demo: boolean;
};
type RegionOptions = { isAdmin: boolean; scopedRegions: string[]; regionPage: StaffRegion[] };
type Editor = { kind: "create" } | { kind: "edit" | "remove"; contact: Contact };

export function Contacts({ isAdmin, scopedRegions, regionPage, ...session }: CoverageSession & RegionOptions) {
  const list = useStaffPages<Contact>("/contacts", session.onSessionExpired);
  const [editor, setEditor] = useState<Editor | null>(null);
  const [notice, setNotice] = useState("");
  const regionOptions = { isAdmin, scopedRegions, regionPage };

  function open(next: Editor) {
    setNotice("");
    setEditor(next);
  }

  function cancel(needsRefresh: boolean) {
    setEditor(null);
    if (needsRefresh) {
      list.load();
    }
  }

  function saved() {
    setNotice(editor?.kind === "remove" ? "Contact removed." : editor?.kind === "edit" ? "Contact updated." : "Contact added.");
    setEditor(null);
    list.load();
  }

  function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setEditor(null);
    const data = new FormData(event.currentTarget);
    const params = new URLSearchParams();
    for (const name of ["region_id", "category", "verification_status"]) {
      const value = field(data, name);
      if (value) {
        params.set(name, value);
      }
    }
    list.load(params.toString());
  }

  return (
    <section className="coverage-section" aria-labelledby="contacts-heading">
      <h3 id="contacts-heading">Regional contacts</h3>
      {notice && <p role="status">{notice}</p>}
      <form method="post" onSubmit={filter}>
        <fieldset disabled={list.view.kind === "loading"}>
          <RegionInput id="contacts-region-filter" required={false} {...regionOptions} />
          <CategoryInput id="contacts-category-filter" />
          <label htmlFor="contacts-verification-filter">Verification</label>
          <select id="contacts-verification-filter" name="verification_status">
            <option value="">All verification states</option>
            <option value="current">Current</option>
            <option value="expired">Expired</option>
          </select>
          <button type="submit" className="secondary">
            Apply contact filters
          </button>
        </fieldset>
      </form>
      {editor === null && (isAdmin || scopedRegions.length > 0) && (
        <button type="button" onClick={() => open({ kind: "create" })}>
          Add contact
        </button>
      )}
      {editor?.kind === "remove" && <RemoveContact contact={editor.contact} onCancel={cancel} onSaved={saved} {...session} />}
      {(editor?.kind === "create" || editor?.kind === "edit") && (
        <ContactEditor contact={editor.kind === "edit" ? editor.contact : undefined} onCancel={cancel} onSaved={saved} {...regionOptions} {...session} />
      )}
      {list.view.kind === "loaded" && list.view.page.items.length > 0 && (
        <ul className="coverage-items">
          {list.view.page.items.map((contact) => (
            <li key={contact.id} className="coverage-item">
              <h4>{contact.name}</h4>
              <ContactSummary contact={contact} region={regionPage.find(({ id }) => id === contact.region_id)} />
              {editor === null && (isAdmin || scopedRegions.includes(contact.region_id)) && (
                <div className="staff-actions">
                  <button type="button" className="secondary" onClick={() => open({ kind: "edit", contact })}>
                    Edit contact<span className="visually-hidden"> {contact.name}</span>
                  </button>
                  <button type="button" className="secondary" onClick={() => open({ kind: "remove", contact })}>
                    Remove contact<span className="visually-hidden"> {contact.name}</span>
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      <PageStatus list={list} label="contacts" />
    </section>
  );
}

function displayTimestamp(timestamp: string) {
  return <time dateTime={timestamp}>{timestamp.replace("T", " ").replace(/Z$/, " UTC")}</time>;
}

function ContactSummary({ contact, region }: { contact: Contact; region?: StaffRegion }) {
  const expired = contact.verification_status === "expired" || Date.parse(contact.expires_at) <= Date.now();
  return (
    <dl>
      <dt>Region</dt>
      <dd>
        {region ? `${region.name} · ` : ""}
        <code>{contact.region_id}</code>
      </dd>
      <dt>Category</dt>
      <dd>{categories[contact.category] ?? "Unknown category"}</dd>
      {contact.capabilities.length > 0 && (
        <>
          <dt>Capabilities</dt>
          <dd>{contact.capabilities.map((capability) => capabilities[capability] ?? "Unknown capability").join(", ")}</dd>
        </>
      )}
      {contact.organization_name && contact.organization_name !== contact.name && (
        <>
          <dt>Organization</dt>
          <dd>{contact.organization_name}</dd>
        </>
      )}
      {contact.phone && (
        <>
          <dt>Phone</dt>
          <dd>{contact.phone}</dd>
        </>
      )}
      {contact.url && (
        <>
          <dt>Website</dt>
          <dd>{contact.url}</dd>
        </>
      )}
      <dt>Hours</dt>
      <dd>
        <HoursSummary hours={contact.hours} />
      </dd>
      <dt>Verification</dt>
      <dd>
        {contact.is_demo && <strong>DEMO · excluded from the public directory</strong>}
        {expired && <strong className="expired-contact">Expired verification</strong>}
        {!expired && !contact.is_demo && "Current"}
      </dd>
      <dt>Verified at</dt>
      <dd>{displayTimestamp(contact.verified_at)}</dd>
      <dt>Expires at</dt>
      <dd>{displayTimestamp(contact.expires_at)}</dd>
    </dl>
  );
}

function RegionInput({ id, required, isAdmin, scopedRegions, regionPage }: RegionOptions & { id: string; required: boolean }) {
  if (isAdmin) {
    return (
      <>
        <label htmlFor={id}>Region ID{required ? "" : " (optional)"}</label>
        <input id={id} name="region_id" list={`${id}-options`} pattern={uuidPattern} maxLength={36} autoComplete="off" required={required} />
        <datalist id={`${id}-options`}>
          {regionPage.map((region) => (
            <option key={region.id} value={region.id} label={region.name} />
          ))}
        </datalist>
        {required && <p className="field-hint muted">Choose a region from the suggestions or copy its ID from the Regions view.</p>}
      </>
    );
  }

  return (
    <>
      <label htmlFor={id}>Region</label>
      <select id={id} name="region_id" defaultValue={required && scopedRegions.length === 1 ? scopedRegions[0] : ""} required={required}>
        <option value="" disabled={required}>
          {required ? "Select a region" : "All assigned regions"}
        </option>
        {scopedRegions.map((regionId) => (
          <option key={regionId} value={regionId}>
            {regionPage.find(({ id: listedId }) => listedId === regionId)?.name ?? regionId}
          </option>
        ))}
      </select>
    </>
  );
}

function CategoryInput({ id, category, required }: { id: string; category?: Category; required?: boolean }) {
  return (
    <>
      <label htmlFor={id}>Category</label>
      <select id={id} name="category" defaultValue={category ?? ""} required={required}>
        <option value="" disabled={required}>
          {required ? "Select a category" : "All categories"}
        </option>
        {Object.entries(categories).map(([value, label]) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </select>
    </>
  );
}

function readTimestamp(data: FormData, name: string): string {
  const timestamp = field(data, name);
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(timestamp) || !Number.isFinite(Date.parse(timestamp))) {
    throw new Error("Enter verification and expiration as UTC timestamps ending in Z.");
  }
  const seconds = timestamp.slice(0, 19);
  if (new Date(`${seconds}Z`).toISOString().slice(0, 19) !== seconds) {
    throw new Error("Enter a valid calendar date for verification and expiration.");
  }
  return timestamp;
}

function timestampOrder(timestamp: string) {
  const [seconds, fraction = ""] = timestamp.slice(0, -1).split(".");
  return `${seconds}.${fraction.padEnd(9, "0")}`;
}

function readDetails(data: FormData): ContactDetails {
  const name = field(data, "name") || null;
  const organization_name = field(data, "organization_name") || null;
  const rawPhone = field(data, "phone");
  const phone = rawPhone.replace(/[() .-]/g, "") || null;
  const url = field(data, "url") || null;
  if (!name && !organization_name) {
    throw new Error("Enter a contact name or an organization name.");
  }
  if (!phone && !url) {
    throw new Error("Enter at least one approved contact channel.");
  }
  if (rawPhone && (!phone || !/^\+[1-9][0-9]{6,14}$/.test(phone))) {
    throw new Error("Use an international phone number beginning with + and a country code.");
  }
  if (url) {
    const parsed = URL.parse(url);
    if (!url.startsWith("https://") || !parsed?.hostname || parsed.username || parsed.password || /[?#\s\p{Cc}]/u.test(url)) {
      throw new Error("Enter an HTTPS address without credentials, a query string, or a fragment.");
    }
  }
  const selected = field(data, "category") as Category;
  if (!Object.hasOwn(categories, selected)) {
    throw new Error("Select a contact category.");
  }
  return {
    category: selected,
    capabilities: Object.keys(capabilities).filter((value) => data.has(`capability-${value}`)) as Capability[],
    name,
    organization_name,
    phone,
    url,
    hours: readHours(field(data, "hours")),
  };
}

function ContactEditor({
  contact,
  isAdmin,
  scopedRegions,
  regionPage,
  ...formProps
}: CoverageSession & RegionOptions & CommandCallbacks & { contact?: Contact }) {
  function readCommand(data: FormData): Command {
    const details = readDetails(data);
    const verified_at = readTimestamp(data, "verified_at");
    const expires_at = readTimestamp(data, "expires_at");
    const verification = timestampOrder(verified_at);
    if (timestampOrder(expires_at) <= verification) {
      throw new Error("Expiration must follow the verification time.");
    }
    if (contact && verification <= timestampOrder(contact.verified_at)) {
      throw new Error("Record a newer actual verification time before saving changes to a contact.");
    }
    const write = contact ? changes(details, contact) : { ...details, region_id: field(data, "region_id") };
    return {
      method: contact ? "PATCH" : "POST",
      path: contact ? `/contacts/${encodeURIComponent(contact.id)}` : "/contacts",
      body: { ...write, verified_at, expires_at, reason: reason(data) },
    };
  }

  return (
    <CommandForm
      id="contact-editor"
      title={contact ? `Edit ${contact.name}` : "Add contact"}
      label={contact ? "Save contact" : "Create contact"}
      readCommand={readCommand}
      {...formProps}
    >
      <p className="field-hint">Use only contact channels approved for the public directory and record when you verified the source.</p>
      {contact ? (
        <p className="field-hint">
          Region <code>{contact.region_id}</code>
        </p>
      ) : (
        <RegionInput id="contact-region" required isAdmin={isAdmin} scopedRegions={scopedRegions} regionPage={regionPage} />
      )}
      <CategoryInput id="contact-category" category={contact?.category} required />
      <fieldset className="contact-capabilities">
        <legend>Capabilities</legend>
        {Object.entries(capabilities).map(([value, label]) => (
          <label key={value} className="inline-choice">
            <input type="checkbox" name={`capability-${value}`} defaultChecked={contact?.capabilities.includes(value as Capability)} />
            {label}
          </label>
        ))}
      </fieldset>
      <label htmlFor="contact-name">Contact name</label>
      <input id="contact-name" name="name" defaultValue={contact?.name} maxLength={120} />
      <label htmlFor="contact-organization">Organization name</label>
      <input id="contact-organization" name="organization_name" defaultValue={contact?.organization_name ?? ""} maxLength={120} />
      <label htmlFor="contact-phone">Phone (international)</label>
      <input id="contact-phone" name="phone" type="tel" defaultValue={contact?.phone ?? ""} maxLength={40} />
      <label htmlFor="contact-url">Website (HTTPS)</label>
      <input id="contact-url" name="url" type="url" defaultValue={contact?.url ?? ""} maxLength={2048} />
      <HoursInput id="contact-hours" hours={contact?.hours ?? []} />
      <label htmlFor="contact-verified-at">Verified at (UTC)</label>
      <input id="contact-verified-at" name="verified_at" placeholder="YYYY-MM-DDTHH:MM:SSZ" defaultValue={contact?.verified_at} maxLength={30} required />
      <label htmlFor="contact-expires-at">Expires at (UTC)</label>
      <input id="contact-expires-at" name="expires_at" placeholder="YYYY-MM-DDTHH:MM:SSZ" defaultValue={contact?.expires_at} maxLength={30} required />
      <ReasonInput id="contact-reason" />
    </CommandForm>
  );
}

function RemoveContact({ contact, ...formProps }: CoverageSession & CommandCallbacks & { contact: Contact }) {
  function readCommand(data: FormData): Command {
    if (!data.has("confirm")) {
      throw new Error("Confirm removal of this contact.");
    }
    return {
      method: "DELETE",
      path: `/contacts/${encodeURIComponent(contact.id)}`,
      body: { confirm: true, reason: reason(data) },
    };
  }

  return (
    <CommandForm id="contact-remove" title={`Remove ${contact.name}`} label="Confirm removal" freshProof readCommand={readCommand} {...formProps}>
      <label className="inline-choice">
        <input type="checkbox" name="confirm" required />
        Confirm removal of this contact from the regional directory
      </label>
      <ReasonInput id="contact-remove-reason" />
    </CommandForm>
  );
}
