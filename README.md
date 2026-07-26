## 一、系統分層架構

### 分層設計

```
┌─────────────────────────────────────────────┐
│  HTTP Layer (Gin Router + Handlers)         │  ← 只做：綁定/驗證 request、呼叫 service、組 response
├─────────────────────────────────────────────┤
│  Middleware                                 │  ← 認證(JWT)、Logging、Recovery、錯誤處理、CORS
├─────────────────────────────────────────────┤
│  Service Layer (business logic)             │  ← 使用者、檔案、容器 的業務邏輯，互相透過 interface 呼叫
├─────────────────────────────────────────────┤
│  Repository Layer (data access interfaces)  │  ← UserRepository / FileRepository / ContainerRepository
├─────────────────────────────────────────────┤
│  Infrastructure                             │  ← PostgreSQL (pgx/sqlx or GORM)、Docker SDK client、本地檔案系統
└─────────────────────────────────────────────┘
```

### 專案目錄

```
/cmd/server/main.go              # 組裝所有依賴、啟動 HTTP server
/internal/
  /config/                       # 讀取環境變數/設定檔
  /domain/                       # Entity 定義 + Repository/Service interface（無外部依賴）
    user.go
    file.go
    container.go
  /repository/
    postgres/                    # PostgreSQL 實作各 Repository interface
    filestorage/                 # 本地檔案系統實作 FileStorage interface
  /service/
    auth/                        # JWT 簽發驗證、OAuth2 登入流程
    user/
    file/
    container/                   # 包裝 Docker SDK，實作 ContainerRuntime interface
  /transport/http/
    handler/                     # Gin handler
    middleware/                  # auth, logging, recovery, error handler
    router.go
  /pkg/                          # 共用小工具（response envelope, validator 等）
/migrations/                     # SQL migration 檔案
```

## 二、關鍵抽象介面

- `ContainerRuntime`（domain 層定義）：`Create/Start/Stop/Remove/Inspect/List`。`service/container` 依賴此 interface，底下同時有兩個 implementation：
  - `DockerRuntime`（用 Docker SDK / Engine API 操作本機或遠端 Docker daemon）
  - `K8sRuntime`（用 `client-go` 操作 Kubernetes，容器對應為一個 Pod 或簡易 Deployment）
  - `service/container` 內部依 `containers.runtime_type` 欄位（見資料表設計）決定要呼叫哪個 implementation，兩者透過同一組 interface 對外行為一致（建立、啟動、停止、刪除、查詢狀態），呼叫端無需關心底層差異。
  - `main.go` 組裝時同時注入兩個 runtime，用一個小型 `RuntimeResolver`（`map[string]ContainerRuntime`）依 `runtime_type` 分派。
- `FileStorage`：`Save/Get/Delete/ListByUser`，本地實作 `LocalFileStorage`，未來可替換 `S3FileStorage`。
- `UserRepository` / `FileRepository` / `ContainerRepository`：標準 CRUD interface，目前使用 PostgreSQL 實作，未來可替換 MySQL 或其他資料庫實現，於 main.go 修改組裝邏輯即可。

## 三、API 設計

統一前綴 `/api/v1`，回應統一 envelope：

```json
// 成功
{ "data": { ... } }
// 錯誤
{ "error": { "code": "CONTAINER_NOT_FOUND", "message": "..." } }
```

### 認證 Auth

| Method | Path                            | 說明                                 |
| ------ | ------------------------------- | ------------------------------------ |
| POST   | /auth/register                  | 帳密註冊                             |
| POST   | /auth/login                     | 帳密登入，回傳 JWT                   |
| GET    | /auth/oauth/{provider}/login    | 導向 OAuth2 provider 授權頁          |
| GET    | /auth/oauth/{provider}/callback | OAuth2 callback，登入成功後核發 JWT  |
| POST   | /auth/refresh                   | 用 refresh token 換新的 access token |

### 使用者 Users

| Method | Path      | 說明               |
| ------ | --------- | ------------------ |
| GET    | /users/me | 取得目前登入者資訊 |
| PATCH  | /users/me | 更新個人資料       |

### 檔案 Files（皆需認證，且只操作自己 user_id 底下資料）

| Method | Path                      | 說明                                                      |
| ------ | ------------------------- | --------------------------------------------------------- |
| POST   | /files                    | 上傳檔案（multipart/form-data），存入 `{user_id}/` 資料夾 |
| GET    | /files                    | 列出自己上傳的檔案（分頁、可依 content_type 篩選）        |
| GET    | /files/{file_id}          | 取得檔案 metadata                                         |
| GET    | /files/{file_id}/download | 下載檔案內容                                              |
| DELETE | /files/{file_id}          | 刪除檔案                                                  |

