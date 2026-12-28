# GCP Organization & Internal Project Management Template

Google Cloud（GCP）の **組織（Organization）・フォルダ・社内プロジェクト** を **Terraform（IaC）** と **ゼロ依存の専用 Admin Web UI（Go 標準ライブラリ + distroless 単一バイナリ + Vanilla HTML/CSS/JS）** で一元管理するためのテンプレートリポジトリです。

> 📖 **画面イメージと操作手順**: [Admin UI 操作ガイド（スクリーンショット付き）](docs/admin-ui-guide.md)

セキュリティベストプラクティスに沿った **Organization Policy v2** をデフォルトで強制しつつ、社内利用者からのプロジェクト払い出しリクエスト（Slack・メール・チケット等）を Admin UI から構造化・カタログ登録し、定期的な棚卸しとクローズ（廃止）までの一連のライフサイクルを安全に運用できます。Admin UI は **外部 Go モジュール・npm パッケージともに依存ゼロ**、かつ本番コンテナは **Google `distroless` イメージ**（シェル・OS パッケージマネージャなし）で動作するため、脆弱性管理やサプライチェーンリスクを極小化しています。

---

## システム概要・アーキテクチャ

```mermaid
flowchart LR
    User["社内利用者<br/>(Slack / メール / チケット)"] -->|"申請テキスト貼付"| Admin["管理者<br/>(IAM / IAP 認証)"]
    Admin --> CloudRun["Admin Web UI<br/>(Cloud Run / Go stdlib + distroless)"]
    CloudRun -->|"GitHub Contents API / PR<br/>(ローカル時はファイル直接更新)"| Catalog["projects/catalog.json<br/>(Single Source of Truth)"]
    Catalog -->|"GitHub PR / Push /<br/>workflow_dispatch"| GHA["GitHub Actions<br/>(WIF 認証)"]
    GHA -->|"terraform-org.yml"| TfOrg["Terraform: org<br/>(Org Policies & Folders)"]
    GHA -->|"terraform-projects.yml"| TfProj["Terraform: projects<br/>(Project Factory)"]
    TfOrg --> GCPOrg["GCP Organization / Folders<br/>Org Policy v2 & 環境タグ定義"]
    TfProj --> GCPProj["GCP Projects<br/>(Billing / APIs / IAM / Budget / 環境タグ)"]
    GCPOrg -.->|"folder_ids / environment タグ / ポリシー継承"| GCPProj
```

### ディレクトリ構成

```text
.
├── .github/
│   ├── dependabot.yml                   # 週次バージョン・脆弱性更新監視 (Actions / Docker / Go / Terraform)
│   └── workflows/
│       ├── terraform-org.yml            # Org Policy・Folder・環境タグ・ガバナンス基盤の検証 / Plan / Apply (WIF)
│       ├── terraform-projects.yml       # 社内プロジェクト群の検証 / Plan / Apply (WIF)
│       ├── terraform-drift-detection.yml # 週次 Terraform 構成ドリフト検知 (Issue自動起票 + 任意Webhook)
│       ├── review-reminder.yml          # 週次 棚卸し期限超過・30日以内リマインド (Issue自動更新 + 任意Webhook)
│       ├── admin-ui-ci.yml              # Admin UI のゼロ依存チェック・gofmt・go vet・go test・静的ビルド CI
│       └── deploy-admin-ui.yml          # Admin UI の Docker ビルド & Cloud Run デプロイ (WIF)
├── docs/
│   ├── admin-ui-guide.md                # Admin UI 操作ガイド（スクリーンショット付き）
│   └── images/                          # Admin UI 各画面のスクリーンショット (5枚)
├── projects/
│   └── catalog.json                     # フォルダおよびプロジェクト台帳・監査履歴 (Single Source of Truth)
├── terraform/
│   ├── modules/
│   │   ├── org-policies/                # Org Policy v2 セキュリティ＆外部公開制限ポリシーモジュール
│   │   ├── org-governance/              # Essential Contacts・低コスト監査ログ・組織ログシンクモジュール
│   │   ├── org-tags/                    # 組織レベル Resource Manager 環境タグモジュール
│   │   ├── folders/                     # 組織配下フォルダ管理モジュール
│   │   ├── project-factory/             # プロジェクト作成・API・IAM・予算(予測含む)・ラベル・環境タグ管理
│   │   └── admin-ui-cloudrun/           # Admin UI 用 Cloud Run / Artifact Registry / Secret Manager モジュール
│   └── environments/
│       ├── org/                         # 組織ポリシー＆ガバナンス＆フォルダ＆環境タグ用ルートモジュール
│       ├── projects/                    # 社内プロジェクト群用ルートモジュール
│       └── admin-ui/                    # Admin UI (Cloud Run Service) ホスティング用ルートモジュール
└── admin-ui/                            # 管理者向け Web UI (ゼロ依存 Go 標準ライブラリ + distroless + Vanilla HTML/CSS/JS)
```

