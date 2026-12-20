# Zelior

Zelior is a modular Go administration and OpenID Connect platform with a React frontend.
See [README](README.md) for setup and [development checks](docs/development.md) for verification.
Consult the relevant [requirements](_docs/需求文档.md), [architecture](_docs/架构设计.md),
[contracts](_docs/详细设计.md) or [open platform design](_docs/开放平台设计.md).
Check them against the implementation and tests. Flag conflicts that affect the task.

## Invariants

- Preserve public contracts unless the task changes them. Keep management requests
  same-origin and respect the separate protocol endpoint rules.
- Enforce operation permissions on the server. Read authorization and business
  data in one snapshot. For protected writes, lock policy before checking Casbin
  grants, then check versions and mutate in the same transaction.
- Commit success audits with business changes. Record failures after rollback.
  Preserve session invalidation, built-in menus and last-enabled-admin protections.
- For 0.x keep one numbered SQL baseline. On schema changes replace it with a
  higher number, preserving upgrades and testing the previous schema. From 1.0
  append migrations. Never change SQL under an applied number. Run integration
  tests only against a fresh, isolated database and dedicated Redis.

## Delivery

Follow nearby conventions and format changed Go files with gofmt.
Choose checks based on affected behavior. Report failures, skipped checks
and intentional contract changes. Agree on scope and rollback before
destructive operations, incompatible changes or external publication.
