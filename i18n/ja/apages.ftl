# The admin console: what waits, the logs and the services of a tailnet
apages-span = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}
apages-read = 読み取る

apages-attention = 要対応
apages-attention-read = すべて読み取る
apages-attention-line = デバイス、ユーザー、キー
apages-attention-info = 更新するまで、このページは TailSocks がすでに読み取った一覧のみを使います。15 分以上前の一覧については何も表示しません。キーとサインインは、期限の 7 日前から 7 日後まで表示されます。
apages-not-all = すべてが判明しているわけではないため、他にも対応待ちがある可能性があります。
apages-nothing = 対応待ちのものはありません
apages-parts = 根拠
apages-known = 判明済み

admin-part-devices = デバイス
admin-part-users = ユーザー
admin-part-keys = キー
admin-part-credential = このプロファイルのトークンまたはキー
admin-part-server-keys = サーバーの API キー

admin-unsure-missing = まだ読み取っていません
admin-unsure-old = 古すぎて、現在の対応待ちを判断できません
admin-unsure-partial = この一覧にエントリが欠けています
admin-unsure-failed = 前回は読み取れませんでした
admin-unsure-approval = 一部のエントリは、承認済みかどうか不明です
admin-unsure-routes = 一部のデバイスのルートが不明です
admin-unsure-server = このサーバーはこれらをすべては通知しません
admin-unsure-own-key = このプロファイルがどのキーを使っているか不明です
admin-unsure-expiry = サーバーはキーの期限を通知しません

admin-wait-device-approval = デバイスの承認が必要です
admin-wait-user-approval = ユーザーの承認が必要です
admin-wait-credential-refused = サーバーがこのプロファイルのトークンまたはキーを拒否しています。新しいものを入力してください
admin-wait-credential-expiry = このプロファイルのトークンまたはキー
admin-wait-server-key-expiry = サーバーの API キー
admin-wait-device-expiry = デバイスのサインイン
admin-wait-key-expiry = 認証キー
admin-wait-lock-error = Tailnet Lock がこのデバイスをブロックしています
admin-wait-copied = 複数のコンピューターがこのデバイスのキーを使っています
admin-wait-routes = 承認待ちのルート
admin-wait-update = 新しいバージョンがあります

apages-logs = ログ
apages-audit = 変更
apages-flows = 接続
apages-log-period = 期間
apages-log-read = ログを読み取る
apages-log-info = TailSocks はクリックしたときだけログを読み取り、ディスクには保存しません。一度に最大 1000 件のエントリを新しい順に表示します。ログを読み取れるかどうかは、Tailscale のプランとトークンの権限で決まります。接続ログは、tailnet の設定でオンにしておく必要があります。アドレスはホスト付きでのみ表示され、キーとパスワードは非表示です。
apages-log-range = 読み取った範囲：{ $from } から { $until } まで
apages-log-rest = 期間の一部のみを読み取りました。
apages-log-older = 古いエントリ
apages-log-other = このログは別のフィルターで読み取られました。
apages-log-actor = 実行者
apages-log-actor-info = ログインや名前の一部、または ID。
apages-log-target = 変更されたもの
apages-log-target-info = 名前または ID の一部。
apages-log-event = イベント
apages-log-event-info = 例：NODE.UPDATE または NODE.UPDATE.MACHINE_NAME。
apages-log-time = 時刻
apages-log-property = プロパティ
apages-log-origin = 実行元
apages-log-details = 詳細
apages-log-changes = 変更内容
apages-audit-empty = この期間に変更はありません
apages-flows-empty = この期間に接続はありません
apages-flows-none = エントリはありませんが、トラフィックがなかったという意味ではありません。
apages-flows-off = Tailscale の接続ログは現在オフです。エントリはオンだったときのものです。
apages-flows-unknown = Tailscale の接続ログがオンかどうか、TailSocks には判断できません。
apages-flow-from = 送信元
apages-flow-to = 宛先
apages-flow-device = デバイス
apages-flow-kind = 経路
apages-flow-protocol = プロトコル
apages-flow-traffic = 送受信量

admin-flow-virtual = tailnet 内
admin-flow-subnet = サブネットルーター
admin-flow-exit = エグジットノード
admin-flow-physical = 暗号化パケット

admin-action-login = サインイン
admin-action-logout = サインアウト
admin-action-create = 作成
admin-action-update = 変更
admin-action-delete = 削除
admin-action-cancel = キャンセル
admin-action-revoke = 失効
admin-action-approve = 承認
admin-action-suspend = 一時停止
admin-action-restore = 復元
admin-action-enable = オンにした
admin-action-disable = オフにした
admin-action-accept = 承諾
admin-action-expired = 期限切れ
admin-action-verify = 検証
admin-action-invite = 招待
admin-action-join = 参加
admin-action-leave = 退出
admin-action-resend = 再送信

admin-target-tailnet = Tailnet
admin-target-user = ユーザー
admin-target-group = グループ
admin-target-node = デバイス
admin-target-api-key = キー
admin-target-invite = 招待
admin-target-share = 共有デバイス
admin-target-billing = 請求
admin-target-admin-console = 管理コンソール
admin-target-webhook-endpoint = Webhook
admin-target-failed-request = 失敗したリクエスト

admin-actor-user = ユーザー
admin-actor-node = デバイス
admin-actor-oauth-client = OAuth クライアント
admin-actor-automated-worker = 自動
admin-actor-logstream = ログストリーム
admin-actor-scim = SCIM

admin-origin-admin-console = 管理コンソール
admin-origin-config-api = API
admin-origin-control = コントロールサーバー
admin-origin-identity-provider = ID プロバイダー
admin-origin-node = デバイス
admin-origin-support-request = サポートリクエスト

