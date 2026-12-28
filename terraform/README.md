# Terraform 構成ガイド

このディレクトリには、GCP Organization のセキュリティベースライン（Organization Policy v2）、フォルダ階層、および社内 GCP プロジェクトのプロビジョニングをコード管理するための Terraform モジュールとルート構成が含まれています。

## バージョン要件

- **Terraform CLI**: `>= 1.17.0`（推奨最新安定版: `1.17.3`）
- **Google Provider (`hashicorp/google`)**: `~> 8.12`（最新安定版: `8.12.0`）

## ディレクトリ構成

```text
terraform/
├── modules/
│   ├── org-policies/       # Organization Policy v2 によるセキュリティベースライン
│   ├── org-governance/     # Essential Contacts・低コスト監査ログ・組織ログ集約シンク
│   ├── org-tags/           # Resource Manager 環境タグ (environment: Production/Staging/Development/Test)
│   ├── folders/            # GCP フォルダ階層の作成
│   ├── project-factory/    # プロジェクト作成・API・IAM・ラベル・環境タグ紐付け・予算・例外ポリシー
│   └── admin-ui-cloudrun/  # 管理 UI 用 Cloud Run Service・Artifact Registry・Secret Manager
└── environments/
    ├── org/                # 組織レベル（org-policies + folders）のルートモジュール
    ├── projects/           # プロジェクトレベル（projects/catalog.json 連携）のルートモジュール
    └── admin-ui/           # 管理 UI（Cloud Run Service）のルートモジュール
```

---

## 1. Organization Policies (`modules/org-policies`)

Org Policy v2 (`google_org_policy_policy` / `google_org_policy_custom_constraint`) を使用し、組織全体にセキュリティベストプラクティスをデフォルトで適用します。

### デフォルトで強制されるポリシー

| カテゴリ | 制約名 (Constraint) | 設定 | 目的 |
| --- | --- | --- | --- |
| IAM | `iam.disableServiceAccountKeyCreation` | `enforce = "TRUE"` | サービスアカウントキーの新規作成を禁止（WIF 等の利用を推奨） |
| IAM | `iam.disableServiceAccountKeyUpload` | `enforce = "TRUE"` | 外部作成キーのアップロードを禁止 |
| IAM | `iam.automaticIamGrantsForDefaultServiceAccounts` | `enforce = "TRUE"` | デフォルト SA への自動 Editor 権限付与を防止 |
| Compute | `compute.disableSerialPortAccess` | `enforce = "TRUE"` | VM シリアルポートアクセスを無効化 |
| Compute | `compute.disableNestedVirtualization` | `enforce = "TRUE"` | ネストされた仮想化を無効化 |
| Compute | `compute.disableGuestAttributesAccess` | `enforce = "TRUE"` | Guest Attributes へのアクセスを無効化 |
| Compute | `compute.requireOsLogin` | `enforce = "TRUE"` | VM ログインに OS Login を必須化 |
| Compute | `compute.requireShieldedVm` | `enforce = "TRUE"` | Shielded VM を必須化 |
| Compute | `compute.skipDefaultNetworkCreation` | `enforce = "TRUE"` | 新規プロジェクトでの `default` VPC 自動作成を無効化 |
| Compute | `compute.vmExternalIpAccess` | `deny_all = "TRUE"` | VM への外部 IP 付与をデフォルトで全面禁止 |
| Storage | `storage.uniformBucketLevelAccess` | `enforce = "TRUE"` | バケット単位の均一なアクセス制御を強制 |
| Storage | `storage.publicAccessPrevention` | `enforce = "TRUE"` | Cloud Storage のパブリック公開を防止 |
| Cloud SQL | `sql.restrictPublicIp` | `enforce = "TRUE"` | Cloud SQL インスタンスへのパブリック IP 付与を禁止 |
| Cloud SQL | `sql.restrictAuthorizedNetworks` | `enforce = "TRUE"` | Cloud SQL の Authorized Networks (`0.0.0.0/0` 等の外部許可) を禁止 |
| Cloud Run | `run.allowedIngress` | `allowed_values = ["is:internal", "is:internal-and-cloud-load-balancing"]` | Cloud Run / Cloud Functions Gen2 の直接パブリック公開 (`is:all`) を禁止 |
| Cloud Functions | `cloudfunctions.allowedIngressSettings` | `allowed_values = ["is:ALLOW_INTERNAL_ONLY", "is:ALLOW_INTERNAL_AND_GCLB"]` | Cloud Functions Gen1 の `ALLOW_ALL` を禁止 |
| Location | `gcp.resourceLocations` | `allowed_values = ["in:jp-locations"]` | リージョン／マルチリージョンリソースの作成先を日本リージョンに限定（※1） |

