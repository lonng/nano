---
title: Nano CLI
description: "Cobra ベースの公式 nano CLI を使って、Unified やマルチノードの Nano プロジェクト生成、コンポーネントやクラスターノードの追加、ホットリロード付きローカル起動、/stats のリアルタイム診断を行います。"
group: start
order: 15
---

# Nano CLI（`nano`）

公式の **`nano`** コマンドラインツールは `github.com/nano-ecosystem/nano`（`cmd/nano`）に同梱されており、**[Cobra](https://github.com/spf13/cobra)**（`spf13/cobra`）をベースに構築されています。新規プロジェクトのスキャフォールド、コンポーネントやクラスターノード（`unified`、`seed`、`edge`、`domain`）の追加、`.proto` ファイルのコンパイル、ホットリロード付きのローカルマルチノードトポロジー実行、稼働中の `/healthz`・`/readyz`・`/stats` エンドポイントの診断、さらにシェル補完スクリプトの生成まで効率化します。

## インストール

### `go install` を使用（推奨）

Go 1.26 以降が必要です：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### ビルド済みバイナリ

タグ付きリリース（`v0.11.0` 以降）ごとに、`darwin`・`linux`・`windows`（`amd64` および `arm64`）向けのビルド済みアーカイブと SHA-256 の `checksums.txt` が [GitHub Releases](https://github.com/nano-ecosystem/nano/releases) で公開されています。

`provenance.sigstore.json` があるリリースでは、ダウンロードしたアーカイブを**展開前に**検証します。タグとプラットフォームは実際の値に置き換え、検証が失敗したらインストールを中止してください。0.11 と 0.12 のチェックサムは整合性のみを確認するもので、ビルド元は証明できません。

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### ソースからビルド

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # ./bin/nano をビルド
make cli-install  # $GOBIN / $GOPATH/bin にインストール
```

## 生成したプロジェクトを検証する

Go 1.26 以上と CLI をインストールし、新しいディレクトリで次のコマンドを実行します。入室処理を変更する際は [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md) を自分で読むか、AI アシスタントに渡してください。`TestRoomJoinAndMessage` にアサーションを追加し、テストを再実行します。[ガイド一覧](https://nanogg.dev/llms.txt) は開発用です。Nano はモデルのホスティングやゲーム AI を提供しません。

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## クイックワークフロー

```bash
# 1. ローカルの Go、protoc、Docker ツールを確認
nano doctor

# 2. マルチノードクラスタープロジェクトをスキャフォールド（Seed + Edge + Room Domain）
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. 新しいコンポーネントを生成し、Domain または Edge ノードを追加
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. レディネス待機とホットリロード付きでローカルトポロジー全体を起動
nano dev

# 5. 別ターミナルからリアルタイムのヘルス、ロール、セッション数、キュー深度を確認
nano stats --watch 2s
```

> [!TIP]
> Cobra（`spf13/cobra`）ベースの `nano` は、POSIX 形式の短縮フラグ（`-t`、`-m`、`-r`、`-f`、`-w`）、位置引数の前後を問わない柔軟なフラグ配置（例: `nano init mygame -t cluster -m github.com/acme/mygame`）、サブコマンドごとの `--help`、そして `nano completion bash|zsh|fish|powershell` によるシェル補完をサポートします。

## コマンドリファレンス

| コマンド | 用途 |
| --- | --- |
| `nano init [flags] <dir>` | 組み込みまたはカスタムテンプレートから新しい Nano プロジェクトをスキャフォールド |
| `nano template list` / `export` | 埋め込みテンプレートの一覧表示、またはローカルカスタマイズ用のエクスポート |
| `nano add component [flags] <Name>` | Nano コンポーネントを生成（`component.Base` + 3 引数ハンドラー + `nanotest` ユニットテスト） |
| `nano add node [flags] <name>` | `seed`・`edge`・`domain` エントリポイントを追加し `nano.yaml` を更新 |
| `nano dev [flags]` | `/readyz` 待機とホットリロード付きで `nano.yaml` トポロジーをローカルビルド・起動 |
| `nano stats [flags] [addr...]` | `nano.yaml` の各ノードまたは指定アドレスの `/healthz`・`/readyz`・`/stats` をポーリング |
| `nano proto [flags]` | `protoc` で `.proto` 定義をコンパイル（`protoc-gen-go` + 任意で `protoc-gen-go-grpc`） |
| `nano doctor [--json]` | Go バージョン、`protoc` プラグイン、Docker Compose、`nano.yaml` の妥当性を検証 |
| `nano version [--json]` | CLI バージョン、Go ランタイム、プラットフォーム、コミット、ビルド時刻を表示 |
| `nano completion <shell>` | `bash`・`zsh`・`fish`・`powershell` 用のシェル補完スクリプトを生成 |

---

## プロジェクトのスキャフォールド（`nano init` と `nano template`）

Nano には CI 検証済みの 3 つの埋め込みテンプレートが同梱されています：

| テンプレート | モード | 生成される内容 |
| --- | --- | --- |
| `unified`（デフォルト） | `unified` | 単一プロセスの **Unified** Hybrid TCP + WebSocket ノード（`nano.WithCodec`、`component.SessionCloser`、ロギングミドルウェア、統一エラーハンドラー、`/healthz`/`/readyz`/`/stats`、`nano.yaml`、`AGENTS.md`、`nanotest` ベースのユニットテスト付き） |
| `cluster` | `cluster` | マルチノードの **Seed + Edge + Room Domain** トポロジー（一意な Edge `node_id`、自動ダーティセッション同期、`component.SessionCloser`、`nano.yaml`、`Dockerfile`、`docker-compose.yml`、`nanotest` ベースのユニットテスト付き） |
| `ws-chat` | `unified` | ブラウザ用デバッグクライアントと `nanotest` テストを備えた最小構成の WebSocket チャット Unified ノード（`nano.WithComponent` + `codec.JSON()`） |

### 主なフラグ

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`: 組み込みテンプレート（`unified`、`cluster`、`ws-chat`）。
- `--module <path>`: `go.mod` および `nano.yaml` に書き込む Go モジュールパス（デフォルトはディレクトリ名）。
- `--serializer <json|protobuf>`: `nano.WithCodec(codec.JSON())` または `nano.WithCodec(codec.Protobuf())` として配線されるデフォルトのペイロードコーデック（スキャフォールドされたプロジェクトのデフォルトは `json`）。
- `--no-ai`: プロジェクトレベルの `AGENTS.md` 生成をスキップします。
- `--template-dir <path>`: 組み込みテンプレートの代わりに、ローカルのカスタムテンプレートディレクトリからレンダリングします。
- `--force`: 空でないディレクトリへのスキャフォールドを許可します。

### テンプレートのカスタマイズ

任意の組み込みテンプレートをエクスポートして、スタジオやチーム向けにカスタマイズできます：

```bash
nano template list
nano template export cluster ./my-studio-template
# ./my-studio-template 内のファイルを編集してからスキャフォールド:
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## 宣言的トポロジーマニフェスト（`nano.yaml`）

`nano init` で作成されたすべてのプロジェクトには、実行可能なノード、ロール、依存関係、ポート、Snowflake の Edge ID を記述した `nano.yaml` ファイルが含まれます：

```yaml
name: mygame
module: github.com/acme/mygame
mode: cluster
serializer: json

nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:24560
    health_addr: 127.0.0.1:28080
  - name: room-1
    role: domain
    cmd: ./cmd/room
    depends_on: [seed]
    service_addr: 127.0.0.1:24562
    health_addr: 127.0.0.1:28082
  - name: edge-1
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed, room-1]
    node_id: 1
    service_addr: 127.0.0.1:24561
    client_addr: 127.0.0.1:24590
    health_addr: 127.0.0.1:28081
```

`nano` はトポロジーの起動や変更の前に `nano.yaml` を自動的に検証します：
- 重複するノード名、重複する Edge の `node_id`、競合するリッスンアドレス（`service_addr`、`client_addr`、`health_addr`）を拒否します。
- `depends_on` 内の循環依存や未定義ノードへの参照を検出します。
- 決定論的なトポロジカル起動順（`seed` → `domain` → `edge`）およびグレースフルシャットダウン順（`edge`/`unified` → `domain` → `seed`）を算出します。

---

## コンポーネント・ノード・Protobuf の生成

### `nano add component`

`component.Base` を埋め込み正規の 3 引数ハンドラーを備えた登録可能なコンポーネントと、`nanotest`（`nanotest.NewSession` および `nanotest.NewRequestContext`）を使ったユニットテストをまとめて生成します：

```bash
nano add component MatchMaker
# 生成されるファイル:
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

オプションフラグ：`--dir <path>`（デフォルト `internal/service`）、`--pkg <name>`、`--force`。

### `nano add node`

`cmd/<name>/main.go`（`nano.WithCodec`、`nano.WithRegistry`、Edge 向けの `nano.WithNodeID` を配線済み）を生成し、競合しないポート、適切な `depends_on`、Edge ノード向けに自動インクリメントされた Snowflake `node_id` を付与して `nano.yaml` へノードを追記します：

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

有効なロールは `seed`、`edge`、`domain`（デフォルトは `domain`）です。

### `nano proto`

`--dir`（デフォルト `proto`）配下の `.proto` ファイルを検出し、`protoc` でコンパイルします：

```bash
nano proto --dir proto --out . --grpc
```

`protoc`、`protoc-gen-go`、または `protoc-gen-go-grpc` が `PATH` 上に見つからない場合は、まず `nano doctor` を実行してください。

---

## ローカルマルチノードオーケストレーション（`nano dev`）

`nano dev` は、`nano.yaml` に定義されたすべてのノードをトポロジカル順にコンパイルして起動します：

```bash
nano dev
```

`nano dev` が自動で行う処理：
1. 各ノードのバイナリを `.nano/bin/<node-name>` にビルドします。
2. `depends_on` 順に各ノードを起動し、環境変数（`NANO_NODE_NAME`、`NANO_NODE_ROLE`、`NANO_LABEL`、`NANO_SERVICE_ADDR`、`NANO_CLIENT_ADDR`、`NANO_HEALTH_ADDR`、`NANO_SEED_ADDR`、`NANO_NODE_ID`、さらに `nano.yaml` の明示的な `env:` 上書き設定）を注入します。
3. 各ノードの `http://<health_addr>/readyz` エンドポイントが HTTP `200` を返すまでポーリングしてから、依存ノードを起動します。
4. すべての stdout/stderr ストリームを色分けされた `[node-name]` プレフィックス付きで多重化出力します（`--no-color` または `NO_COLOR=1` で色付け無効化）。
5. `.go`、`go.mod`、`go.sum`、`nano.yaml` の変更を監視し、連続保存をデバウンスしたうえで再ビルド・クリーン再起動を行います（一時的なコンパイルエラーが発生してもウォッチャーは動作し続けます）。
6. `Ctrl+C`（`SIGINT`/`SIGTERM`）を受け取ると、グレースフルな順序（`edge`/`unified` → `domain` → `seed`）でノードをドレイン・停止します。

便利なフラグ：
- `--no-watch`: ファイル監視とホットリロードを無効化します。
- `--only seed,edge-1`: `nano.yaml` 内の指定した一部のノードのみ起動します。省略するとすべてのノードが起動します。空のリスト（例：`--only ", ,"`）を明示すると、ビルド前にエラーとなり、ノードは起動しません。
- `--poll 500ms`: ファイルウォッチャーのポーリング間隔を調整します。
- `--ready-timeout 30s`: 各ノードの `/readyz` レディネス待機タイムアウトを調整します。
- `--docker`: トポロジー実行を `docker compose up --build` に委譲します。

### `nano dev --mtls` (v0.13+)

Linux または macOS で v0.13 のクラスタテンプレートと対応ランタイムを使用します。旧プロジェクトは先にエントリポイントと除外ファイルを更新します。Seed は 1 台で、ループバックのみ使用できます。`--docker`、`--only`、追加引数、`NANO_*` の上書きは使用できません。

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

CLI は `.nano/mtls/` にプロジェクト CA（30 日）と個別の鍵（証明書は 24 時間）を保存します。期限まで 1 時間以内の再起動で更新し、`nano add node` 後の再起動で新規発行します。CA を交換するには全ノードを停止し `nano dev --mtls --mtls-reset` を実行します。古い鍵は上書きしません。`.nano/` を Git と Docker から除外し、配布やシステムへの CA 登録を避けてください。同一ユーザーのプロセス間は隔離されません。

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

---

## ライブトポロジー診断（`nano stats`）

`nano.yaml` 内のすべてのノード（または明示指定したアドレス）に対して `/healthz`・`/readyz`・`/stats` を並行クエリします：

```bash
# nano.yaml からすべての health_addr エンドポイントを自動検出
nano stats

# 2 秒ごとに継続ポーリング
nano stats --watch 2s

# 構造化 JSON（--watch 併用時は NDJSON）を出力
nano stats --json
nano stats --watch 2s --json

# nano.yaml なしでリモートノードや任意のノードをクエリ（/stats からリアルタイムのロールを取得）
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

テーブル出力例：

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

ワンショットモード（`--watch` なし）では、対象となるすべてのノードが到達可能かつ正常（healthy）でレディ（ready）な場合にのみ終了コード `0` を返すため、デプロイや CI のスモークチェックに簡単に組み込めます。

## 次のステップ

- [はじめに](./get_started.md) で、コンポーネント、3 引数ハンドラー、セッション、グループの詳細を学びましょう。
- [設計パターン](./design_patterns.md) で、4 層スケジューリング、`scheduler.Async`/`Result`、`scheduler.Actor`、ロケーション透過な `Session.Call` を学びましょう。
- [分散クラスタリング](./clustering.md) で、シャーディング、`Session.Call`、自動ダーティ同期（`Session.SyncIfDirty` / `Session.Sync`）、プラガブルな `cluster.Discovery` の構成方法を確認しましょう。
- [オブザーバビリティと運用](./observability_and_operations.md) で、Kubernetes プローブやコンテナ化 E2E テストを確認しましょう。