### フォルダ構成（デフォルト 4 フォルダ）

`projects/catalog.json` で定義し、`terraform/environments/org` で組織配下に作成する標準フォルダ階層は以下の 4 つです。

| キー (`folder_key`) | フォルダ表示名 | 用途 |
| --- | --- | --- |
| `internal` | `Internal` | 社内利用プロジェクト（業務システム・社内分析基盤など） |
| `external` | `External` | 社外公開・顧客向けプロジェクト |
| `sandbox` | `Sandbox` | 検証・PoC・サンドボックス環境 |
| `admin` | `Admin` | 組織管理・共通基盤（Admin UI Cloud Run ホスティング・監査基盤など） |

### 環境分類と GCP Resource Manager `environment` タグの自動付与

Google Cloud Console には、プロジェクトに Resource Manager の標準 **`environment` タグ** を付与するとコンソールヘッダやプロジェクト一覧で **本番（Production）か開発（Development）かを視覚的に識別表示する機能** があります。

本テンプレートでは、組織レベル（`terraform/environments/org`）で `environment` タグキー（`google_tags_tag_key`）と標準タグ値（`google_tags_tag_value`）を一元定義し、プロジェクト払い出し時（`terraform/modules/project-factory`）に `google_tags_tag_binding` で自動バインドします。

| カタログ / Admin UI の環境分類 (`environment`) | 自動付与される GCP `environment` タグ値 | 用途・誤操作防止表示 |
| --- | --- | --- |
| `prod` | `Production` | 本番環境（Cloud Console・Admin UI 双方で本番識別表示） |
| `stg` | `Staging` | ステージング・検証環境 |
| `dev` | `Development` | 開発環境 |
| `test` | `Test` | テスト環境 |
| `sandbox` | `Test` | PoC・サンドボックス環境 |

---

## デフォルトで有効化されるセキュリティ組織ポリシー（Org Policy v2）

`terraform/modules/org-policies/` では、`google_org_policy_policy`（Org Policy v2）を用いて以下のセキュリティ制約を組織レベルでデフォルト適用します。

### IAM・認証セキュリティ
| 制約名 | デフォルト設定 | 目的 |
| --- | --- | --- |
| `iam.disableServiceAccountKeyCreation` | `enforce = true` | サービスアカウントキーの新規作成を禁止（WIF 等のキーレス認証を強制） |
| `iam.disableServiceAccountKeyUpload` | `enforce = true` | 外部作成されたサービスアカウントキーのアップロードを禁止 |
| `iam.automaticIamGrantsForDefaultServiceAccounts` | `enforce = true` | デフォルト SA への過剰な Editor 権限の自動付与を防止 |
| `iam.allowedPolicyMemberDomains` | 任意（`allowed_customer_ids` 指定時） | 自社 Cloud Identity / Google Workspace Customer ID 外の IAM メンバーや `allUsers` / `allAuthenticatedUsers` 付与をブロック |

