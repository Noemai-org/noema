# deploy/compose/postgres

Date: 2026-12-06 · Status: built; database bootstrap and tenant scripts with shell tests

## What this is for

These scripts set up the Postgres roles and tenants. `init.sh` runs once on an empty data volume: it creates the database owned by the migration role, every group role and login, and pgsodium. `create-tenants.sh` and `provision-tenants.sh` add tenant rows and the tenant-to-login mapping after migrations. `assert_roles.sql` checks the result. The migrator's password is held by as few places as possible.

## Tasks and requirements

- PLT-04 – Docker Compose with the six networks of PERD §65.1 and the profiles dev, ci, bench and demo – Done (tasks.csv)
- PLT-06 – Postgres migrations; tenant_id on every row; per-power roles – Done (tasks.csv)
- SEC-08 – Tenant isolation – In progress, blocked true
- EXE-08 – W4 receipt verification with pgsodium – In progress, blocked true
- ENV-04 – tasks.csv title is 'Normalised adapter payloads'; `status/ENV-04.md` also records this folder's bench wiring (Compose and credentials side) under that ID – In review, blocked true (tasks.csv)
- PERD REQs: REQ-SEC-004, REQ-DATA-001; SoT: INV-29; rulings A353, A4, A536; W1 D14, D14a; DEC-2026-11-01 D10, D10a

## What is done

- `init.sh`, `create-tenants.sh`, `provision-tenants.sh`, `assert_roles.sql`; tests `test_init.sh`, `test_init_publisher.sh`, `test_provision_env.sh` (run by `compose-scripts.yml` on PostgreSQL 17.11 with pgsodium).

## What is not done

- The default stack does not sequence migrate, create-tenants and provision-tenants (the bench stack does); see the compose README.

## Blockers and constraints

- `create-tenants.sh` must run as the superuser and refuses any other role; `provision-tenants.sh` must run as the migration login, never `noema_core`.
- The core's login owns nothing and creates nothing; the Temporal role is never used by Noema code (INV-30).
- `deploy/` is a Tier 1 path (AGENTS.md section 11) and `/deploy/compose/` has a line in `.github/CODEOWNERS` (both founders), so a change needs SR, a founder approval and green CI.

## What it needs

- The pgsodium image from `deploy/spike/pgsodium`; secrets from `secrets_local.sh`; migrations from `services/core/migrations`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| deploy/compose | parent | [deploy/compose](..) |
| spike/pgsodium | image these scripts run on | [deploy/spike/pgsodium](../../spike/pgsodium) |
| services/core/migrations | schema the scripts act after | [services/core/migrations](../../../services/core/migrations) |
| trust-dsn | files that point at these logins | [deploy/compose/trust-dsn](../trust-dsn) |
| compose-scripts workflow | CI | [.github/workflows/compose-scripts.yml](../../../.github/workflows/compose-scripts.yml) |

## How to run its tests

In CI: `sh deploy/compose/postgres/test_init.sh`, `sh deploy/compose/postgres/test_provision_env.sh`, `sh deploy/compose/postgres/test_init_publisher.sh` inside a container built from `deploy/spike/pgsodium` (see `.github/workflows/compose-scripts.yml`). They need a Postgres server.

## Sources and gaps

- Read: headers of the three scripts and `assert_roles.sql`, `compose-scripts.yml`.
- No test was run.
