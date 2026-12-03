# Messages start with "speed-".
speed-title = 速度と履歴
speed-line = 現在の通信量と、接続の状況
speed-tab = 速度
speed-history = 履歴

# The speed
speed-rx = 受信
speed-tx = 送信
speed-about = 出口ノードを含む他のデバイスとの暗号化された通信を、tailscaled が数えたとおりに表示します。WireGuard 自身のデータも含まれます。tailnet を迂回するもの、キルスイッチがブロックするもの、デバイスへの経路の探索、UDP・IP・リレーのヘッダーは含まれません。
    直接とリレーの両方で送られたものは 2 回数えられます。送信したパケットは、システムが送れなかった場合でも数えられます。tailscaled の UDP ポートに届いたものはすべて受信として数えられる場合があります。このページが開いている間、またはホームのタイルが見えている間のみ測定されます。
speed-exact = { $seconds } 秒間の平均。測定のタイミングにより、最大 { $percent }% の誤差があります。
speed-first = 2 回の測定が必要です
speed-tile = 受信 { $rx }、送信 { $tx }
speed-tile-time = { $seconds } 秒間の平均
speed-unavailable = この tailscaled は通信量を数えません
speed-minute = 直近 1 分間
speed-graph = 直近 1 分間。受信の最大値: { $rx }、送信の最大値: { $tx }
speed-missing = 未測定: { $seconds } 秒
speed-top = 最大: { $speed }
speed-legend = 塗りつぶし: 受信。線: 送信。斜線: 未測定。
speed-last-gap = 直近の欠測: { $reason }

speed-gap-missed = 長時間測定されませんでした
speed-gap-failed = 測定に失敗しました
speed-gap-connection = 接続がありませんでした
speed-gap-layer = バックグラウンドプログラムが接続されていませんでした
speed-gap-restarted = tailscaled が再起動したか、状態が変わりました
speed-gap-clock = コンピューターがスリープしたか、時計が変更されました
speed-gap-inexact = 応答に時間がかかり、正確ではありませんでした
speed-gap-reset = tailscaled がカウントをやり直しました

speed-ways = 直近 1 分間の経路
speed-ways-about = 受信と送信の合計で、測定された時間内のみです。WireGuard のハンドシェイクなどの小さなメッセージも含まれます。帯は、この経路が使われた時間を示します。
speed-way-direct = 直接
speed-way-relay = リレー経由
speed-way-peer = 他のデバイス経由
speed-way-other = その他の経路
speed-way-unused = 未使用

# The history
speed-hours = { $count } 時間
speed-sum = この期間の合計
speed-connected = オンだった時間の { $percent }% で接続
speed-no-breaks = 中断なし
speed-breaks = { $count ->
    [one] 中断 { $count } 回
   *[other] 中断 { $count } 回
}
speed-off = オフでした
speed-nothing = まだ何も監視されていません
speed-since = 監視開始
speed-watched = 最初に確認: { $ago }
speed-gaps = 不明
speed-unwatched = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}間、監視されていませんでした
speed-history-about = 直近 25 時間の履歴で、変更は最大 500 件です。メモリ内にのみあり、バックグラウンドプログラムとともにやり直されるか、時計が戻った場合にもやり直されます。それ以前の時間、スリープ中、tailscaled からの連絡がない時間については何もわかりません。そのような時間は中断として数えられません。
    “それ以前” は、監視を始めた時点ですでにその状態だったことを意味します。バーが高いほど、接続が良好でした。斜線の時間は監視されていませんでした。通信がどの経路を通ったかは、“速度” タブでのみ測定されます。
speed-changes = 変更
speed-more = もっと見る
speed-seen = またはそれ以前
speed-exit = 出口ノード: { $name }
speed-exit-none = 出口ノードなし
speed-exit-gone = なくなったデバイス

speed-kind-connected = 接続済み
speed-kind-blocked = キルスイッチがブロック
speed-kind-trouble = 接続済み（問題あり）
speed-kind-network = ネットワークなし
speed-kind-connecting = 接続中
speed-kind-you = ログインまたは承認が必要でした
speed-kind-disconnected = 切断
speed-kind-stopped = オフ
speed-kind-failed = エラー
speed-kind-unknown = 監視なし