### Compute Engine・ネットワークセキュリティ
| 制約名 | デフォルト設定 | 目的 |
| --- | --- | --- |
| `compute.disableSerialPortAccess` | `enforce = true` | VM シリアルポート経由のアクセスを無効化 |
| `compute.disableNestedVirtualization` | `enforce = true` | ネストされた仮想化を無効化 |
| `compute.disableGuestAttributesAccess` | `enforce = true` | VM ゲスト属性へのアクセスを無効化 |
| `compute.requireOsLogin` | `enforce = true` | SSH 鍵のメタデータ管理を廃し OS Login を強制 |
| `compute.requireShieldedVm` | `enforce = true` | Shielded VM（セキュアブート・vTPM 等）を強制 |
| `compute.skipDefaultNetworkCreation` | `enforce = true` | 新規プロジェクト作成時の `default` VPC 自動作成をスキップ |
| `compute.vmExternalIpAccess` | `deny_all = true` | VM へのパブリック外部 IP 付与をデフォルト禁止 |
| `compute.restrictLoadBalancerCreationForTypes` | 任意（変数指定時） | 外部ロードバランサー（`EXTERNAL_*`）の作成を制限したい場合に許可タイプを指定可能 |

### Cloud Run・Cloud Functions・Storage・Cloud SQL・その他ガバナンス
| 制約名 | デフォルト設定 | 目的 |
| --- | --- | --- |
| `run.allowedIngress` | 内部 / Cloud LB のみ許可（`all` 禁止） | Cloud Run サービスの意図しないインターネット直接公開を防止 |
| `cloudfunctions.allowedIngressSettings` | 内部 / GCLB のみ許可（`ALLOW_ALL` 禁止） | Cloud Functions の意図しないインターネット直接公開を防止 |
| `storage.uniformBucketLevelAccess` | `enforce = true` | Cloud Storage で均一なバケットレベルアクセスを強制 |
| `storage.publicAccessPrevention` | `enforce = true` | Cloud Storage バケットの意図しない公開を防止 |
| `sql.restrictPublicIp` | `enforce = true` | Cloud SQL インスタンスへのパブリック IP 付与を禁止 |
| `sql.restrictAuthorizedNetworks` | `enforce = true` | Cloud SQL の `0.0.0.0/0` 等の外部承認済みネットワーク追加を禁止 |
| `gcp.resourceLocations` | デフォルト有効（`["in:jp-locations"]`） | リソース作成リージョンを日本リージョン限定（`in:jp-locations`）に制限（IAM・Cloud DNS・Global LB 等のグローバルリソースは GCP 仕様上制約対象外として自動許可） |
| `essentialcontacts.allowedContactDomains` | 任意（`allowed_contact_domains` 指定時） | 重要な通知先のメールドメインを自社ドメインに限定 |

> **例外申請について**: 業務上やむを得ず特定プロジェクトでのみ外部 IP・SA キー作成・Cloud Run 直接公開を許可する必要がある場合は、`projects/catalog.json` の `org_policy_overrides`（`allow_external_ip` / `allow_sa_key_creation` / `allow_public_cloud_run`）または Admin UI の例外チェックボックスからプロジェクト単位で明示的にオーバーライドできます。

### 無料〜低コストの組織ガバナンス基盤（`terraform/modules/org-governance` & CI 自動監視）

