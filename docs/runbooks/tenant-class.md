# Runbook: Tenant class (REAL or SYNTHETIC)

Date: 2026-12-23 · Owner: IO (TRU-25, Architect ruling A1836) · Status: Interim until the ruling is committed (AGENTS §2.3)

## Purpose

Say what is true about a tenant's class, and what to do about a class that was set wrongly. It describes the code of `migrations/0083_tenant_class_and_control_plane_tier.sql` (TRU-22) and `deploy/compose/postgres/provision-tenants.sh`. It adds no rule.

## What is true

- A tenant is REAL or SYNTHETIC. GOVERNED on a REAL tenant needs the committed capability evidence record (the only route; there is no waiver); a SYNTHETIC tenant needs neither. A tenant with no row is REAL (the safer reading).
- The class is provisioning data. It is written once, by the migrating role, through `tenant_class_set(tenant, class)` (executable by that role only), which `provision-tenants.sh` calls from `NOEMA_TENANT_CLASSES` ("<tenant>=REAL|SYNTHETIC ..."). The caller is recorded in `set_by` (`session_user`), never a parameter.
- No application login, tenant login or operator holds a privilege on `tenant_class`. The control plane reads its own tenant's class through `capability_mode_tenant_class_t()`, which takes no tenant argument.
- A row is never updated, deleted or truncated: triggers on the table refuse it for every role, the migrating role included. A second `tenant_class_set` for the same tenant fails on the primary key. `provision-tenants.sh` stops with "the class of <tenant> is already set to another value" when the stored class differs from `NOEMA_TENANT_CLASSES`.

## A mistaken class

**A mistaken `tenant_class` cannot be corrected by an application login, a tenant login, the control plane's admin login or the operator route, and not by the migrating role through `tenant_class_set` or an `UPDATE` (both refused; `platform/db/tenant_class_test.go`). Correcting it needs a database SUPERUSER, and the correction is a Record-worthy operator act.**

- What the database enforces, and what it does not (observed, not assumed): the immutability is a trigger. The table's owner, which is the non-superuser migration login, can still disable that trigger with DDL; the database does not stop it. "Needs a SUPERUSER" is therefore the rule of this runbook (Architect ruling A1836), enforced by who holds that credential and by the Record, not by the database. Whether the database should also stop the owner is a question for the Founder and the Architect (raised in `status/TRU-22.md`, TRU-25 section).
- Check what is stored (the same read the script does, as the migrating role): `SELECT class FROM tenant_class WHERE tenant_id = '<tenant>';`. No row means REAL.
- No command, script or Record event type for the correction exists yet. Do not improvise one: a SUPERUSER who changes the row changes what the evidence rule applies to. The act must be named, approved and written to the Record by the operator who does it, and the capability settings of the tenant reviewed afterwards (a SYNTHETIC tenant wrongly marked REAL only has a stricter rule; a REAL tenant wrongly marked SYNTHETIC may hold GOVERNED without evidence, and must be reviewed first).
- The tooling for the correction and its Record event are a follow-up for the Founder and the Architect to decide; this page is to be updated when they exist.

## Verification

`SELECT class FROM tenant_class WHERE tenant_id = '<tenant>';` as the migrating role; the control plane's answer is the same value through `capability_mode_tenant_class_t()`.

## Source

Migration 0083 (number is a placeholder until merge, A1811); `services/core/orchestrator/portadapters/modesource/` (`SyntheticTenant`); `deploy/compose/postgres/provision-tenants.sh`; SoT v1.18 §39.