> ※1 `constraints/gcp.resourceLocations` は GCP 仕様上 `"global"` を値として指定できず、IAM・Cloud DNS・Global Load Balancer 等のグローバルリソースは自動的に制約対象外として許可されます。そのため `["in:jp-locations"]` のみで「日本リージョン限定＋グローバルリソース許可」が実現されます。

### オプションのリスト制約・カスタム制約

`terraform.tfvars` で値を設定すると有効化されます。

- `allowed_customer_ids`: `iam.allowedPolicyMemberDomains` により、自社 Google Workspace / Cloud Identity 顧客 ID のみに IAM 付与を制限（外部ドメインおよび `allUsers` / `allAuthenticatedUsers` を組織全体でブロック・強く推奨）
- `allowed_load_balancer_types`: `compute.restrictLoadBalancerCreationForTypes` により、外部 LB の作成を禁止（例: `["in:INTERNAL"]`）
- `allowed_contact_domains`: `essentialcontacts.allowedContactDomains` により、Essential Contacts の通知先ドメインを自社ドメインに制限
- `custom_constraints`: `google_org_policy_custom_constraint` による任意のカスタム制約を追加・強制可能

---

## 1.5 組織ガバナンス基盤 (`modules/org-governance` — 無料〜低コスト)

`environments/org` に組み込まれており、`terraform.tfvars` で必要な項目を有効化できます。

- **Essential Contacts (`google_essential_contacts_contact` / 無料)**: `essential_contacts` マップを指定すると、`SECURITY` / `BILLING` / `SUSPENSION` / `TECHNICAL` 等の重要通知先を組織レベルで登録
- **低コスト Data Access Audit Logs (`google_organization_iam_audit_config`)**: 全サービス有効化による課金膨張を避けるため、デフォルト空。`audit_log_services` に高機密サービス（例: `secretmanager.googleapis.com`, `cloudkms.googleapis.com`, `iam.googleapis.com`）のみ `ADMIN_READ` / `DATA_WRITE` を指定可能
- **組織ログ集約シンク (`google_logging_organization_sink`)**: `org_log_sink_destination` を指定すると、配下全プロジェクトの Admin Activity / System Event / Policy Denied 監査ログを GCS / BigQuery / Log Bucket へ集約
- **Security Command Center (SCC) Standard ティア（無料・推奨）**:
  - SCC Standard ティアは組織レベルで無料利用でき、公開バケット・過剰 IAM・MFA 未設定等の Security Health Analytics 検知が可能です。初回オンボーディングは GCP コンソール（**Security → Security Command Center → Standard ティアを選択**）から有効化してください。

---

## 2. フォルダ階層 (`modules/folders` / `environments/org`)

`projects/catalog.json` の `folders` 配列を読み込み、GCP Organization 配下に標準フォルダを作成します。

| folder_key | 表示名 | 用途 |
| --- | --- | --- |
| `internal` | Internal | 社内利用プロジェクト |
| `external` | External | 社外公開・顧客向けプロジェクト |
| `sandbox` | Sandbox | 検証・PoC・サンドボックス |
| `admin` | Admin | 組織管理・共通基盤 |

