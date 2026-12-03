# Messages start with "tmap-". They are about the map of the tailnet.

tmap-open = Tailnet マップ
tmap-open-line = 接続方法と役割別のデバイス
tmap-title = Tailnet マップ
tmap-info = このデバイスが真ん中にあります。輪は各デバイスへの通信経路を示します: 直接、リレー経由、オンラインで経路が未確認、オフライン。
    マークの意味: 小さく薄い点はオフライン、塗りつぶした灰色の点は経路が未確認のオンライン、緑の点は直接、輪のある青い点はリレー経由（ポインターを重ねるとリレーが分かります）、アクセント色で輪のある点はこのデバイスです。点の脇の小さな四角は使用中の出口ノード、小さなひし形はサブネットルーターです。
    直接かリレー経由かは、そのデバイスへ通信が流れた後でしか分かりません。「経路を確認」は ping を数回送り、マークは tailscaled の報告を表示します。
    線が太いほど通信が速いことを表します。速度は 2 回の応答の間の平均です。破線は不明で、たとえば WireGuard の新しいハンドシェイクの後には、バイト数がカウントし直された可能性があります。そのようなデバイスは “現在通信あり” にも残ります。
    マップをドラッグして移動します。ホイール、Ctrl とホイール、ピンチ、ボタンでズームします。キーボードでは、矢印キーで移動、プラスとマイナスでズーム、0 ですべてを表示します。
    “+N” は、スペースがないデバイスです。クリックすると一覧が表示されます。または拡大してください。
    一覧には同じデバイスが、サブネットルーターとそのルートとともに表示されます。

tmap-view-map = マップ
tmap-view-list = 一覧
tmap-view-routes = ルート
tmap-group-route = ルート
tmap-hub-derp = DERP リレー { $name }
tmap-hub-peer = 別のデバイスのリレー、{ $name }
tmap-hub-others = その他のリレー経由
tmap-hub-heard = { $title }、{ $count ->
    [one] { $count } 台のデバイス
   *[other] { $count } 台のデバイス
}。リレー別のデバイス一覧を開きます。
tmap-zoom-in = 拡大
tmap-zoom-out = 縮小
tmap-zoom-home = すべてを表示

tmap-online-only = オンラインのみ
tmap-owner-all = すべての所有者
tmap-owner-mine = 自分の
tmap-owner-name = 所有者: { $owner }
tmap-tag-all = すべてのタグ
tmap-tag-name = タグ: { $tag }
tmap-ring-only = { $ring } のみ: すべて表示
tmap-showing = { $of } 台中 { $count } 台を表示
tmap-group-by = グループ化: { $by }
tmap-group-way = 接続
tmap-group-role = 役割
tmap-group-owner = 所有者
tmap-group-system = システム
tmap-group-state = 状態
tmap-state-used = 経路が選択済み
tmap-search = 名前、アドレス、システム
tmap-more = その他のフィルター
tmap-more-count = フィルター: { $count }
tmap-more-path = 経路
tmap-busy = 現在通信あり
tmap-speed-unknown = 現在、速度は不明です
tmap-speed-none = 通信なし
tmap-path-relay = DERP 経由
tmap-path-peer = 他のデバイス経由
tmap-os-other = その他または不明

tmap-ring-direct = 直接
tmap-ring-relay = リレー
tmap-ring-unknown = オンライン、経路は未確認
tmap-ring-offline = オフライン
tmap-ring-stale = 不明
tmap-legend = { $ring }: { $count }
tmap-map-name = このデバイスを含む { $count } 台のデバイスの Tailnet マップ。{ $summary }。矢印キーで移動、プラスとマイナスでズーム、0 ですべてを表示します。一覧には同じデバイスがあります。

tmap-this = このデバイス
tmap-node-name = { $name }、{ $ring }
tmap-group-more = +{ $count }
tmap-group-name = 他 { $count } 台のデバイス、{ $ring }。その一覧を開きます。

tmap-role-routers = サブネットルーター
tmap-role-exits = 出口ノード
tmap-role-others = その他のデバイス
tmap-role-router = サブネットルーター
tmap-role-exit = 出口ノード
tmap-routes-line = ルート: { $routes }
tmap-routes-unknown = どのデバイスがサブネットルーターかは現在不明なため、専用のグループには入っていません。

tmap-expanded = 展開
tmap-collapsed = 折りたたみ
tmap-group-heard = { $title }、{ $count } 台のデバイス、{ $state }

tmap-places-failed = ルートと場所を問い合わせられませんでした: { $reason }
tmap-retry = 再試行

tmap-empty = 該当するデバイスがありません
tmap-empty-line = フィルターに合うデバイスがありません。
tmap-clear = フィルターをクリア

tmap-check = 経路を確認
tmap-check-stop = 停止
tmap-check-progress = 確認中: { $n } / { $count }
tmap-check-done = { $count } 台中 { $n } 台が応答しました。マークは tailscaled の状態に従い、数秒ごとに読み直されます。
tmap-check-blocked = このデバイスが tailnet の最新情報を持っているときだけ、経路を確認できます。
tmap-check-info = tailscaled は、デバイスへ直接つながっているかリレー経由かを、通信が流れた後でしか把握できません。これはオンラインのデバイスに ping を少しずつ送ります。その後、マークは tailscaled の報告を表示します。応答しないデバイスは「未確認」のままで、推測はしません。
tmap-badge-exit-used = 使用中の出口ノード
tmap-card-ips = アドレス: { $value }
tmap-card-os = OS: { $value }
tmap-card-path = 経路: { $value }
tmap-card-seen = 最終確認: { $value }
tmap-card-role = 役割: { $value }
tmap-card-ping-result = Ping: { $value }
tmap-card-copy = IP をコピー
tmap-card-ping = Ping
tmap-card-open = デバイスのページを開く
tmap-card-close = 閉じる
tmap-card-empty = デバイスをクリックするとカードが表示されます。
