# ADR-010: GitHub Releasesを正本、Homebrew Formulaを導線にする

**Status:** Accepted

## Decision

Release archiveを配布の正本とし、macOS/Linux向けにHomebrew Formulaを追加する。Cask、npm、PyPIはv1で使わない。

## Consequences

- 言語runtimeへの依存がない。
- WindowsはRelease archiveを使う。