- **Essential Contacts（無料）**: `essential_contacts` 変数により、組織レベルのセキュリティ・課金・アカウント停止・技術通知の連絡先（`SECURITY`, `BILLING`, `SUSPENSION`, `TECHNICAL` 等）を登録できます。
- **低コスト Data Access Audit Logs & 組織ログシンク**: 課金膨張を抑えるためデフォルト無効とし、重要サービス（`secretmanager.googleapis.com`, `cloudkms.googleapis.com`, `iam.googleapis.com` 等）の `ADMIN_READ` / `DATA_WRITE` のみ選択的に有効化できます。`org_log_sink_destination` 指定時は組織配下ログを一元集約できます。
- **Security Command Center (SCC) Standard ティア（無料枠）**: 公開バケットや脆弱な IAM 構成の継続検知のため、GCP コンソールから無料枠の SCC Standard ティアを有効化することを推奨しています（手順は [terraform/README.md](terraform/README.md) 参照）。
- **予算の実績＆月末予測アラート**: `google_billing_budget` は実績 50% / 80% / 100% に加え、**月末予測 100%（`FORECASTED_SPEND`）** のアラートをデフォルト付与します。
- **棚卸し自動リマインド（`review-reminder.yml`・無料）**: 毎週月曜 09:00 JST に期限超過・30日以内のプロジェクトを抽出し、`review-reminder` ラベル付き GitHub Issue を自動作成／コメント追記します（`NOTIFICATION_WEBHOOK_URL` 設定時は Slack / Google Chat へも通知）。
- **構成ドリフト定期検知（`terraform-drift-detection.yml`・無料）**: 毎週日曜 03:00 JST に `org` / `projects` へ `terraform plan -detailed-exitcode` を実行し、コンソール手動変更等のドリフト（exit code `2`）を検知すると `drift-detection` ラベル付き Issue を自動起票＋任意 Webhook 通知を行います。

---

## クイックスタート: Admin Web UI

各画面の見た目と詳しい操作手順は **[Admin UI 操作ガイド（スクリーンショット付き）](docs/admin-ui-guide.md)** を参照してください。

Admin Web UI は **Go 標準ライブラリのみ（外部依存 0 件・`go.mod` に `require` なし）＋ Vanilla HTML/CSS/ES6 JS** で実装されています。静的アセットは `//go:embed` で単一バイナリに埋め込まれ、本番コンテナは **`gcr.io/distroless/static-debian13:nonroot`**（シェルや OS パッケージマネージャを含まない最小イメージ）で動作するため、OS パッケージ由来・サードパーティライブラリ由来の CVE を極小化できます（セキュリティヘッダ `CSP` / `X-Content-Type-Options: nosniff` / `X-Frame-Options: DENY` および XSS 対策済み）。

### 1. 起動・テスト手順

```bash
cd admin-ui
go run .
```

テスト・静的解析を実行する場合（Go 1.27+ 標準ツールチェーン）:

```bash
cd admin-ui
go vet ./...
go test -v -race ./...
```

ブラウザで `http://localhost:8080`（ポートは環境変数 `PORT` で変更可能、`0.0.0.0` バインド、`GET /healthz` 対応）を開くと以下の画面が利用できます。

- **新規プロビジョニング (`/`)**: 利用者の申請テキストを貼り付けて自動抽出し、不足項目を補完して `projects/catalog.json` へ登録
- **プロジェクト一覧・棚卸し (`/projects`)**: 全プロジェクトの検索・フィルタ、棚卸し期限の確認・更新、クローズ処理

### 2. 動作モードと環境変数（ローカル / Cloud Run）

Admin UI は環境変数に応じて 2 つのストレージモードを自動で切り替えます（UI ヘッダに現在のモードが表示されます）。

- **Local モード（デフォルト）**: `GITHUB_TOKEN` / `GITHUB_REPO` 未設定時に有効。リポジトリ内の `../projects/catalog.json` を直接読み書きします。
- **GitHub API モード（Cloud Run 本番運用向け）**: `GITHUB_TOKEN` と `GITHUB_REPO` を設定すると有効。ステートレスな Cloud Run 上から GitHub Contents API 経由で `projects/catalog.json` を読み書きし、PR 作成や `terraform-projects.yml` の `workflow_dispatch` を実行します。

