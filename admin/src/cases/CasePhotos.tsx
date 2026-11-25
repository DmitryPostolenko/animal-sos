import { type FormEvent, useEffect, useRef, useState } from "react";
import { field, ReasonInput, reason, uuidPattern } from "../regional/CoverageFields";
import type { CoverageSession } from "../regional/staffCoverage";
import { StaffRequestError, staffErrorMessage, staffRequest } from "../staffApi";

export type StaffCasePhoto = { id: string; processing_state: string; moderation_state: string; sensitivity: string };
type VisiblePhoto = { url: string; expiresAt: number };
type PhotoReviewTarget = { photos: StaffCasePhoto[]; photoId?: never } | { photos?: never; photoId: string };

export function StaffCasePhotos({ photos, photoId, csrf, onSessionExpired }: CoverageSession & PhotoReviewTarget) {
  const [selected, setSelected] = useState<string | null>(null);
  const [photo, setPhoto] = useState<VisiblePhoto | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  const codeInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    function clearOnBackground() {
      if (!document.hidden) return;
      request.current?.abort();
      request.current = null;
      setSelected(null);
      setPhoto(null);
      setBusy(false);
      setError("");
    }
    document.addEventListener("visibilitychange", clearOnBackground);
    return () => {
      document.removeEventListener("visibilitychange", clearOnBackground);
      request.current?.abort();
    };
  }, []);

  useEffect(() => {
    if (!photo) return;
    const timeout = window.setTimeout(() => setPhoto(null), Math.max(0, photo.expiresAt - Date.now()));
    return () => {
      window.clearTimeout(timeout);
      URL.revokeObjectURL(photo.url);
    };
  }, [photo]);

  function close() {
    request.current?.abort();
    request.current = null;
    setBusy(false);
    setError("");
    setSelected(null);
    setPhoto(null);
  }

  async function open(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selected || request.current || !new RegExp(`^${uuidPattern}$`).test(selected)) return;
    const form = new FormData(event.currentTarget);
    const code = field(form, "code");
    if (codeInput.current) codeInput.current.value = "";
    const controller = new AbortController();
    request.current = controller;
    setBusy(true);
    setError("");
    try {
      const description = reason(form);
      const path = `/media/${selected}`;
      await staffRequest("/auth/step-up", { method: "POST", csrf, body: { code }, signal: controller.signal });
      const grantReply = await staffRequest(`${path}/access`, {
        method: "POST",
        csrf,
        body: { rendition: "processed", reason: description },
        signal: controller.signal,
      });
      const grant: { media_id: string; stream_grant: string; expires_at: string; content_type: string } = await grantReply.json();
      const expiresAt = Date.parse(grant.expires_at);
      if (
        grant.media_id !== selected ||
        !/^[A-Za-z0-9_-]{43}$/.test(grant.stream_grant) ||
        grant.content_type !== "image/jpeg" ||
        !Number.isFinite(expiresAt) ||
        expiresAt <= Date.now() ||
        expiresAt - Date.now() > 60000
      )
        throw new Error("Invalid media grant");
      const content = await staffRequest(`${path}/stream`, { mediaGrant: grant.stream_grant, signal: controller.signal });
      const blob = await content.blob();
      if (blob.type !== "image/jpeg" || blob.size === 0 || blob.size > 2 * 1024 * 1024) throw new Error("Invalid media response");
      if (!controller.signal.aborted && expiresAt > Date.now()) {
        setPhoto({ url: URL.createObjectURL(blob), expiresAt });
      }
    } catch (failure) {
      if (controller.signal.aborted) return;
      if (failure instanceof StaffRequestError && failure.status === 401 && failure.code !== "STAFF_MFA_INVALID") {
        close();
        onSessionExpired();
      } else {
        setError(staffErrorMessage(failure));
      }
    } finally {
      if (request.current === controller) {
        request.current = null;
        setBusy(false);
      }
    }
  }

  if (!photoId && !photos?.length) return null;
  return (
    <section aria-label={photoId ? "Photo review" : "Case photos"}>
      <h4>{photoId ? "Photo review" : "Case photos"}</h4>
      {!selected && photoId && (
        <button type="button" className="secondary" onClick={() => setSelected(photoId)}>
          Review processed photo
        </button>
      )}
      {!selected && photos && (
        <ul>
          {photos.map((item) => (
            <li key={item.id}>
              {item.id} · {item.processing_state}
              {item.processing_state === "ready" && (
                <button type="button" className="secondary" onClick={() => setSelected(item.id)}>
                  Review processed photo
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {selected && !photo && (
        <form className="coverage-editor" onSubmit={open}>
          <p>Case photos may contain disturbing material.</p>
          <fieldset disabled={busy}>
            <ReasonInput id="staff-photo-reason" />
            <label htmlFor="staff-photo-code">Fresh authenticator code</label>
            <input
              id="staff-photo-code"
              name="code"
              ref={codeInput}
              inputMode="numeric"
              pattern="[0-9]{6}"
              maxLength={6}
              autoComplete="one-time-code"
              required
            />
            <button type="submit">Open private photo</button>
          </fieldset>
          {busy && <p role="status">Opening photo…</p>}
          {error && <p role="alert">{error}</p>}
        </form>
      )}
      {photo && <img src={photo.url} alt="Private case attachment" style={{ maxWidth: "100%", objectFit: "contain" }} />}
      {selected && (
        <button type="button" className="secondary" onClick={close}>
          Close photo review
        </button>
      )}
    </section>
  );
}
