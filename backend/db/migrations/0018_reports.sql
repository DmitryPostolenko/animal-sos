CREATE TABLE public.reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_id uuid NOT NULL REFERENCES public.identity_accounts(id),
    region_id uuid NOT NULL REFERENCES public.service_regions(id),
    case_id uuid REFERENCES public.cases(id) ON DELETE SET NULL,
    target_type text NOT NULL CHECK (target_type IN ('case','media','message','user')),
    target_id uuid NOT NULL,
    category text NOT NULL CHECK (category IN (
        'shock_content','unrelated_content','violence_or_threats','personal_data','spam_or_fraud','incorrect_information','other'
    )),
    explanation text CHECK (char_length(explanation) BETWEEN 1 AND 1000),
    status text NOT NULL DEFAULT 'pending_review' CHECK (status IN ('pending_review','resolved','dismissed')),
    current_decision_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((status = 'pending_review') = (current_decision_id IS NULL)),
    UNIQUE (id, reporter_id)
);
CREATE INDEX reports_scope_queue ON public.reports(region_id, id);
CREATE INDEX reports_case ON public.reports(case_id);
CREATE INDEX reports_reporter_time ON public.reports(reporter_id, created_at DESC);

CREATE TABLE public.report_decisions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id uuid NOT NULL REFERENCES public.reports(id) ON DELETE CASCADE,
    action text NOT NULL CHECK (action IN ('uphold','dismiss')),
    actor_id uuid NOT NULL REFERENCES public.identity_accounts(id),
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    decided_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(report_id, id)
);
ALTER TABLE public.reports ADD FOREIGN KEY (id, current_decision_id)
    REFERENCES public.report_decisions(report_id, id);

CREATE TABLE public.report_appeals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id uuid NOT NULL REFERENCES public.reports(id) ON DELETE CASCADE,
    decision_id uuid NOT NULL UNIQUE,
    explanation text NOT NULL CHECK (char_length(explanation) BETWEEN 1 AND 1000),
    status text NOT NULL DEFAULT 'pending_review' CHECK (status IN ('pending_review','resolved','dismissed')),
    action text CHECK (action IN ('affirm','reopen_review')),
    actor_id uuid REFERENCES public.identity_accounts(id),
    reason text CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    decided_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (report_id, decision_id) REFERENCES public.report_decisions(report_id,id),
    CHECK ((status='pending_review' AND action IS NULL AND actor_id IS NULL AND reason IS NULL AND decided_at IS NULL)
        OR (status<>'pending_review' AND action IS NOT NULL AND actor_id IS NOT NULL AND reason IS NOT NULL
            AND decided_at IS NOT NULL AND (action='affirm')=(status='dismissed')))
);
CREATE INDEX report_appeals_latest ON public.report_appeals(report_id, created_at DESC, id DESC);

CREATE TABLE public.report_requests (
    actor_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    operation text NOT NULL CHECK (operation IN ('submit','appeal')),
    key_digest bytea NOT NULL CHECK (octet_length(key_digest)=32),
    command_digest bytea NOT NULL CHECK (octet_length(command_digest)=32),
    result_id uuid NOT NULL,
    expires_at timestamptz NOT NULL DEFAULT (statement_timestamp()+interval '24 hours'),
    PRIMARY KEY(actor_id,operation,key_digest)
);
CREATE INDEX report_requests_expiry ON public.report_requests(expires_at);

-- The composite reference makes it impossible to address a report reply to another account.
CREATE TABLE public.moderation_notices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recipient_id uuid NOT NULL REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    report_id uuid,
    message_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    delivered_at timestamptz,
    FOREIGN KEY(report_id, recipient_id) REFERENCES public.reports(id, reporter_id) ON DELETE CASCADE,
    CHECK ((report_id IS NOT NULL AND message_key IN
                ('reports.received','reports.review_complete','reports.action_taken','reports.dismissed'))
        OR (report_id IS NULL AND message_key IN
                ('moderation.safety_warning','moderation.privacy_warning','moderation.conduct_warning')))
);
CREATE INDEX moderation_notices_pending ON public.moderation_notices(created_at, id) WHERE delivered_at IS NULL;
CREATE INDEX moderation_notices_report ON public.moderation_notices(report_id) WHERE report_id IS NOT NULL;