| 環境変数 | 説明 |
| --- | --- |
| `PORT` | 待ち受けポート番号（デフォルト: `8080`）。 |
| `GITHUB_TOKEN` | GitHub API モード用のパーソナルアクセストークン / Fine-grained PAT（Cloud Run では Secret Manager からマウント）。 |
| `GITHUB_REPO` | 対象リポジトリ（例: `your-org/gcp-org-project-template`）。 |
| `GITHUB_BRANCH` | 対象ブランチ（デフォルト: `main`）。 |
| `GEMINI_API_KEY` | 任意。設定すると申請テキストの構造化抽出（`POST /api/extract`）で Gemini API を併用します（未設定でも決定論的パーサーで動作）。 |
| `ALLOW_SELF_APPROVAL` | 任意（デフォルト `false`）。職務分離（SoD）により申請者本人の自己承認は `403 Forbidden` でブロックされます。ローカル検証時のみ `true` で許可可能。 |

### 3. Cloud Run Service へのデプロイ構成

本番環境では **Cloud Run Service** としてホストすることを前提としています。

- **アクセス制御**: `allUsers` への公開は行わず、Cloud Run IAM（`roles/run.invoker`）または IAP により許可された社内管理者グループのみアクセス可能にします。
- **インフラ定義**: `terraform/environments/admin-ui/` で Artifact Registry、最小権限サービスアカウント、Secret Manager（`github-token` / 任意の `gemini-api-key`）、Cloud Run v2 サービスを一括構築します。
- **自動デプロイ**: `.github/workflows/deploy-admin-ui.yml` が `admin-ui/Dockerfile`（マルチステージビルド: `golang:1.27-trixie` で `CGO_ENABLED=0` 静的ビルド → `gcr.io/distroless/static-debian13:nonroot`・非 root `USER nonroot:nonroot`）をビルドし、Artifact Registry へ Push したうえで `--no-allow-unauthenticated` 付きで Cloud Run へデプロイします。

---

## クイックスタート: Terraform

### 前提条件

- Terraform `>= 1.17.0`（CI では `1.17.3`、`hashicorp/google` `~> 8.12` を使用）
- Google Cloud 組織管理者権限（Org Policy 管理者・Folder 作成者・Project 作成者・Billing 利用者）
- Terraform State 保存用の GCS バケット（本番運用時）

### 1. 組織ポリシー＆フォルダの適用（`terraform/environments/org`）

```bash
cd terraform/environments/org

# 設定ファイルのテンプレートをコピーして編集
cp terraform.tfvars.example terraform.tfvars
cp backend.tf.example backend.tf   # リモート GCS バックエンドを使う場合

# フォーマット確認・初期化・計画・適用
terraform fmt -check -recursive ../..
terraform init
terraform plan
terraform apply
```

### 2. 社内プロジェクト群の適用（`terraform/environments/projects`）

`terraform/environments/projects` は `projects/catalog.json` を読み込み、`status` が `active` または `pending_close`（クローズ承認待ち）のプロジェクトを管理対象としてプロビジョニング・維持します（`pending_approval`・`closed`・`rejected` は管理対象外）。

```bash
cd terraform/environments/projects

# 設定ファイルのテンプレートをコピーして編集
cp terraform.tfvars.example terraform.tfvars
cp backend.tf.example backend.tf   # リモート GCS バックエンドを使う場合

terraform init
terraform plan
terraform apply
```

詳細な変数やモジュール仕様については [terraform/README.md](terraform/README.md) を参照してください。

### 3. GitHub Actions（Workload Identity Federation）および承認フローの設定

`.github/workflows/terraform-org.yml` および `.github/workflows/terraform-projects.yml` は、PR・`main` への Push・`workflow_dispatch` で自動実行されます。

