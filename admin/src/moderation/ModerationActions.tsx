import { type ReactNode, useState } from "react";
import { StaffCasePhotos } from "../cases/CasePhotos";
import { CommandForm, field, ReasonInput, reason } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";

type ModerationAction = {
  label: string;
  path: string;
  effect: string;
  result: string;
  body: object;
  version?: number;
  freshProof?: boolean;
  sensitivityOptions?: string[];
};

type ActionProps = CoverageSession & {
  onSaved: (message: string) => void;
  onRefresh: () => void;
};

export function ModerationActions({
  actions,
  id,
  onSaved,
  onRefresh,
  children,
  ...session
}: ActionProps & { actions: ModerationAction[]; id: string; children?: ReactNode }) {
  const [selected, setSelected] = useState<ModerationAction | null>(null);
  if (!selected) {
    return (
      <>
        {children}
        {actions.length > 0 && (
          <div className="staff-actions">
            {actions.map((action) => (
              <button type="button" className="secondary" key={action.label} onClick={() => setSelected(action)}>
                {action.label}
              </button>
            ))}
          </div>
        )}
      </>
    );
  }
  return (
    <CommandForm
      id={id}
      title={selected.label}
      label={`Confirm: ${selected.label}`}
      freshProof={selected.freshProof ?? true}
      {...session}
      onSaved={() => {
        setSelected(null);
        onSaved(selected.result);
      }}
      onCancel={(needsRefresh) => {
        setSelected(null);
        if (needsRefresh) onRefresh();
      }}
      readCommand={(data) => ({
        method: "POST",
        path: selected.path,
        version: selected.version,
        body: {
          ...selected.body,
          ...(selected.sensitivityOptions ? { sensitivity: field(data, "sensitivity") } : {}),
          reason: reason(data),
        },
      })}
    >
      <p>{selected.effect}</p>
      {selected.sensitivityOptions && (
        <label>
          Sensitivity
          <select name="sensitivity" defaultValue="" required>
            <option value="" disabled>
              Select sensitivity
            </option>
            {selected.sensitivityOptions.map((value) => (
              <option key={value} value={value}>
                {value.replaceAll("_", " ")}
              </option>
            ))}
          </select>
        </label>
      )}
      <ReasonInput id={`${id}-reason`} />
    </CommandForm>
  );
}

export function PhotoModeration({ id, canReview, ...props }: ActionProps & { id: string; canReview: boolean }) {
  const path = `/media/${id}/decision`;
  return (
    <ModerationActions
      {...props}
      id="photo-moderation"
      actions={[
        {
          label: "Allow restricted photo access",
          path,
          effect: "Eligible viewers can open this photo under the selected sensitivity policy.",
          result: "Restricted photo access saved.",
          body: { moderation_state: "allowed_restricted" },
          sensitivityOptions: ["non_graphic", "sensitive", "extreme"],
        },
        {
          label: "Block photo",
          path,
          effect: "This photo will stop receiving new viewer grants.",
          result: "Photo blocked.",
          body: { moderation_state: "blocked" },
          sensitivityOptions: ["unknown", "non_graphic", "sensitive", "extreme", "prohibited"],
        },
      ]}
    >
      {canReview && <StaffCasePhotos photoId={id} csrf={props.csrf} onSessionExpired={props.onSessionExpired} />}
    </ModerationActions>
  );
}
