package main

var sampleRequests = []SampleRequest{
	{
		ID:          "bigquery-analytics",
		Label:       "BigQuery分析案件",
		Badge:       "情報充実",
		Description: "社内データ分析基盤の本番/開発プロジェクト申請（ほぼ全項目記載）",
		Text: `お疲れ様です！新規GCPプロジェクトの作成をお願いします。

・プロジェクト名: Marketing DWH Analytics Dev
・プロジェクトID: corp-int-mkt-dwh-dev
・部署: Data & AI
・フォルダ: internal
・環境: dev
・オーナー: suzuki@example.com
・申請者: takahashi@example.com
・コストセンター: CC-2040
・用途: 社内マーケティング施策の効果測定に向けたBigQueryデータマートおよびVertex AI予測モデルの開発
・利用予定API: BigQuery, Cloud Storage, Vertex AI, Cloud Scheduler
・月次予算上限: 8万円
・棚卸し時期: 2027-06-30

よろしくお願いいたします！`,
	},
	{
		ID:          "poc-sandbox",
		Label:       "PoC検証環境",
		Badge:       "例外申請あり",
		Description: "Cloud Run + Cloud SQL を使うPoC環境（外部IP例外の記載あり）",
		Text: `【GCPプロジェクト作成依頼】
社内向けAIチャットボットのPoC検証のため、サンドボックス環境を1つ払い出していただけますでしょうか。

プロジェクト名: Internal Chatbot PoC
部署: Engineering
フォルダ: sandbox
環境: sandbox
オーナー: tanaka@example.com
申請者: yamada@example.com
コストセンター: CC-1055
用途: Cloud Run と Cloud SQL (PostgreSQL)、Secret Manager を使った社内FAQチャットボットの技術検証
月次予算: 30,000円
棚卸し時期: 6ヶ月後

※パートナー環境からの疎通テストのため、一時的に外部IP許可が必要になる見込みです。`,
	},
	{
		ID:          "incomplete-slack",
		Label:       "情報不足のリクエスト例",
		Badge:       "要補完テスト",
		Description: "Slackのざっくりした依頼（未入力・要確認ハイライトの動作確認用）",
		Text: `お世話になってます！
来週から顧客向けWebサービスの本番環境をGCP上に作りたくて、プロジェクトを1つ作ってもらえますか？
とりあえず Cloud Run と Cloud Storage を使う予定です。
申請者: watanabe@example.com
よろしくお願いします〜`,
	},
}