- **シークレット未設定時**: `jq` による `projects/catalog.json` 構文チェック、`terraform fmt -check`、`terraform init -backend=false`、`terraform validate` のみを安全に実行します。
- **WIF シークレット設定時**: `google-github-actions/auth@v3` で認証し、PR 時は `terraform plan`（PR コメント自動投稿付き）、承認者のレビュー・`main` マージ時または `workflow_dispatch`（`action=apply`）時に `terraform apply` を実行します。
- **承認ガードレール（推奨設定）**:
  - **Branch Protection Rules（`main` ブランチ）**: 1名以上の承認者（Required Approvals）およびステータスチェック（`Validate & Plan (Projects)`）の通過を必須にすることで、未承認のプロジェクト作成・削除を防止します。
  - **GitHub Environments（`production`）**: `terraform-projects.yml` の `apply` ジョブは `environment: production` を指定しているため、リポジトリ設定の `Settings > Environments > production` で **Required Reviewers** を設定すると、`terraform apply` 実行直前にも二重承認ゲートを設けられます。

- **Dependabot による脆弱性・バージョン自動監視 (`.github/dependabot.yml`)**: `admin-ui/` は外部 Go モジュール・npm 依存ゼロですが、**GitHub Actions**・**Docker ベースイメージ（`/admin-ui` の `golang` / `distroless`）**・**Go モジュール（`gomod`、将来的な依存追加への備え）**・**Terraform（`environments/org`, `projects`, `admin-ui`）** の 4 エコシステムを毎週月曜 09:00 JST に監視します（`groups` 設定により minor / patch 更新をまとめて PR ノイズを抑制）。

| 種別 | 名前 | 用途 |
| --- | --- | --- |
| Secret | `GCP_WORKLOAD_IDENTITY_PROVIDER` | WIF プロバイダのリソース名（`projects/.../providers/...`） |
| Secret | `GCP_SERVICE_ACCOUNT` | Terraform / Cloud Run デプロイ実行用サービスアカウントのメールアドレス |
| Secret | `GCP_BILLING_ACCOUNT` | プロジェクトに紐づける請求先アカウント ID（`terraform-projects.yml` / `terraform-drift-detection.yml` 用） |
| Secret | `NOTIFICATION_WEBHOOK_URL` | 任意。棚卸しリマインド（`review-reminder.yml`）および構成ドリフト検知（`terraform-drift-detection.yml`）の Slack / Google Chat 互換 Webhook URL |
| Variable | `GCP_ORG_ID` | GCP 組織 ID（数値） |
| Variable | `TF_STATE_BUCKET` | Terraform Remote State 用 GCS バケット名（任意） |
| Variable | `ADMIN_UI_PROJECT_ID` | Admin UI（Cloud Run / Artifact Registry）をホストする GCP プロジェクト ID（`deploy-admin-ui.yml` 用） |
| Variable | `ADMIN_UI_REGION` | Cloud Run デプロイリージョン（デフォルト: `asia-northeast1`） |
| Variable | `ADMIN_UI_AR_REPO` | Artifact Registry リポジトリ名（デフォルト: `admin-ui`） |
| Variable | `ADMIN_UI_SERVICE_NAME` | Cloud Run サービス名（デフォルト: `gcp-project-admin-ui`） |

---

## プロジェクトライフサイクルと UI 完結型の承認・棚卸し・クローズ運用

Admin UI のプロジェクト一覧（`/projects`）上で、**GitHub の画面へ遷移することなく「申請 → 承認待ち → 承認ボタン押下 → Terraform Apply 自動起動・進捗確認」まで完結**できます。

### ステータス遷移と Terraform 管理対象

| ステータス | 意味 | Terraform 管理対象 (`terraform/environments/projects`) |
| --- | --- | --- |
| `pending_approval` | 新規プロビジョニング承認待ち | 対象外（承認されるまで作成しない） |
| `active` | 稼働中 | **管理対象**（プロジェクト作成・維持） |
| `pending_close` | クローズ承認待ち | **管理対象を維持**（承認されるまで誤って削除しない） |
| `closed` | クローズ済み | 対象外（`deletion_policy = "DELETE"` により削除状態へ移行） |
| `rejected` | 申請却下 | 対象外 |

