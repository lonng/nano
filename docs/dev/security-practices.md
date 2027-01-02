# Security practices and evidence

This is a maintainer worksheet for the [OpenSSF Passing criteria](https://www.bestpractices.dev/en/criteria/0),
not a badge or an assertion that all criteria are met. Use the canonical
repository URL `https://github.com/nano-ecosystem/nano` when checking for an
existing entry. An authorized maintainer must review the evidence and make
the declarations. Never publish confidential reports as evidence.

## Public evidence

| Area | What to verify | Criterion identifiers |
| --- | --- | --- |
| Project and participation | [Overview](../../README.md), [contribution process](../../CONTRIBUTING.md), [issues](https://github.com/nano-ecosystem/nano/issues), [activity](https://github.com/nano-ecosystem/nano/commits/main/) | `description_good`, `interact`, `contribution`, `contribution_requirements`, `discussion`, `english`, `maintained` |
| License | [MIT license at the repository root](../../LICENSE) | `floss_license`, `floss_license_osi`, `license_location` |
| Interfaces | [Getting started](../get_started.md), [configuration](../configuration_reference.md), [protocol](../communication_protocol.md), [Go API](https://pkg.go.dev/github.com/nano-ecosystem/nano) | `documentation_basics`, `documentation_interface` |
| Public history | [Git repository](https://github.com/nano-ecosystem/nano), [pull requests and intermediate revisions](https://github.com/nano-ecosystem/nano/pulls?q=is%3Apr) | `repo_public`, `repo_track`, `repo_interim`, `repo_distributed` |
| Releases | Match [tags](https://github.com/nano-ecosystem/nano/tags) and [releases](https://github.com/nano-ecosystem/nano/releases) to the [changelog](../../CHANGELOG.md); check disclosed fixes against [advisories](https://github.com/nano-ecosystem/nano/security/advisories). | `version_unique`, `version_semver`, `version_tags`, `release_notes`, `release_notes_vulns` |
| Reports | [Issue forms](https://github.com/nano-ecosystem/nano/issues/new/choose), [searchable archive](https://github.com/nano-ecosystem/nano/issues?q=is%3Aissue), [security policy and private reporting](../../SECURITY.md) | `report_process`, `report_tracker`, `report_archive`, `vulnerability_report_process`, `vulnerability_report_private` |
| Builds and warnings | [Makefile](../../Makefile), [local gates](workflow.md#local-verification-matrix), [Go CI](../../.github/workflows/go.yml). Check actual runs for warning handling; do not claim every optional warning is enabled. | `build`, `build_common_tools`, `build_floss_tools`, `warnings`, `warnings_fixed`, `warnings_strict` |
| Testing | [Test policy](../../CONTRIBUTING.md#pull-request-workflow), [coverage method](workflow.md#required-aggregate-coverage), [E2E](../../tests/e2e/README.md), [example regression](https://github.com/nano-ecosystem/nano/pull/345). Review recent changes too. Statement coverage is not branch coverage. | `test`, `test_invocation`, `test_most`, `test_continuous_integration`, `test_policy`, `tests_are_added`, `tests_documented_added` |
| Analysis | Inspect [Actions runs](https://github.com/nano-ecosystem/nano/actions) for CodeQL, vet, lint and race tests on the candidate. Review [fuzzing](workflow.md) and any native dependencies separately. | `static_analysis`, `static_analysis_common_vulnerabilities`, `static_analysis_often`, `dynamic_analysis`, `dynamic_analysis_unsafe`, `dynamic_analysis_enable_assertions` |
| Distribution | Check HTTPS for [nanogg.dev](https://nanogg.dev), GitHub and downloads. Follow the [verification instructions](../cli.md#prebuilt-binaries) for releases that include provenance. Older checksums alone are not signatures. | `sites_https`, `delivery_mitm`, `delivery_unsigned` |

## Evidence requiring maintainer review

- Sample **all** applicable [issues](https://github.com/nano-ecosystem/nano/issues?q=is%3Aissue)
  in the specified 2–12 month window. Record denominators and response
  counts for `report_responses` and `enhancement_responses`. Separately check
  the last six months of private acknowledgments for
  `vulnerability_report_response`. A response target is not a response record.
- Have a primary developer establish `know_secure_design` and
  `know_common_errors` from their actual experience. Do not infer individual
  qualifications from a CI run or a contributor's username.
- Review [transport defaults](../transports_and_security.md), Go's TLS
  implementation, key generation and the scope of application-managed
  authentication for `crypto_published`, `crypto_call`, `crypto_floss`,
  `crypto_keylength`, `crypto_working`, `crypto_weaknesses`, `crypto_pfs`,
  `crypto_password_storage` and `crypto_random`. Distinguish optional TLS
  from plaintext. Do not assume a deployment or a third-party extension
  has the same defaults as Nano.
- Reconcile public and private remediation history, severity, fix dates and
  credential incident handling for `vulnerabilities_fixed_60_days`,
  `vulnerabilities_critical_fixed`, `no_leaked_credentials`,
  `static_analysis_fixed` and `dynamic_analysis_fixed`. A clean dependency
  report on one revision cannot substantiate those claims.

Keep dates, commit IDs and links with the assessment. Where a criterion
allows an exception, explain why it applies; otherwise leave unknown items
unanswered until verified. Revisit the worksheet when criteria change.