追加フォルダが必要な場合は `projects/catalog.json` に追記するか、`extra_folders` 変数で指定します。`environments/org` は `folder_ids` マップを output として出力し、`environments/projects` から参照されます。

---

## 2.5 環境タグ (`modules/org-tags` — Cloud Console 環境識別バッジ)

Google Cloud Console のヘッダー上で本番（Production）と開発（Development）を一目で識別できる **Resource Manager `environment` タグ** を組織レベルで定義し、プロジェクト作成時に自動バインドします。

- 組織タグキー: `environment` (`google_tags_tag_key`)
- 組織タグ値 (`google_tags_tag_value`) と `projects/catalog.json` の `environment` のマッピング:

| `catalog.json` の `environment` | GCP Resource Manager タグ値 (`environment`) |
| --- | --- |
| `prod` | `Production` |
| `stg` | `Staging` |
| `dev` | `Development` |
| `test` / `sandbox` | `Test` |

`environments/org` から `environment_tag_value_ids` マップを出力し、`environments/projects`（`project-factory`）が `google_tags_tag_binding` で各プロジェクトへ自動紐付けします。

---

## 3. Project Factory (`modules/project-factory` / `environments/projects`)

`projects/catalog.json` の `projects` 配列から `status` が `"active"` または `"pending_close"`（クローズ承認待ち中は誤削除防止のため維持）のプロジェクトを抽出し、以下を一括プロビジョニングします（`"pending_approval"` / `"closed"` / `"rejected"` は作成・管理対象外）。

1. **プロジェクト作成 (`google_project`)**: 指定された `folder_key` のフォルダ配下に作成し、`billing_account` を紐付け、`auto_create_network = false` を設定
2. **標準ラベル付与**: 以下のラベルを自動サニタイズ（小文字・記号正規化）して付与
   - `department`
   - `environment`
   - `cost_center`
   - `review_date`（棚卸し期限 `YYYY-MM-DD`）
   - `managed_by = "terraform"`
3. **API 有効化 (`google_project_service`)**: ベースライン API + プロジェクトごとに申請された `apis`
4. **ベースライン IAM (`google_project_iam_member`)**:
   - `owner_email` に `owner_role`（デフォルト: `roles/editor`）
   - `requester_email`（オーナーと異なる場合）に `requester_role`（デフォルト: `roles/viewer`）
5. **月次予算アラート (`google_billing_budget`)**: `monthly_budget_jpy > 0` の場合、JPY 建ての月次予算と実績閾値アラート（`CURRENT_SPEND`: デフォルト 50% / 80% / 100%）に加え、**月末予測 100% アラート (`FORECASTED_SPEND`: デフォルト 100%)** を作成
6. **環境タグの自動紐付け (`google_tags_tag_binding`)**: プロジェクトの `environment` に応じて組織の `environment` タグ値（`Production` / `Staging` / `Development` / `Test`）を自動バインド
7. **プロジェクト単位の Org Policy 例外（承認時のみ）**:
   - `org_policy_overrides.allow_external_ip = true`: `compute.vmExternalIpAccess` を当該プロジェクトのみ許可
   - `org_policy_overrides.allow_sa_key_creation = true`: `iam.disableServiceAccountKeyCreation` を当該プロジェクトのみ解除
   - `org_policy_overrides.allow_public_cloud_run = true`: `run.allowedIngress` に `is:all` を当該プロジェクトのみ許可

---

## 4. 実行手順

### 4.1 組織・フォルダの適用 (`environments/org`)

```bash
cd terraform/environments/org
cp terraform.tfvars.example terraform.tfvars
cp backend.tf.example backend.tf   # GCS リモートステートを使う場合

# terraform.tfvars の org_id 等を編集
terraform init
terraform plan
terraform apply
```

### 4.2 プロジェクトの適用 (`environments/projects`)

```bash
cd terraform/environments/projects
cp terraform.tfvars.example terraform.tfvars
cp backend.tf.example backend.tf   # GCS リモートステートを使う場合

# terraform.tfvars の billing_account と folder_ids（または use_remote_state = true）を編集
terraform init
terraform plan
terraform apply
```

