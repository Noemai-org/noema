-- What the Record and the settings say of the bench tenants' capability modes (A2117; REQ-TRU-017, REQ-AUD-001; SYNTHETIC). Read-only, one JSON object on each line, for tools/ci/bench_modes.py. `make bench-modes-check` runs it.
SELECT line FROM (
  SELECT 1 AS part, t.tenant_id, 0::bigint AS seq, json_build_object('kind', 'tenant', 'tenant_id', t.tenant_id, 'class', coalesce(c.class, 'REAL'))::text AS line
    FROM public.tenant t LEFT JOIN public.tenant_class c USING (tenant_id)
  UNION ALL
  SELECT 2, e.tenant_id, e.seq, json_build_object('kind', 'event', 'tenant_id', e.tenant_id, 'actor', e.actor, 'written_by', e.written_by, 'payload', e.payload)::text
    FROM public.record_event e WHERE e.event_type = 'CONFIG_CHANGED' AND e.payload ->> 'config' IS DISTINCT FROM 'HANDOFF_SETTING'
  UNION ALL
  SELECT 3, m.tenant_id, m.config_version, json_build_object('kind', 'setting', 'tenant_id', m.tenant_id, 'capability_id', m.capability_id, 'config_version', m.config_version, 'read_enabled', m.read_enabled,
         'write_mode', m.write_mode, 'changed_by', m.changed_by)::text
    FROM public.capability_mode_config m
) lines ORDER BY part, tenant_id, seq, line;
