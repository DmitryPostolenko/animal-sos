ALTER TABLE public.case_private_details
    ADD COLUMN reporter_phone text CHECK (reporter_phone ~ '^\+[1-9][0-9]{1,14}$');

CREATE INDEX cases_reporter_updated ON public.cases (author_id, updated_at DESC, id DESC);
CREATE INDEX cases_public_updated ON public.cases (updated_at DESC, id DESC)
    WHERE visibility = 'listed' AND status IN ('open', 'accepted', 'in_progress');
CREATE INDEX case_locations_public_geometry_gist ON public.case_locations
    USING gist ((public_position::geometry)) WHERE public_position IS NOT NULL;
