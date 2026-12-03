# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = テンプレート
ptpl-intro = テンプレートはあなたのテキストに追記するだけです。その後、通常どおり変更を確認して保存してください。
ptpl-added = テキストに追加しました。まだ保存されていません。
ptpl-back = すべてのテンプレート
ptpl-missing = このバージョンのバックグラウンドプログラムには、このテンプレートがありません
ptpl-unusable = Headscale で使えないテンプレート: { $count }
ptpl-partial = Headscale では一部しか使えません
ptpl-partial-line = 足りない内容を読む
ptpl-required = 必須
ptpl-optional = 任意
ptpl-add-value = 追加
ptpl-remove = 削除
ptpl-plan = 追加される内容を表示
ptpl-planning = 計算中…
ptpl-noted = すでにテキストにあります
ptpl-broad = これは多すぎるデバイスを指します: { $names }
ptpl-kept = すでにあるもの: { $count }
ptpl-existing = テキストにすでに { $value } があります
ptpl-add-info = これはあなたのテキストを変更するだけです。何も送信も保存もされません。
ptpl-add = テキストに追加

ptpl-category-access = アクセス
ptpl-category-baseline = 基本
ptpl-category-dns = DNS
ptpl-category-exit-nodes = 出口ノード
ptpl-category-funnel = Funnel
ptpl-category-guests = ゲスト
ptpl-category-k8s = Kubernetes
ptpl-category-relays = ピアリレー
ptpl-category-remote-management = リモート管理
ptpl-category-ssh = SSH
ptpl-category-subnets = サブネット
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = 値がありません
ptpl-problem-bad-value = この値は合いません
ptpl-problem-self-without-owner = 「自分のデバイス」には人が必要ですが、タグ付きデバイスには所有者がいません
ptpl-problem-not-on-headscale = Headscale にはありません
ptpl-problem-conflict = この名前にはすでに別のアドレスがあります
ptpl-problem-unwritable = このテキストには追加できません
ptpl-problem-unreadable = 先にテキストを修正してください。現在はポリシーではありません
ptpl-problem-nothing-to-add = 追加するものがありません
ptpl-problem-empty = 空の値
ptpl-problem-not-allowed-here = ここでは使用できません
ptpl-problem-undefined = まだテキストにありません
ptpl-problem-bad-ports = ポートが正しくありません
ptpl-problem-needs-one-port = ポートがちょうど 1 つ必要です
ptpl-problem-unknown-form = 不明な種類の値
ptpl-problem-unknown-autogroup = 不明な autogroup。新しいものかもしれません

ptpl-relay-cannot-relay = スマートフォンとテレビはリレーになれません
ptpl-relay-too-old = Tailscale 1.86 以降が必要です
ptpl-relay-shared = 別の tailnet に属しています

ptpl-here = このコンピューター
ptpl-here-tailsocks-remote = スマートフォンとテレビ、およびこのコンピューターの管理用
ptpl-here-tailsocks-remote-info = 管理対象デバイスの TCP ポート 28115 を開きます。そちらでリモート管理がオンになっている必要があり、それぞれにペアリングが必要です。このコンピューターを管理できるのは、設定でアカウントに対してオンにした場合だけです。

ptpl-download = 新しいテンプレートをダウンロード
ptpl-download-info = クリックしたときだけ行います。テンプレートは { $url } から、このプロファイル自身の接続 (アカウントまたはプロキシ) 経由で取得します。データにすぎず、実行されるものは含まれません。生成されるテキストは、保存前に必ず確認用に表示されます。ダウンロードに失敗しても、内蔵のテンプレートは引き続き使えます。
ptpl-downloading = ダウンロード中…
ptpl-download-failed = ダウンロードできませんでした: { $error }
ptpl-download-when = { $ago } にダウンロード、使用中: { $count }
ptpl-download-done = ダウンロードしました。新規: { $added }、内蔵より新しいもの: { $newer }
ptpl-download-not-kept = プログラムが終了するまでは使えますが、保存できませんでした: { $error }
ptpl-download-skipped = 使用されていません: { $file }。{ $reason }
ptpl-downloaded = ダウンロード済み、バージョン { $version }
