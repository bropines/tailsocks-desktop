# Messages start with "net-". They are about pings, the network test and DNS.

net-title = アカウントのネットワーク
net-now = たった今
net-ago = { $count }{ $unit ->
    [minutes] 分
    [hours] 時間
   *[days] 日
}前
net-ms = { $ms } ms
net-unknown = 不明
net-not-understood = アプリが応答を理解できません
net-stop = 停止
net-stopped = 停止しました
net-again = もう一度測定
net-more = ここに表示されないもの：{ $count }
net-cut = 表示されていないものが他にもあります。
net-tun = これはプロキシモードのアカウントについての項目です。TUN には独自の tailscaled があり、ここでは TUN については何も分かりません。

# Pings to one device
net-ping-title = Ping
net-ping = 今すぐ ping
net-ping-again = もう一度 ping
net-ping-hint = アカウントの tailscaled が、経路を見つけるために自動で行うのと同じ ping を 5 回送信します。デバイスが応答するかどうか、またその経路が分かります。プログラムは別の経路を使うことがあります。「停止」を押すと、それ以上送信しません。各 ping は最大 5 秒待ちます。Mullvad のエグジットノードは応答できません。
net-ping-try = ping { $n } / { $count }
net-ping-none = { $count ->
    [one] ping に応答なし
   *[other] { $count } 回の ping に応答なし
}
net-ping-some = 応答：{ $answered } / { $count }
net-ping-silent = 応答なし
net-ping-impossible = ping に応答できません
net-ping-failed = 失敗：{ $reason }
net-way-direct = 直接、{ $addr }
net-way-relay = リレー { $addr } 経由
net-way-peer-relay = ピアリレー経由、{ $addr }
net-way-unknown = 経路は不明です

# Pings to all exit nodes
net-all = レイテンシ
net-all-start = すべてに ping
net-all-again = すべてにもう一度 ping
net-all-hint = 下に表示されているエグジットノードのうち最大 50 件を、4 件ずつ同時にテストします。どれを対象にするかは検索で決まります。このページを開いている間のみ実行され、どれも選択されません。オンラインのものだけがテストされます。Mullvad のエグジットノードは ping に応答できません。「おすすめ」はこれらを比較します。時間が短いことは、エグジットノードのインターネットの速さを示すものではありません。
net-all-none = どれも ping に応答できません
net-all-tested = テスト済み：{ $n } / { $count }
net-all-fastest = 最速：{ $name }、{ $time }
net-all-silent = どれも応答しませんでした
net-all-sort = 速い順
net-all-this = 最速
net-all-no-answer = 応答なし
net-all-failed = 失敗

# The network test
net-check = ネットワークテスト
net-measure = 今すぐ測定
net-check-hint = アカウントの tailscaled が、自動で時々行うのと同じように、今すぐネットワークを測定します。コントロールサーバーのリレーサーバーとルーターに通常の方法で問い合わせます。コントロールサーバー用のプロキシとキルスイッチは変更されません。この問い合わせがエグジットノードを経由することはありません。リレーには、いつものようにこのコンピューターのアドレスが見えます。
net-measured = 測定：{ $ago }
net-no-relays = コントロールサーバーがリレーを提供していないため、何も測定できません
net-no-report = tailscaled から時間内に報告がありませんでした。ネットワークに接続されていますか？
net-connection = 接続
net-works = 正常
net-works-not = 動作していません
net-udp = UDP
net-udp-blocked = ブロック中：デバイスにはリレー経由でのみ到達します
net-udp-hint = 他のデバイスへの直接接続には UDP が必要です。
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = システムでオフになっています
net-ip-hint = アドレスは、リレーから見えるこのコンピューターのグローバルアドレスです。エグジットノードのものではありません。
net-nat = NAT
net-nat-easy = 簡単：通常は直接接続が可能です
net-nat-hard = 困難：直接接続できないことがよくあります
net-nat-hint = NAT が困難な場合、ルーターは宛先ごとに異なるポートを使います。ルーターのポートマッピングが役立つことがあります。
net-mapping = ポートマッピング
net-mapping-none = ルーターは提供していません
net-mapping-hint = これがあると、ルーターは他のデバイスの直接接続を許可します。これはルーターが提供しているものを示すもので、現在ポートが開いているという意味ではありません。
net-mtu = MTU
net-mtu-fine = { $mtu }、{ $needed } に対して十分
net-mtu-small = { $mtu } は小さすぎます。{ $needed } が必要です
net-mtu-hint = インターネットに繋がるインターフェースの最大パケットサイズです。小さすぎると、直接接続で大きなパケットが失われることがあります：小さなリクエストは動作しますが、大きな応答が届きません。リレーは影響を受けません。原因は別の VPN や仮想マシンかもしれません。
net-portal = ネットワークのサインインページ
net-portal-off = 検索していません
net-portal-hint = ホテルやカフェにはよくこのようなページ（キャプティブポータル）があります。その検索では、コントロールサーバー用プロキシを迂回して、Tailscale のサーバーに直接問い合わせることになります。そのため、TailSocks はこの機能なしでビルドされています。
net-relays = リレー：{ $count }
net-relay-home = ホーム
net-relay-unmeasured = 今回は測定していません
net-relays-hint = tailscaled がすべてのリレーを測定するのは 5 分ごとだけです。

