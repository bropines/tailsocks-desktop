# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = 最終確認：{ $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}前
nodes-size = { $amount } { $unit ->
    [b] B
    [kb] kB
    [mb] MB
    [gb] GB
   *[tb] TB
}
nodes-expired = キーの期限切れ
nodes-shared-in = あなたに共有されています
nodes-shared-out = あなたのデバイスにのみ接続できます
nodes-way-direct = 直接
nodes-way-relay = リレー
nodes-way-peer-relay = ピアリレー
nodes-way-idle = アイドル
nodes-way-unknown = 不明

# Details
nodes-group-way = 接続
nodes-group-addresses = 名前とアドレス
nodes-group-owner = 所有者とアクセス
nodes-group-system = デバイスについて
nodes-gone = このデバイスはもうネットワークにありません。
nodes-not-known = 不明
nodes-name = 完全な名前
nodes-state = 状態
nodes-way = 現在の接続
nodes-received = 受信
nodes-sent = 送信
nodes-addresses = アドレス
nodes-owner = 所有者
nodes-tags = タグ
nodes-shared = 共有
nodes-key = キー
nodes-key-never = 無期限
nodes-key-over = 期限切れ
nodes-key-in = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}後に期限切れ
nodes-system = システム
nodes-model = モデル
nodes-program = プログラム
nodes-version = Tailscale のバージョン
nodes-exit-node = エグジットノード
nodes-exit-node-offered = 提供中
nodes-id = ID
nodes-way-problem = 現在の接続は不明です：{ $reason }
nodes-more-problem = システムの詳細は不明です：{ $reason }

# Copy as…
nodes-copy-http = HTTP アドレス
nodes-copy-https = HTTPS アドレス
nodes-copy-ssh-cmd = コマンドプロンプト用の SSH コマンド
nodes-copy-ssh-powershell = PowerShell 用の SSH コマンド
nodes-url-note = このアカウントのプロキシを使うプログラムでのみ機能します：SOCKS5 { $proxy }。
nodes-ssh-note = このアカウントのプロキシ経由でのみ接続します。TailSocks がオンである必要があります。
nodes-ssh-windows-note = Windows 付属の OpenSSH 用です。このアカウントのプロキシ経由でのみ接続します。TailSocks がオンである必要があります。
nodes-ssh-missing = アプリの隣に「tailsocks」プログラムがないか、そのパスが使用できないため、別のコマンドになっています。

# The suggested exit node
nodes-suggest = おすすめのエグジットノード
nodes-suggest-ask = おすすめを表示
nodes-suggest-hint = 良いエグジットノードを問い合わせますが、選択はしません。
nodes-suggest-asking = 問い合わせ中…
nodes-suggest-long = いつもより時間がかかっています…
nodes-suggest-found = おすすめ：{ $name }
nodes-suggest-nearest = tailscaled は理由を通知しません。通常は、最寄りのリレーまたは最寄りの場所にあるエグジットノードを選びます。複数が同等の場合は、そのうちのどれかを選びます。
nodes-suggest-priority = tailscaled は理由を通知しません。このネットワークでは、コントロールサーバーからの優先度で選びます。
nodes-suggest-no-reason = tailscaled は理由を通知しません。
nodes-suggest-use = 使用する
nodes-suggest-selected = { $name } はすでに選択されています
nodes-suggest-changed = { $name } は使用できなくなりました
nodes-suggest-none = サーバーはおすすめを提示しません
nodes-suggest-none-info = コントロールサーバーは、現在到達できるエグジットノードを推奨していません。すべてのコントロールサーバーがエグジットノードを推奨するわけではありません。下から選択することもできます。
nodes-suggest-not-ready = まだ測定していません。数秒後にもう一度お試しください
nodes-suggest-not-ready-info = tailscaled はまだ接続を測定していません。
nodes-suggest-unavailable = この tailscaled はエグジットノードをおすすめできません
nodes-suggest-unknown = アプリが応答を理解できません
nodes-suggest-unknown-info = TailSocks を更新してください。
nodes-suggest-failed = おすすめなし：{ $reason }
nodes-suggest-again = もう一度問い合わせる