### 容器 Containers（皆需認證）

| Method | Path                             | 說明                                                                                                             |
| ------ | -------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| POST   | /containers                      | 建立容器（指定 runtime_type=`docker`\|`k8s`、image、資源限制、要掛載的 file/folder）。**非同步**，回傳 202 + Job |
| GET    | /containers                      | 列出自己的容器（含狀態）                                                                                         |
| GET    | /containers/{container_id}       | 取得容器詳細狀態（即時向 Docker inspect）                                                                        |
| POST   | /containers/{container_id}/start | 啟動容器                                                                                                         |
| POST   | /containers/{container_id}/stop  | 停止容器                                                                                                         |
| DELETE | /containers/{container_id}       | 刪除容器（先停止再移除）。**非同步**，回傳 202 + Job                                                             |
| GET    | /containers/{container_id}/logs  | 取得容器 log（選配，方便除錯）                                                                                   |

### 非同步任務 Jobs（皆需認證）

容器的建立與刪除都會呼叫 Docker/K8s SDK，耗時可能從數十毫秒到數十秒不等（例如 image pull），因此 `POST /containers` 與 `DELETE /containers/{container_id}` 不會同步等待該呼叫完成：

1. Handler 立刻在 DB 建立一筆 `jobs` 記錄（狀態 `pending`）並回傳 `202 Accepted`：
   ```json
   {
     "data": {
       "job_id": "...",
       "type": "container_create",
       "status": "pending",
       "resource_id": "...",
       "created_at": "..."
     }
   }
   ```
2. 實際的 runtime 呼叫（`rt.Create` / `rt.Remove`）丟到背景的 worker pool（`internal/service/job.Pool`，bounded goroutine pool）執行，執行中把 job 狀態更新為 `running`，完成後更新為 `succeeded` 或 `failed`（連同 `error` 訊息）。
3. Client 用回傳的 `job_id` 輪詢下面這支 API 取得最終結果：

| Method | Path           | 說明                         |
| ------ | -------------- | ---------------------------- |
| GET    | /jobs/{job_id} | 查詢非同步任務目前狀態與結果 |

容器建立時會先同步寫入一筆 `status=creating` 的 container row，所以 `GET /containers` 在 job 完成前就能看到這筆容器（狀態會隨 job 進度更新為 `stopped` 或 `error`）；刪除時容器狀態會先同步轉為 `removing`。

### 並發控制 Concurrency Control

同一個容器的 create/start/stop/remove 都會先經過 `internal/pkg/lock.KeyedMutex`（依 container_id 做 in-process keyed mutex）搶鎖：

- Start/Stop 用 `TryLock`：搶不到鎖（代表該容器有其他操作正在進行,例如 remove job 還在跑）就立刻回傳 `409 Conflict`，不會排隊等待、也不會跟正在執行的操作交錯。
- Remove 在把 job 送進 worker pool **之前**就同步搶鎖並把容器狀態轉成 `removing`，鎖會一路持有到背景任務結束才釋放，因此鎖定「送出即生效」，不用等 worker 真的開始跑。
- Create 對新產生的 container_id 上鎖，避免 client 才剛拿到 ID 就呼叫 start/stop 與尚未完成的建立流程搶跑。

### 優雅關閉 Graceful Shutdown

`cmd/server/main.go` 監聽 `SIGINT`/`SIGTERM`，關閉流程分兩階段：

1. 呼叫 `http.Server.Shutdown`，停止接受新連線、等待進行中的 HTTP request 處理完（最多 10 秒),確保這之後不會再有新的 job 被送進 worker pool。
2. 呼叫 `job.Pool.Shutdown(gracePeriod)`（預設 30 秒，`JOB_SHUTDOWN_GRACE_TIME` 可調）：等待所有進行中的背景 job（container create/remove）自然完成；若逾時仍未完成，才 cancel 這些 job 的 context，讓底層 Docker/K8s SDK 呼叫有機會提早中止,但仍會等到 goroutine 實際返回才算關閉完成，不會留下孤兒 goroutine 或半途而廢的 DB 寫入。

### 錯誤碼設計原則

- Service 層定義 sentinel errors（如 `ErrNotFound`, `ErrForbidden`, `ErrConflict`, `ErrUnavailable`, `ErrRuntimeFailure`），Handler 層用 `errors.Is`/自訂 error wrapper 轉換成對應 HTTP status（404/403/409/502/503...）+ 統一 error code 給前端判斷。

## 四、單元測試和集成測試

### 單元測試

各層皆針對自己依賴的 interface 寫測試，不依賴真實資料庫或 Docker/K8s：

