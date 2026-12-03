# Messages start with "devices-".

# The account of both screens
devices-unknown = アカウントはまだ不明です。
devices-outdated = これは最後に確認できた状態です。古い可能性があります。
devices-open-accounts = アカウントを開く
devices-account-stopped = アカウント “{ $name }” はオフです。デバイスを表示するにはオンにしてください。
devices-account-waiting = アカウント “{ $name }” は動作していません。再び起動されます。
devices-account-failed = アカウント “{ $name }” を起動できませんでした。
devices-account-connecting = アカウント “{ $name }” は接続中です…
devices-account-loading = “{ $name }” のデバイスを読み込み中…
devices-account-login = アカウント “{ $name }” はログインしていません。
devices-account-approval = このデバイスは “{ $name }” の tailnet の管理者による承認が必要です。
devices-account-off = アカウント “{ $name }” は切断されています。デバイスを表示するには接続してください。
devices-account-other = アカウント “{ $name }” は接続されていません。状態: { $state }。

# Both lists
devices-search = 名前、アドレス、システムで検索
devices-online = オンライン
devices-offline = オフライン
devices-state-unknown = 不明
devices-was-online = オンラインでした
devices-was-offline = オフラインでした
devices-not-found = 見つかりませんでした
devices-clear = 検索をクリア
devices-elsewhere = 他のフィルター: { $count }
devices-show-elsewhere = 表示
devices-filter = フィルター
devices-more = その他
devices-search-short = 検索
devices-choose = デバイスを選択
devices-kind-all = すべて
devices-kind-online = オンライン
devices-kind-mine = 自分の
devices-kind-shared = 共有
devices-kind-tagged = タグあり
devices-kind-mullvad = Mullvad
devices-kind-own = 自分用

# Devices
devices-this = このデバイス
devices-expired = キーが期限切れ
devices-sort-state = オンライン優先
devices-sort-name = 名前順
devices-empty = 他のデバイスは表示されていません
devices-copy = コピー
devices-copy-name = 名前
devices-copy-full-name = フルネーム
devices-copy-ipv4 = IPv4 アドレス
devices-copy-ipv6 = IPv6 アドレス
devices-copy-ssh = SSH コマンド
devices-ssh-nc = このアカウントのプロキシ経由で接続し、nc が必要です（Linux では OpenBSD 版）。
devices-ssh-windows = ssh がこのアカウントのプロキシを使うよう設定されている場合のみ動作します: SOCKS5 { $proxy }。

# The page of one device. A reason is the end of the sentences that use it.
devices-of-account = アカウント “{ $name }”
devices-send = ファイルを送信…
devices-send-not = ファイルを送信できません: { $reason }
devices-use-as-exit = 出口ノードとして使用
devices-use-as-exit-not = 出口ノードとして使用できません: { $reason }
devices-exit-this = 出口ノードとして選択済み
devices-open-exit-nodes = 出口ノードを開く
devices-reason-not-current = TailSocks のバックグラウンドプログラムが応答していません
devices-reason-offline = オフラインです
devices-reason-busy = このアカウントの出口ノードがすでに変更中です
devices-reason-no-id = ID がありません

# Exit nodes. What begins with "devices-kill-" is the short line for the
# message of the settings with the same end.
devices-kill = キルスイッチ
devices-kill-dns = DNS
devices-kill-off = オフ: 通信が出口ノードを迂回できます
devices-kill-not-running = 動作していません: 現在は何も保護していません
devices-kill-unknown = 現在動作しているかは不明です
devices-kill-no-exit = オンですが出口ノードがありません: 通信が直接出る可能性があります
devices-kill-ready = オン。ブロックは報告されていません
devices-kill-blocking = 接続をブロック中: 出口ノード経由のルートがありません
devices-kill-direct-dns = 名前が直接問い合わせられました
devices-exit-now = 出口ノード
devices-exit-no-kill = キルスイッチがオフです。出口ノードが動作しない場合、このアカウントのプロキシ経由の接続が直接出る可能性があります。
devices-exit-last = 最後に確認した選択: { $name }
devices-exit-was = 最後に確認した選択
devices-exit-proxy = プロキシモードでは、出口ノードはこのアカウントのプロキシを使うプログラムにのみ適用されます。
devices-exit-none = 出口ノードなし
devices-exit-selected = 選択中: { $name }
devices-exit-selected-none = 出口ノードは選択されていません
devices-exit-switching = { $name } に切り替え中…
devices-exit-turning-off = 出口ノードをオフにしています…
devices-exit-failed = { $name } に切り替えられませんでした: { $reason }
devices-exit-none-failed = 出口ノードをオフにできませんでした: { $reason }
devices-exit-not-reported = TailSocks は変更を受け付けましたが、別の選択がまだ有効です。
devices-exit-close = 閉じる
devices-exit-unavailable = 選択した出口ノードは利用できません
devices-exit-offline = { $name } はオフラインです。
devices-exit-not-offered = { $name } は出口ノードを提供していません。
devices-exit-missing = このアカウントには ID { $name } のデバイスが見えません。
devices-exit-choose = 下から別のものを選ぶか、オフにしてください。
devices-exit-empty = 出口ノードを提供しているデバイスはありません
devices-exit-empty-why = デバイスが提供し、管理者が許可する必要があります。
