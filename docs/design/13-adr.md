# 設計判断記録（ADR）

## ADR-001: Goを採用する

**Status:** Accepted

### Context

CLI、SQLite、ローカルHTTP、単一バイナリ、複数OS配布が中心であり、低レベルメモリ制御は主要要件ではない。

### Decision

Goを採用する。

### Consequences

- buildとcross compileが単純になる。
- CLI、HTTP、embedを標準機能中心で構成できる。
- Rustの所有権・ゼロコスト抽象化による利点は利用しない。

---

## ADR-002: CGO不要のSQLite driverを使う

**Status:** Accepted

### Decision

SQLiteをpure Go driver経由で利用し、`CGO_ENABLED=0` の単一バイナリを作る。

### Consequences

- C toolchainなしでtarget別buildが可能。
- driver固有の性能・互換性をintegration testで確認する必要がある。

---

## ADR-003: 現在状態とイベントログを分離する

**Status:** Accepted

### Decision

現在値はprojection table、履歴はappend-only event tableへ保存し、同一transactionで更新する。

### Consequences

- Kanban/Listは現在表を高速に読める。
- Timeline/分析はeventを読める。
- 完全なEvent Sourcingではないため、eventだけからの復元は保証しない。

---

## ADR-004: lifecycleを4状態へ限定する

**Status:** Accepted

### Decision

`open / in_progress / done / cancelled` だけを保存する。

### Consequences

- 状態遷移が小さく、agentが誤解しにくい。
- `ready / blocked` はdependencyから導出する。

---

## ADR-005: priorityとlabelを持たない

**Status:** Accepted

### Context

用途は一つの依頼をagentが分解して実行する内部Backlogであり、一般的なissue trackerではない。

### Decision

priority、label、manual sortをv1へ含めない。

### Consequences

- schemaとCLIが小さくなる。
- 実行順序はdependencyと作成順で表現する。

---

## ADR-006: dependencyはDAGとして同一Epic内に限定する

**Status:** Accepted

### Decision

`A depends_on B` の一種類だけを保存し、same-Epic、自己参照禁止、循環禁止とする。

### Consequences

- `blocks` は逆引きで得られる。
- cross-Epic orchestrationは扱えない。

---

## ADR-007: SQLを採用しODataを採用しない

**Status:** Accepted

### Decision

`backlog query` はSQLiteの読み取り専用SQLを受け付ける。

### Consequences

- JSON payloadとjoinを直接扱える。
- OData parser/translatorが不要。
- read-only接続、timeout、row limitが必要。

---

## ADR-008: 自由コメントを独立イベントにする

**Status:** Accepted

### Decision

自由文を状態変更payloadへ混ぜず、`commented` eventとして保存する。

### Consequences

- commentだけを容易に抽出できる。
- status eventの構造を安定させられる。

---

## ADR-009: Web UIはv1で読み取り専用にする

**Status:** Accepted

### Decision

Kanban/Timeline/Listを提供するが、mutationはCLIだけにする。

### Consequences

- domain invariantを通る更新経路が一つになる。
- Web実装とセキュリティ境界が小さくなる。

---

## ADR-010: GitHub Releasesを正本、Homebrew Formulaを導線にする

**Status:** Accepted

### Decision

Release archiveを配布の正本とし、macOS/Linux向けにHomebrew Formulaを追加する。Cask、npm、PyPIはv1で使わない。

### Consequences

- 言語runtimeへの依存がない。
- WindowsはRelease archiveを使う。

---

## ADR-011: 初期版を未署名で配布する

**Status:** Accepted

### Decision

利用者が少ない初期段階ではコード署名を必須にせず、SHA-256 checksumを提供する。

### Consequences

- macOSで初回または更新時にGatekeeper操作が必要になる場合がある。
- 利用拡大時にDeveloper ID署名とnotarizationを追加する。

---

## ADR-012: Backlog IDはDBローカル整数とする

**Status:** Accepted

### Context

v1は一つのプロジェクトローカルDBで動き、DB mergeや分散同期を行わない。

### Decision

canonical IDをSQLite INTEGER PRIMARY KEYとし、表示時だけ `BL-` / `EP-` prefixを付ける。

### Consequences

- CLIとSQLが単純になる。
- DB間export/importでID collisionが起きうる。
- 将来syncが必要ならexternal UUID列を追加する。