- `internal/repository/postgres/*_test.go`：目前只跑在 integration 模式（見下）。
- `internal/service/**/*_test.go`（`auth`、`user`、`file`、`container`、`job`）：以 `internal/testutil/fakes.go` 提供的假 repository / `ContainerRuntime` / `FileStorage` 實作替換真實依賴，驗證 service 層的業務邏輯（例如權限檢查、狀態轉換、錯誤碼轉換）。
- `internal/service/container/docker`、`internal/service/container/k8s`：分別測試各自 runtime 實作對 SDK 呼叫的轉換邏輯。
- `internal/transport/http/*`（`router_test.go`、`middleware/*_test.go`）：用 `httptest` 起 Gin router，驗證路由綁定、認證中介層、CORS、上傳大小限制、panic recovery、logging。
- `internal/pkg/lock`、`internal/pkg`：測試 `KeyedMutex` 的併發語意、response envelope 序列化。
- `internal/config`：驗證環境變數解析與預設值。

執行：

```bash
go test ./...
```

### 整合測試

整合測試獨立放在 build tag `integration` 底下（`internal/repository/postgres/*_test.go`、`internal/integration/api_test.go`），需要本機有可用的 Docker daemon，因為測試會用 [testcontainers-go](https://github.com/testcontainers/testcontainers-go) 啟動一個真實的 `postgres:16-alpine` 容器：

- `internal/repository/postgres`：對真實 Postgres 套用 `migrations/*.up.sql`，測試各 Repository 實作的 SQL 正確性與約束。
- `internal/integration/api_test.go`：組出完整的 HTTP router（真實 Postgres + 真實本地檔案系統),端到端驗證 HTTP → service → repository → Postgres 的串接；容器 runtime 部分仍用假的實作，因為實際操作 Docker/K8s engine 不在此測試範圍內。

執行（需要 Docker daemon,且需要能連上 Go module proxy 下載 testcontainers-go）：

```bash
go test -tags=integration ./...
```

## 五、安裝流程

### 前置需求

- Go 1.26.5 以上
- PostgreSQL 16（本機或容器皆可）
- 如需容器管理功能：本機 Docker daemon（`DOCKER_ENABLED=true`）和/或可存取的 Kubernetes cluster（`K8S_ENABLED=true`，需要 kubeconfig）
- 若要跑整合測試，另需本機 Docker daemon 供 testcontainers-go 使用

### 步驟

1. 下載相依套件：

   ```bash
   go mod download
   ```

2. 準備環境變數設定檔：

   ```bash
   cp config.example.env .env
   ```

   依實際環境調整以下重點設定：

   | 變數                                               | 說明                                                               |
   | -------------------------------------------------- | ------------------------------------------------------------------ |
   | `HTTP_ADDR`                                        | HTTP server 監聽位址，預設 `:8080`                                 |
   | `DATABASE_URL`                                     | PostgreSQL 連線字串                                                |
   | `JWT_SECRET`                                       | 務必換成足夠長的隨機字串，切勿沿用範例值                           |
   | `FILE_STORAGE_BASE_DIR`                            | 上傳檔案存放的本地資料夾，啟動前需確保存在且有寫入權限             |
   | `DOCKER_ENABLED` / `DOCKER_HOST`                   | 是否啟用 Docker runtime，及 Docker daemon 位址（留空使用本機預設） |
   | `K8S_ENABLED` / `K8S_KUBECONFIG` / `K8S_NAMESPACE` | 是否啟用 K8s runtime，及 kubeconfig 路徑、目標 namespace           |
   | `JOB_WORKERS` / `JOB_SHUTDOWN_GRACE_TIME`          | 非同步 job worker pool 大小，及優雅關閉時等待進行中 job 的時限     |
   | `OAUTH_GOOGLE_*` / `OAUTH_GITHUB_*`                | 選配，未設定則該 OAuth2 provider 的登入路徑無法使用                |

3. 建立資料庫並套用 migration（`migrations/` 下依序執行 `*.up.sql`；若使用 [golang-migrate](https://github.com/golang-migrate/migrate) 等工具可直接指向此資料夾）：

   ```bash
   createdb container_mgmt
   psql "$DATABASE_URL" -f migrations/0001_init.up.sql
   psql "$DATABASE_URL" -f migrations/0002_jobs.up.sql
   ```

4. 啟動服務：

   ```bash
   go run ./cmd/server
   ```

5. 驗證安裝：

   ```bash
   curl -X POST http://localhost:8080/api/v1/auth/register \
     -H "Content-Type: application/json" \
     -d '{"email":"test@example.com","password":"password123","display_name":"Test User"}'
   ```

   收到 `{"data": {...}}` 格式的回應即代表 HTTP、資料庫連線與 migration 皆已正確就緒。
