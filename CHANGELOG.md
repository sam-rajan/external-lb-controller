# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
follows [Semantic Versioning](https://semver.org/). Until v1.0.0, minor releases
may include breaking changes.

## [Unreleased]

## [0.2.0] - 2027-01-01

### Added
- `service.beta.kubernetes.io/aws-load-balancer-additional-resource-tags`
  annotation: comma-separated `key=value` tags applied to the load balancer at
  creation and reconciled on update. The controller-owned `external-lb.io/service`
  tag cannot be overridden, and tags removed from the annotation are removed from
  the load balancer.

### Changed
- The `type` annotation (`nlb`/`alb`) is now immutable once set; the webhook
  rejects changing it, because AWS cannot convert a load balancer's type in place.
  **Breaking:** updates that previously changed `type` in place are now rejected —
  delete and recreate the Service instead.
- Updated dependencies: the AWS SDK group, Ginkgo, Gomega, the OpenTelemetry OTLP
  trace exporters, the Go toolchain (1.27), and `actions/setup-go`.

### Fixed
- Load balancer deletion no longer orphans target groups or the managed security
  group when the load balancer was already gone (for example after a controller
  restart mid-deletion); cleanup is now idempotent and keyed off the owner tag.
- Security group deletion no longer blocks the reconcile worker for minutes while
  the load balancer's network interfaces detach; it returns on `DependencyViolation`
  so the controller requeues with backoff instead of sleeping in-call.

## [0.1.0] - 2026-11-17

### Added
- Controller for `Service` objects with `loadBalancerClass: external-lb.io/lb`,
  provisioning AWS NLBs and ALBs (target groups, listeners, security groups,
  subnet discovery, TLS via ACM certificates).
- Validating admission webhook for Services using the class.
- `deploy/install.yaml`, a complete install manifest committed to the repository and
  checked in CI against `config/` (`make install-manifest`).
- `CLUSTER_NAME` environment variable on the manager, so the cluster name can be set with
  `kubectl set env`, and `docs/iam-policy.json` with the required IAM actions.
- cert-manager `Issuer` and `Certificate` in `config/certmanager` for the webhook serving
  certificate, with CA injection into the webhook configuration.
- `--cloud-provider`, `--cluster-name` and `--enable-http2` flags (HTTP/2 is off by default).
- `external-lb.io/skip-lb-cleanup` escape hatch for Services whose cloud load
  balancer can never be deleted.
- Unit tests for the controller, webhook, provider selection and AWS logic.
- Release workflow publishing a multi-arch (amd64, arm64) image to GHCR, with a
  `latest` tag for stable releases, and a versioned `install.yaml` to GitHub
  Releases on `v*` tags.
- README, `docs/operations.md`, and community files.

[Unreleased]: https://github.com/sam-rajan/external-lb-controller/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/sam-rajan/external-lb-controller/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/sam-rajan/external-lb-controller/releases/tag/v0.1.0