# DNS
net-dns = DNS
net-dns-network = 100.100.100.100 に問い合わせるプログラム向け
net-dns-state = ネットワークの DNS
net-dns-settings = DNS 設定
net-dns-on = オン
net-dns-none = なし
net-dns-off = ここでは使用していません
net-dns-off-line = ネットワークの DNS をオフにしています
net-dns-off-hint = 影響を受けるのは 100.100.100.100 のみです。プロキシが調べる名前は、これに依存しません。このカードの残りは、コントロールサーバーから送られた内容です。
net-dns-magic = MagicDNS
net-dns-magic-off = このネットワークではオフ
net-dns-magic-hint = tailscaled がデバイスの名前を自身で把握しており、サーバーには問い合わせません。
net-dns-servers = DNS サーバー
net-dns-servers-hint = それ以外のすべての名前用です。エグジットノードがある場合は、通常そのノードに問い合わせます。
net-dns-with-exit = { $addr }（エグジットノード使用時も）
net-dns-search = 検索ドメイン
net-dns-records = サーバーからの追加の名前
net-dns-routes = ドメイン専用のサーバー
net-dns-routes-hint = このドメインの名前には、これらのサーバーに問い合わせます。エグジットノードがある場合、通常は使われません。
net-dns-route-none = tailscaled が把握している名前のみ
net-dns-proxies = アカウントのプロキシ
net-dns-proxies-row = ネットワーク外の名前
net-dns-proxies-hint = SOCKS5 と HTTP のプロキシは、デバイスの名前とコントロールサーバーからの追加の名前を知っています。それ以外はここに示す方法で引き、このコンピューターの DNS は使いません。プログラムがプロキシを使う前に自分で名前を引く場合、これは当てはまりません。
net-dns-proxies-tailscaled = 上と同じ Tailscale DNS：スプリット DNS、出口ノードの DNS、または上のサーバー。なければ { $servers }。このコンピューターの DNS は使いません。
net-dns-proxies-doh = DNS-over-HTTPS サーバー { $server }。出口ノードがあればそれを経由します。ネットワークの名前は引き続き Tailscale DNS が解決します。
net-dns-proxies-system = このコンピューター自身の DNS
net-dns-proxies-exit = エグジットノード、なければ { $servers } をその経由で。キルスイッチは設定でさらに許可することがあります。
net-dns-proxies-either = エグジットノード、または提供していない場合はこのコンピューター自身の DNS
net-dns-lookup = 名前を調べる
net-dns-name = 名前
net-dns-kind = 種類
net-dns-result = 結果
net-dns-look-up = 調べる
net-dns-lookup-hint = 100.100.100.100 に問い合わせるプログラムと同様に、tailscaled のリゾルバーに問い合わせます。同じサーバー、バックアップ、キルスイッチが適用されます。アカウントのプロキシは別の方法で名前を調べるため、異なる結果になることがあります。保護されたエグジットノードの外にある DNS サーバーに名前が見える可能性がある場合は、事前に確認します。
net-dns-empty = この種類のレコードはありません
net-dns-found = レコード：{ $count }
net-dns-no-name = そのような名前はありません
net-dns-error = 応答はエラーです：{ $code }
net-dns-answer = 応答
net-dns-ttl = 有効期間 { $seconds } 秒
net-dns-asked = この名前のサーバー
net-dns-asked-hint = tailscaled は、そのうちどれが応答したかを通知しません。名前を自身で把握していたか、バックアップの DNS に問い合わせた可能性があります。
net-dns-question = この名前を調べますか？
net-dns-question-text = まだ何も送信されていません。名前「{ $name }」が、保護されたエグジットノードの外にある DNS サーバーに見える可能性があります：
net-dns-question-long = それらのサーバーと経路上のネットワークに、名前とこのコンピューターのアドレスが見えます。このページを離れるか、アカウントのエグジットノードや保護が変わるまでは、同じ理由では再確認しません。
net-dns-question-yes = 調べる
net-dns-question-no = キャンセル
net-dns-leaves-no_exit_node = エグジットノードが選択されていないため、ネットワークの DNS サーバーまたはバックアップに直接問い合わせる可能性があります。
net-dns-leaves-no_kill_switch = キルスイッチがオフのため、名前がエグジットノードを迂回する可能性があります。
net-dns-leaves-direct_dns = エグジットノードが見つけられない場合、キルスイッチは公開名を直接調べることを許可することがあります。その場合、バックアップの DNS サーバーに問い合わせます。
net-dns-leaves-networks = キルスイッチは、一部のネットワークがエグジットノードを迂回することを許可しています。そこにある DNS サーバーに直接問い合わせる可能性があります。
net-dns-leaves-other = 別の理由：{ $reason }