### 1. 新規払い出し（申請 → UI 内承認 → 自動プロビジョニング）
1. 管理者が Admin UI（`/`）の「利用者リクエスト貼り付け欄」に Slack やメールの申請文を貼り付け、**「リクエストから抽出」** をクリックします。
2. 抽出されなかった必須項目は **「未入力・要確認」** としてハイライトされるため、管理者が確認・補完します（プロジェクト ID 形式チェック、環境分類・GCP `environment` タグ確認、**Sandbox 選択時の棚卸し 3 ヶ月・月次予算 30,000 円自動プリセット**、組織ポリシー例外チェックなど）。
3. **「プロビジョニング実行（承認申請）」** を押すと、`projects/catalog.json` に `status: "pending_approval"` および操作監査履歴（`audit_log`）が自動記録されます（GitHub API モード時は PR 作成および `approval.pr_number` / `pr_url` を記録）。
4. 承認者は **プロジェクト一覧（`/projects`）** の「承認待ち」フィルタから対象行を確認し、表内の **「承認して実行」**（または **「却下」**）ボタンをクリックします。承認者メールは Cloud Run / IAP の `X-Goog-Authenticated-User-Email` ヘッダから自動プリセットされ、**職務分離（SoD）チェック**により申請者本人の自己承認は UI・API 双方（`403 Forbidden`）でブロックされます。
5. 承認確定（`POST /api/projects/:id/approve`）によりステータスが `active` へ遷移し、すべての申請・承認・却下・棚卸し・クローズ操作は `audit_log` に自動追記され、一覧表の各行にある **「履歴」** ボタンから監査履歴モーダルで確認できます。GitHub API モードでは PR マージ／`main` 反映および `terraform-projects.yml`（`workflow_dispatch`, `action=apply`）が自動起動され、反映の進捗は一覧表内で確認できます。

### 2. 定期棚卸し（インベントリレビュー）
1. 管理者は **プロジェクト一覧・棚卸し (`/projects`)** 画面で KPI（総数・承認待ち・稼働中・棚卸し期限超過/間近・クローズ済み）および環境分類バッジ（`prod` / `stg` / `dev` / `test` / `sandbox`）を確認します。
2. `review_date` に応じてステータスバッジが表示されます：
   - **期限超過（赤）**: 棚卸し期日を過ぎているプロジェクト
   - **30日以内（黄）**: 間もなく棚卸し期日が到来するプロジェクト
   - **正常（緑）**: 次回棚卸しまで余裕があるプロジェクト
3. 利用者へ継続利用を確認したら、対象行の **「棚卸し完了 (+6ヶ月)」** をクリックして `review_date` を 6 ヶ月先へ更新します。

### 3. プロジェクトのクローズ（廃止：UI 内承認 & 30日間の復旧猶予）
1. 不要になったプロジェクトの行にある **「クローズ」** ボタンをクリックします。
2. 確認モーダルで **クローズ理由** と **確認用の `project_id`** を入力して確定すると、ステータスが **`pending_close`（クローズ承認待ち）** へ遷移します（この時点では Terraform 管理対象のまま維持されるため、承認前にプロジェクトが削除されることはありません）。
3. 承認者が一覧表内の **「クローズ承認」** ボタンをクリックすると、`status: "closed"`、`closed_at`、`close_reason`、`approval.approved_by` が記録され（取消する場合は **「取消」** で `active` へ復帰）、GitHub API モードでは `terraform-projects.yml` の `apply` が自動起動されます。
4. `terraform/environments/projects` のフィルタ（`contains(["active", "pending_close"], p.status)`）から外れた対象プロジェクトは、デフォルトの `deletion_policy = "DELETE"` により GCP 上で削除状態（`PENDING_DELETE`）へ移行します。
5. **最大 30 日間の復旧猶予**: Google Cloud の仕様により、削除されたプロジェクトは完全消去されるまで **最大 30 日間** 保持されます。誤ってクローズした場合でも 30 日以内であれば `gcloud projects undelete <PROJECT_ID>` またはコンソールから復旧可能です。