admin-property-acl = アクセスポリシー
admin-property-acl-tags = タグ
admin-property-address = アドレス
admin-property-allowed-ips = ルート
admin-property-auto-approved-routes = 自動承認されるルート
admin-property-attributes = 属性
admin-property-dns-config = DNS
admin-property-email = メール
admin-property-exit-node = エグジットノード
admin-property-feature = 機能
admin-property-file-sharing = Taildrop
admin-property-https = HTTPS
admin-property-key-expiry = キーの有効期限
admin-property-key-expiry-time = キーの有効期限
admin-property-magic-dns = MagicDNS
admin-property-machine-approval-needed = デバイスの承認
admin-property-machine-auth-needed = デバイスの承認
admin-property-user-approval-required = ユーザーの承認
admin-property-machine-name = 名前
admin-property-max-key-duration = キーの有効期間
admin-property-network-flow-logging = 接続ログ
admin-property-node-share = 共有デバイス
admin-property-tailnet-invite = 招待
admin-property-posture-integration = デバイスチェック
admin-property-user-role = ロール
admin-property-subscribed-events = Webhook イベント
admin-property-secret = シークレット
admin-property-tka = Tailnet Lock

apages-users-all = すべて
apages-ipv4 = IPv4 アドレス
apages-ipv4-info = 100.64.0.0/10 の中で、他に使われていないもの。Tailscale 自身が予約しているものもあります。
apages-reset-name = 名前をリセット
apages-reset-name-info = デバイスの名前は、再びそのホスト名に従います。
admin-do-device-ipv4 = デバイスの IPv4 アドレスを変更
admin-do-device-reset-name = デバイスの名前をリセット
admin-effect-device-ipv4 = このデバイスへの接続が切れます。他のデバイスは新しいアドレスでのみ到達でき、アクセスポリシー内の古いアドレスを使ったルールは適用されなくなります。一部のプログラムは、しばらく古いアドレスを使い続けることがあります。
admin-effect-device-reset-name = デバイスには、再びホスト名から作られた名前が付きます。すでに他のデバイスがその名前を使っている場合、Tailscale は番号を追加します。古い名前を使ったリンクや設定は機能しなくなります。

apages-services = サービス
apages-svc-width = tcp:60000-65535 +99
apages-svc-new = 新しいサービス
apages-svc-new-info = サービスには tailnet 内で独自の名前とアドレスがあり、1 台以上のデバイスが提供できます。誰が到達できるかはアクセスポリシーで決まります。このコンピューターから提供するには、共有サービスのページを使ってください。
apages-svc-name = 名前
apages-svc-name-info = 小文字、数字、- が使えます。「web」は「svc:web」になります。
apages-svc-ports = ポート
apages-svc-ports-info = カンマで区切ります。例：443 または tcp:8000-8010。do-not-validate を指定すると、デバイスは任意のポートを提供できます。
apages-svc-tags-info = カンマで区切ります。アクセスポリシーのルールでこれらのタグを使えます。
apages-svc-display = 表示名
apages-svc-display-info = 64 文字まで。空にもできます。
apages-svc-comment = コメント
apages-svc-comment-info = 200 文字まで。空にもできます。
apages-svc-ip = IPv4 アドレス
apages-svc-ip-info = 空にすると Tailscale が選びます。後からここで変更することはできません。
apages-svc-ips = アドレス
apages-svc-hosts = サービスを提供するデバイス
apages-svc-no-hosts = このサービスを提供するデバイスはありません。
apages-svc-approved = 承認済み
apages-svc-approve = 承認
apages-svc-unapprove = 承認を取り消す
apages-svc-rename = サービス名
apages-svc-rename-info = 古い名前は、全員に対して直ちに使えなくなります。
apages-svc-delete = サービスを削除
apages-svc-delete-info = 誰も到達できなくなります。

admin-do-service-create = サービスを作成
admin-do-service-edit = サービスを変更
admin-do-service-rename = サービスの名前を変更
admin-do-service-delete = サービスを削除
admin-do-service-approve = サービスにデバイスを承認
admin-do-service-unapprove = サービスのデバイスの承認を取り消す

admin-effect-service-create = サービスには tailnet 内で独自の名前とアドレスが付きます。デバイスが提供を開始すると、誰が到達できるかはアクセスポリシーで決まります。
admin-effect-service-edit = これはサービスを提供するすべてのデバイスに適用されます。ポートが変わる場合、それらのデバイスは新しいポートを提供する必要があります。タグを使ったアクセスポリシーのルールの適用が変わることがあります。
admin-effect-service-rename = 古い名前は、全員に対して直ちに使えなくなります。サービスを提供するデバイスと、古い名前を使っているアクセスポリシーのルールも変更が必要です。
admin-effect-service-delete = その名前とアドレスは全員に対して使えなくなります。これは元に戻せず、新しいサービスには別のアドレスが付くことがあります。
admin-effect-service-approve = このデバイスは、サービスへの到達を許可されたすべての人のトラフィックを受け取れるようになります。
admin-effect-service-unapprove = このデバイスには、サービスのトラフィックが届かなくなります。

admin-warn-any-port = そのデバイスは、挙げられたポートだけでなく、任意のポートを提供できます。
admin-warn-hosts = 承認済み、または承認される可能性のあるデバイス：{ $count }
admin-warn-hosts-unsure = どのデバイスが提供しているか不明です。
admin-warn-last-host = これは承認済みの唯一のデバイスです。誰もサービスを使えなくなります。
