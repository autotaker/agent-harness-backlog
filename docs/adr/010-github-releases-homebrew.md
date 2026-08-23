# ADR-010: GitHubのリリースを正本、HomebrewのFormulaを導線にする

**状態:** 承認済み

## 判断

リリースアーカイブを配布の正本とし、macOS/Linux向けにHomebrewのFormulaを追加する。Cask、npm、PyPIは `v1` で使わない。

## 影響

- 言語の実行環境への依存がない。
- Windowsはリリースアーカイブを使う。
