# Code signing policy

Official Windows builds of Swapr are Authenticode-signed through the free
[SignPath Foundation](https://signpath.org/) open-source program.

> Free code signing provided by [SignPath.io](https://signpath.io/), certificate
> by [SignPath Foundation](https://signpath.org/).

## Status

Swapr has applied to the SignPath Foundation open-source program. Until the
application is approved and signing is wired into the release workflow, the
release artifacts are **unsigned**; verify them with the published SHA-256
checksums and the GitHub build provenance attestation instead (see README.md).

## Scope

Only the Windows release artifact built by `.github/workflows/release.yml` from a
tagged commit of this repository is signed:

- `Swapr.exe`

Any other binary — local builds, forks, or the `ci.yml` build artifact — is not
signed and is not covered by this policy.

## Source and build requirements

- Signed artifacts are produced only by GitHub Actions, from the public
  `goldenarabesque/swapr` repository, on GitHub-hosted runners.
- The build compiles the tagged source with the Go standard library only; no
  third-party Go modules are used (`go.mod` has no `require` block).
- Every signed release is also published with SHA-256 checksums and a GitHub
  build provenance attestation (`actions/attest-build-provenance`).

## Team roles

| Role | Who | May |
| --- | --- | --- |
| Author | anyone | Open a pull request. |
| Reviewer / Approver | goldenarabesque (project owner) | Merge changes, create a release, and approve each SignPath signing request. |

## Privacy

Swapr collects no data and contains no telemetry. The full list of files it
reads or writes and of its network connections is in README.md, section
"Is it safe?".
