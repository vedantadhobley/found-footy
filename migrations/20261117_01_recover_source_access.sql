-- schema-hash: 0d906fb975d8afcdf6aa0907f9a7293feacb8537d88730ecafb366adf65a61c0
-- Separate sticky admission from historical source failure for explicit audited recovery.
ALTER TABLE fixture_source_state
    DROP CONSTRAINT fixture_source_state_recovery_check;
ALTER TABLE fixture_source_state
    ADD CONSTRAINT fixture_source_state_recovery_check CHECK (
        last_failure IN ('', 'transport', 'http', 'rate_limited', 'access_denied',
            'protocol', 'sequence_gap', 'payload', 'document', 'idle_timeout',
            'catch_up_timeout', 'maintenance', 'canceled')
        AND (retry_not_before IS NULL OR (isfinite(retry_not_before) AND last_failure <> ''))
        AND (NOT access_refused OR (session_generation > 0 AND readiness = 'unavailable'))
        AND (last_failure <> 'access_denied' OR session_generation > 0)
    );

CREATE UNIQUE INDEX IF NOT EXISTS event_log_source_access_recovery_operation
    ON event_log ((payload->>'operation_id'))
    WHERE event_type='fixture.source_access_recovered';
