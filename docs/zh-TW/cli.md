---
title: Nano CLI
description: "使用基於 Cobra 的官方 nano CLI，快速建立 Unified 或多節點 Nano 專案骨架、產生元件與叢集節點、於本機編排熱重載拓撲並即時檢視 /stats。"
group: start
order: 15
---

# Nano CLI（`nano`）

官方 **`nano`** 命令列工具內建於 `github.com/nano-ecosystem/nano`（`cmd/nano`）中，基於 **[Cobra](https://github.com/spf13/cobra)**（`spf13/cobra`）打造。它能簡化建立新專案骨架、新增元件與叢集節點（`unified`、`seed`、`edge`、`domain`）、編譯 `.proto` 檔案、在本機以熱重載執行多節點拓撲、即時檢視 `/healthz`、`/readyz` 與 `/stats` 端點，以及產生 Shell 自動補全腳本的開發流程。

## 安裝

### 使用 `go install`（建議）

需要 Go 1.26 或更新版本：

```bash
go install github.com/nano-ecosystem/nano/cmd/nano@latest
nano version
```

### 預編譯執行檔

自 `v0.11.0` 起的每個標籤版本，皆會在 [GitHub Releases](https://github.com/nano-ecosystem/nano/releases) 上提供適用於 `darwin`、`linux` 與 `windows`（`amd64` 與 `arm64`）的預編譯壓縮檔與 SHA-256 `checksums.txt`。

若版本提供 `provenance.sigstore.json`，請在**解壓縮前**驗證下載的壓縮檔。請將範例標籤和平台替換為實際值；驗證失敗時請停止安裝。0.11 和 0.12 只有校驗和，僅能驗證完整性，無法證明建置來源。

```bash
tag=vX.Y.Z
gh attestation verify "nano_${tag}_linux_amd64.tar.gz" \
  -R nano-ecosystem/nano --bundle provenance.sigstore.json \
  --signer-workflow nano-ecosystem/nano/.github/workflows/release.yml \
  --source-ref "refs/tags/$tag"
```

### 從原始碼建置

```bash
git clone https://github.com/nano-ecosystem/nano.git
cd nano
make cli          # 建置 ./bin/nano
make cli-install  # 安裝至 $GOBIN / $GOPATH/bin
```

## 驗證產生的專案

安裝 Go 1.26 以上版本及 CLI 後，在新目錄執行以下指令。修改加入房間的處理函式時，可自行閱讀 [nano-app-dev](https://nanogg.dev/skills/nano-app-dev.md)，或交給 AI 助手參考。在 `TestRoomJoinAndMessage` 加入斷言後再跑一次測試。[指南索引](https://nanogg.dev/llms.txt) 供開發使用，Nano 不代管模型，也不實作遊戲 AI。

```bash
nano init arena --template unified -m example.com/arena
cd arena
go mod tidy
go test ./...
```

## 快速工作流程

```bash
# 1. 檢查本機 Go、protoc 與 Docker 工具環境
nano doctor

# 2. 建立多節點叢集專案骨架（Seed + Edge + Room Domain）
nano init --template cluster --module github.com/acme/mygame mygame
cd mygame
go mod tidy

# 3. 產生新元件並新增其他 Domain 或 Edge 節點
nano add component inventory
nano add node --role domain chat
nano add node --role edge edge-2

# 4. 在本機以就緒把關與熱重載執行完整拓撲
nano dev

# 5. 於另一個終端機即時檢視健康狀態、節點角色、Session 數與佇列深度
nano stats --watch 2s
```

> [!TIP]
> `nano` 基於 Cobra（`spf13/cobra`）打造，支援 POSIX 風格短旗標（`-t`、`-m`、`-r`、`-f`、`-w`）、旗標與位置參數任意順序擺放（例如 `nano init mygame -t cluster -m github.com/acme/mygame`）、各指令專屬的 `--help`，以及透過 `nano completion bash|zsh|fish|powershell` 產生 Shell 自動補全腳本。

## 指令參考

| 指令 | 用途 |
| --- | --- |
| `nano init [flags] <dir>` | 使用內建或自訂範本建立新的 Nano 專案骨架 |
| `nano template list` / `export` | 列出內嵌範本，或匯出範本以供本機客製化 |
| `nano add component [flags] <Name>` | 產生 Nano 元件（`component.Base` + 三參數處理函式 + `nanotest` 單元測試） |
| `nano add node [flags] <name>` | 新增 `seed`、`edge` 或 `domain` 進入點並更新 `nano.yaml` |
| `nano dev [flags]` | 在本機建置並執行 `nano.yaml` 拓撲，支援 `/readyz` 就緒把關與熱重載 |
| `nano stats [flags] [addr...]` | 輪詢 `nano.yaml` 所有節點或指定位址的 `/healthz`、`/readyz` 與 `/stats` |
| `nano proto [flags]` | 透過 `protoc` 編譯 `.proto` 定義（`protoc-gen-go` + 選用 `protoc-gen-go-grpc`） |
| `nano doctor [--json]` | 檢查 Go 版本、`protoc` 外掛、Docker Compose 與 `nano.yaml` 有效性 |
| `nano version [--json]` | 輸出 CLI 版本、Go 執行環境、平台、Commit 與建置時間戳記 |
| `nano completion <shell>` | 為 `bash`、`zsh`、`fish` 或 `powershell` 產生命令列自動補全腳本 |

---

## 建立專案骨架（`nano init` 與 `nano template`）

Nano 內建三套經 CI 驗證的內嵌範本：

| 範本 | 模式 | 包含內容 |
| --- | --- | --- |
| `unified`（預設） | `unified` | 單一行程 **Unified** 混合 TCP + WebSocket 節點，含 `nano.WithCodec`、`component.SessionCloser`、日誌中介軟體、統一錯誤處理器、`/healthz`/`/readyz`/`/stats`、`nano.yaml`、`AGENTS.md` 以及基於 `nanotest` 的單元測試 |
| `cluster` | `cluster` | 多節點 **Seed + Edge + Room Domain** 拓撲，含唯一 Edge `node_id`、自動髒 Session 同步、`component.SessionCloser`、`nano.yaml`、`Dockerfile`、`docker-compose.yml` 與基於 `nanotest` 的單元測試 |
| `ws-chat` | `unified` | 極簡 WebSocket 聊天 Unified 節點（`nano.WithComponent` + `codec.JSON()`），內建瀏覽器除錯用戶端與 `nanotest` 單元測試 |

### 常用旗標

```bash
nano init --template unified --module github.com/acme/chat ./chat
nano init --template cluster --serializer protobuf ./rpg-cluster
nano init --template ws-chat --no-ai ./quick-demo
```

- `--template <name>`：指定內建範本（`unified`、`cluster`、`ws-chat`）。
- `--module <path>`：寫入 `go.mod` 與 `nano.yaml` 的 Go module 路徑（預設為目錄名稱）。
- `--serializer <json|protobuf>`：透過 `nano.WithCodec(codec.JSON())` 或 `nano.WithCodec(codec.Protobuf())` 掛載的預設酬載編解碼器（範本專案預設為 `json`）。
- `--no-ai`：略過產生專案層級的 `AGENTS.md`。
- `--template-dir <path>`：改從本機自訂範本目錄渲染，而非使用內建範本。
- `--force`：允許在非空目錄中建立專案骨架。

### 自訂範本

可匯出任何內建範本，針對你的工作室或團隊需求進行客製化：

```bash
nano template list
nano template export cluster ./my-studio-template
# 編輯 ./my-studio-template 內的檔案後，即可以此範本建立專案：
nano init --template-dir ./my-studio-template --module github.com/acme/arena ./arena
```

---

## 宣告式拓撲清單（`nano.yaml`）

每個由 `nano init` 建立的專案都會包含一份 `nano.yaml` 檔案，用來描述可執行的節點、角色、相依關係、連線埠與 Snowflake Edge ID：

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

`nano` 在啟動或修改拓撲前會自動驗證 `nano.yaml`：
- 拒絕重複的節點名稱、重複的 Edge `node_id` 數值，以及互相衝突的監聽位址（`service_addr`、`client_addr`、`health_addr`）。
- 偵測 `depends_on` 中的循環相依或未知的節點參照。
- 計算確定性的拓撲啟動順序（`seed` -> `domain` -> `edge`）與優雅關閉順序（`edge`/`unified` -> `domain` -> `seed`）。

---

## 產生元件、節點與 Protobuf

### `nano add component`

產生可直接註冊的元件（嵌入 `component.Base` 與標準三參數處理函式）以及配套的 `nanotest` 單元測試（`nanotest.NewSession` 與 `nanotest.NewRequestContext`）：

```bash
nano add component MatchMaker
# 會建立：
#   internal/service/match_maker.go
#   internal/service/match_maker_test.go
```

選用旗標：`--dir <path>`（預設為 `internal/service`）、`--pkg <name>`、`--force`。

### `nano add node`

產生 `cmd/<name>/main.go`（已組裝 `nano.WithCodec`、`nano.WithRegistry`，並為 Edge 節點設定 `nano.WithNodeID`），並將節點附加至 `nano.yaml`，同時自動指派不衝突的連線埠、適當的 `depends_on`，以及為 Edge 節點自動遞增 Snowflake `node_id`：

```bash
nano add node --role domain chat
nano add node --role edge edge-2
```

支援的角色為 `seed`、`edge` 與 `domain`（預設為 `domain`）。

### `nano proto`

探索 `--dir`（預設為 `proto`）下的 `.proto` 檔案，並使用 `protoc` 進行編譯：

```bash
nano proto --dir proto --out . --grpc
```

如果 `PATH` 中缺少 `protoc`、`protoc-gen-go` 或 `protoc-gen-go-grpc`，請先執行 `nano doctor` 檢查環境。

---

## 本機多節點編排（`nano dev`）

`nano dev` 會依照拓撲順序編譯並啟動 `nano.yaml` 中的每個節點：

```bash
nano dev
```

`nano dev` 會自動完成以下工作：
1. 將每個節點的執行檔建置至 `.nano/bin/<node-name>`。
2. 依照 `depends_on` 順序啟動各節點，並注入環境變數（`NANO_NODE_NAME`、`NANO_NODE_ROLE`、`NANO_LABEL`、`NANO_SERVICE_ADDR`、`NANO_CLIENT_ADDR`、`NANO_HEALTH_ADDR`、`NANO_SEED_ADDR`、`NANO_NODE_ID`，以及 `nano.yaml` 中明確定義的 `env:` 覆寫設定）。
3. 持續輪詢每個節點的 `http://<health_addr>/readyz` 端點，待其回傳 HTTP `200` 後才啟動相依於它的下游節點。
4. 彙整所有節點的 stdout/stderr 輸出，並加上不同顏色的 `[node-name]` 前綴（可使用 `--no-color` 或 `NO_COLOR=1` 停用顏色）。
5. 監看 `.go`、`go.mod`、`go.sum` 與 `nano.yaml` 的變更，對快速連續存檔進行防抖（debounce）、重新建置並乾淨重啟整個拓撲（即使發生暫時性編譯錯誤，檔案監看器仍會保持運作）。
6. 收到 `Ctrl+C`（`SIGINT`/`SIGTERM`）時，依照優雅順序（`edge`/`unified` -> `domain` -> `seed`）排空並停止所有節點。

常用旗標：
- `--no-watch`：停用檔案監看與熱重載。
- `--only seed,edge-1`：只執行 `nano.yaml` 中的部分節點。省略此選項會啟動所有節點。明確指定空清單（例如 `--only ", ,"`）會在建置前回報錯誤，不會啟動任何節點。
- `--poll 500ms`：調整檔案監看器的輪詢間隔。
- `--ready-timeout 30s`：調整單一節點等待 `/readyz` 就緒的逾時時間。
- `--docker`：改將拓撲執行委派給 `docker compose up --build`。

### `nano dev --mtls` (v0.13+)

在 Linux 或 macOS 使用 v0.13 叢集範本與對應執行階段。舊專案請先遷移各入口與忽略檔案。僅支援單一 Seed 和迴路位址；不可搭配 `--docker`、`--only`、節點參數或 `NANO_*` 覆寫項目。

```bash
nano init arena --template cluster -m example.com/arena
cd arena
go mod tidy
nano dev --mtls
```

CLI 會重用 `.nano/mtls/` 下的專案 CA（30 天）與各節點獨立金鑰（憑證 24 小時）。到期前一小時內重新啟動會自動續簽；`nano add node` 後重啟會簽發新憑證。更換 CA 前請停止所有節點，再執行 `nano dev --mtls --mtls-reset`。舊金鑰目錄不會被覆寫。請讓 Git 和 Docker 忽略 `.nano/`；不要部署該目錄或將開發 CA 加入系統信任。同一帳戶下的程序並未相互隔離。

`-nano-mtls` → `NANO_CLUSTER_CA_FILE`, `NANO_CLUSTER_CERT_FILE`, `NANO_CLUSTER_KEY_FILE` · [gRPC mTLS](./transports_and_security.md)

---

## 即時拓撲診斷（`nano stats`）

同時並行查詢 `nano.yaml` 中每個節點（或明確指定位址）的 `/healthz`、`/readyz` 與 `/stats`：

```bash
# 自動探索 nano.yaml 中的所有 health_addr 端點
nano stats

# 每 2 秒持續輪詢一次
nano stats --watch 2s

# 輸出結構化 JSON（搭配 --watch 時輸出 NDJSON）
nano stats --json
nano stats --watch 2s --json

# 不依賴 nano.yaml，直接查詢遠端或臨時節點（即時角色從 /stats 讀取）
nano stats 127.0.0.1:28080 127.0.0.1:28081 127.0.0.1:28082
```

表格輸出範例：

```text
NODE    ROLE    ADDR             STATUS  CONNS  SESSIONS  QUEUE  MEMBERS  SERVICES
seed    seed    127.0.0.1:28080  ready   0      0         0      3        -
room-1  domain  127.0.0.1:28082  ready   2      42        0      3        room
edge-1  edge    127.0.0.1:28081  ready   42     42        0      3        -
```

在單次查詢模式（未指定 `--watch`）下，只有當所有目標節點皆可連線、健康且就緒時，`nano stats` 才會以結束碼 `0` 退出——非常適合整合進部署驗證與 CI 冒煙測試中。

## 下一步

- 閱讀[快速入門](./get_started.md)，深入學習元件、三參數處理函式、Session 與群組。
- 閱讀[設計模式](./design_patterns.md)，掌握四級排程、`scheduler.Async`/`Result`、`scheduler.Actor` 與位置透明的 `Session.Call`。
- 閱讀[分散式叢集](./clustering.md)，了解分片、`Session.Call`、自動髒 Session 同步（`Session.SyncIfDirty` / `Session.Sync`）與可插拔 `cluster.Discovery` 的設定方式。
- 閱讀[可觀測性與維運](./observability_and_operations.md)，掌握 Kubernetes 探針與容器化 E2E 測試。
