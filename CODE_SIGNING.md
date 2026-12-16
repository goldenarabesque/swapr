# Code signing policy

Swapr plans to sign its official Windows builds with Authenticode through the
free [SignPath Foundation](https://signpath.org/) open-source program. This
policy describes how signing will work once it is in place.

## Status

Swapr's first application to the SignPath Foundation program was declined
because the project was too new; it will apply again once it is better
established. Until signing is wired into the release workflow, the release
artifacts are **unsigned**: verify them with the published SHA-256 checksums
and the GitHub build provenance attestation instead (see README.md).

## Scope

Only the Windows release artifact built by `.github/workflows/release.yml` from a
tagged commit of this repository will be signed:

- `Swapr.exe`

Any other binary — local builds, forks, or the `ci.yml` build artifact — is not
signed and is not covered by this policy.

## Source and build requirements

- Signed artifacts are produced only by GitHub Actions, from the public
  `goldenarabesque/swapr` repository, on GitHub-hosted runners.
- The build compiles the tagged source with the Go standard library only; no
  third-party Go modules are used (`go.mod` has no `require` block).
- Every release is also published with SHA-256 checksums and a GitHub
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