### 4.3 管理 UI（Cloud Run Service）の適用 (`environments/admin-ui`)

管理 UI をステートレスな Cloud Run Service としてホスティングするための構成です。

- **Artifact Registry (`google_artifact_registry_repository`)**: Docker イメージ格納用リポジトリを作成
- **専用サービスアカウント (`google_service_account`)**: 最小権限の Cloud Run 実行用 SA を作成（対象シークレットへの `roles/secretmanager.secretAccessor` のみ付与）
- **Secret Manager (`google_secret_manager_secret`)**: `GITHUB_TOKEN`（必須）および `GEMINI_API_KEY`（任意）を安全に管理・マウント
- **Cloud Run v2 (`google_cloud_run_v2_service`)**: ポート `8080`（`/healthz` ヘルスチェック）、`GITHUB_REPO` / `GITHUB_BRANCH` 環境変数を設定。デフォルトの `ingress` は `INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER`（IAP 経由の内部アクセス推奨）
- **アクセス制御 (`google_cloud_run_v2_service_iam_member`)**: `invoker_members` に指定された管理者／グループのみへ `roles/run.invoker` を付与（`allUsers` / `allAuthenticatedUsers` はバリデーションで明示的に禁止）

```bash
cd terraform/environments/admin-ui
cp terraform.tfvars.example terraform.tfvars
cp backend.tf.example backend.tf   # GCS リモートステートを使う場合

# 1. 先に Artifact Registry と Secret Manager を作成、または初回イメージ push 後に全体 apply
terraform init
terraform plan
terraform apply

# 2. Secret Manager に GitHub トークンのバージョンを登録（初回のみ）
printf '%s' "<YOUR_GITHUB_TOKEN>" | gcloud secrets versions add admin-ui-github-token --data-file=- --project="<HOST_PROJECT_ID>"
```

---

## 5. プロジェクトのクローズ（廃止）手順

`terraform/environments/projects/main.tf` は、`projects/catalog.json` 内で `status` が `"active"` または `"pending_close"` のプロジェクトを管理対象とします（`"pending_approval"` / `"closed"` / `"rejected"` は管理対象外）。

Admin UI の一覧画面でクローズ申請を行うとまず `status: "pending_close"`（クローズ承認待ち）となり、この時点では Terraform 管理対象のまま維持されます。承認者がクローズを承認して `status: "closed"` へ遷移すると `local.active_projects` から除外され、`terraform apply` により `var.deletion_policy` に従って廃止されます。

| `deletion_policy` | 挙動 | 推奨用途 |
| --- | --- | --- |
| `DELETE`（デフォルト） | `terraform apply` 時に GCP プロジェクトの削除を実行（GCP 側で最大 30 日間の復旧猶予期間付きで保持され、誤削除時も 30 日以内であれば復元可能） | 承認済み PR のマージによる標準クローズ運用 |
| `PREVENT` | Terraform による削除をブロックしエラーで停止 | 特に削除を厳格にブロックしたい環境 |
| `ABANDON` | GCP 側のプロジェクトは残したまま Terraform state からのみ除外 | 手動アーカイブ後に管理対象から外す場合 |

### 安全なクローズフロー

1. 対象プロジェクトのオーナーとデータ退避・依存関係を確認する。
2. Admin UI（または手動）で `projects/catalog.json` の該当プロジェクトを `status: "closed"`、`closed_at`、`close_reason` に更新する PR を作成する。
3. PR 上で自動実行される `terraform plan` の差分（対象プロジェクトの削除予定）を承認者がレビューし、問題なければマージする。
4. マージ後の `terraform apply` により、デフォルトの `deletion_policy = "DELETE"` で GCP プロジェクトが削除状態（シャットダウン）へ移行する。なお、GCP の仕様により削除後 **最大 30 日間** は復旧猶予期間として保持されるため、万が一の誤クローズ時も GCP コンソールまたは `gcloud projects undelete` で復元可能。
