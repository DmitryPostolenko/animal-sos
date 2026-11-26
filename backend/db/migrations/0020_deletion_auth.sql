ALTER TABLE public.identity_challenges
    DROP CONSTRAINT identity_challenges_purpose_check,
    ADD CONSTRAINT identity_challenges_purpose_check
        CHECK (purpose IN ('mobile', 'staff', 'deletion_mobile', 'deletion_web')),
    ADD COLUMN deletion_account_id uuid REFERENCES public.identity_accounts(id) ON DELETE CASCADE,
    ADD CONSTRAINT identity_challenges_deletion_account_check CHECK (
        (purpose <> 'deletion_mobile' OR deletion_account_id IS NOT NULL)
        AND (purpose IN ('deletion_mobile', 'deletion_web') OR deletion_account_id IS NULL)
    );
