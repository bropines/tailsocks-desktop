# Messages start with "tmap-". They are about the map of the tailnet.

tmap-open = Tailnet 地圖
tmap-open-line = 依連線與角色分類的裝置
tmap-title = Tailnet 地圖
tmap-info = 本裝置位於中間。圓環表示流量如何到達每台裝置：直連、經由中繼、在線但路徑尚未檢查和離線。
    標記含義：小而暗的點表示離線，實心灰點表示在線但路徑尚未檢查，綠點表示直連，帶圓環的藍點表示經由中繼（懸停可查看中繼），帶圓環的強調色點是本裝置。點旁的小方塊是正在使用的出口節點，小菱形是子網路由器。
    裝置是直連還是經由中繼，只有在有流量送往它之後才能知道。「檢查路徑」會傳送幾個 ping，之後標記顯示 tailscaled 回報的結果。
    線條越粗，流量越快。速度是兩次回應之間的平均值。顯示虛線表示不知道，例如在新的 WireGuard 交握之後：此時位元組可能被重新計算。這類裝置也會留在「目前有流量」中。
    拖曳地圖即可移動。滾輪、Ctrl 加滾輪、雙指縮放與按鈕可縮放。使用鍵盤：方向鍵移動，加號與減號縮放，0 顯示全部。
    「+N」表示沒有空間顯示的裝置。點擊它可查看清單，或放大地圖。
    清單中有相同的裝置，以及子網路路由器和它們的路由。

tmap-view-map = 地圖
tmap-view-list = 清單
tmap-view-routes = 路由
tmap-group-route = 路由
tmap-hub-derp = DERP 中繼 { $name }
tmap-hub-peer = 其他裝置的中繼，{ $name }
tmap-hub-others = 經由其他中繼
tmap-hub-heard = { $title }，{ $count ->
    [one] { $count } 台裝置
   *[other] { $count } 台裝置
}。開啟依中繼分類的裝置清單。
tmap-zoom-in = 放大
tmap-zoom-out = 縮小
tmap-zoom-home = 顯示全部

tmap-online-only = 僅限在線
tmap-owner-all = 所有擁有者
tmap-owner-mine = 我的
tmap-owner-name = 擁有者：{ $owner }
tmap-tag-all = 所有標籤
tmap-tag-name = 標籤：{ $tag }
tmap-ring-only = 僅 { $ring }：顯示全部
tmap-showing = 顯示 { $count } / { $of } 台裝置
tmap-group-by = 分組依據：{ $by }
tmap-group-way = 連線
tmap-group-role = 角色
tmap-group-owner = 擁有者
tmap-group-system = 系統
tmap-group-state = 狀態
tmap-state-used = 已選定路徑
tmap-search = 名稱、位址或系統
tmap-more = 更多篩選條件
tmap-more-count = 篩選條件：{ $count }
tmap-more-path = 路徑
tmap-busy = 目前有流量
tmap-speed-unknown = 目前不知道速度
tmap-speed-none = 沒有流量
tmap-path-relay = 經由 DERP
tmap-path-peer = 經由其他裝置
tmap-os-other = 其他或未知

tmap-ring-direct = 直連
tmap-ring-relay = 中繼
tmap-ring-unknown = 在線，路徑尚未檢查
tmap-ring-offline = 離線
tmap-ring-stale = 未知
tmap-legend = { $ring }：{ $count }
tmap-map-name = 有 { $count } 台裝置的 Tailnet 地圖，本裝置也在其中。{ $summary }。方向鍵可移動，加號與減號可縮放，0 顯示全部。清單中有相同的裝置。

tmap-this = 本裝置
tmap-node-name = { $name }，{ $ring }
tmap-group-more = +{ $count }
tmap-group-name = 另外 { $count } 台裝置，{ $ring }。開啟它們的清單。

tmap-role-routers = 子網路路由器
tmap-role-exits = 出口節點
tmap-role-others = 其他裝置
tmap-role-router = 子網路路由器
tmap-role-exit = 出口節點
tmap-routes-line = 路由：{ $routes }
tmap-routes-unknown = 目前不知道哪些裝置是子網路路由器，因此它們沒有自己的群組。

tmap-expanded = 展開
tmap-collapsed = 收合
tmap-group-heard = { $title }，{ $count } 台裝置，{ $state }

tmap-places-failed = 無法查詢路由與位置：{ $reason }
tmap-retry = 重試

tmap-empty = 沒有符合的裝置
tmap-empty-line = 這些篩選條件下沒有任何裝置。
tmap-clear = 清除篩選條件

tmap-check = 檢查路徑
tmap-check-stop = 停止
tmap-check-progress = 正在檢查：{ $n } / { $count }
tmap-check-done = { $count } 台裝置中有 { $n } 台回應。標記跟隨 tailscaled 的狀態，該狀態每隔幾秒重新讀取。
tmap-check-blocked = 只有在本裝置擁有 tailnet 的目前資訊時才能檢查路徑。
tmap-check-info = tailscaled 只有在有流量送往裝置之後，才知道它是直連還是經由中繼。此操作會向在線裝置分批傳送幾個 ping，之後標記顯示 tailscaled 回報的結果。沒有回應的裝置保持「未檢查」：不做任何猜測。
tmap-badge-exit-used = 正在使用的出口節點
tmap-card-ips = 位址：{ $value }
tmap-card-os = 系統：{ $value }
tmap-card-path = 路徑：{ $value }
tmap-card-seen = 最後在線：{ $value }
tmap-card-role = 角色：{ $value }
tmap-card-ping-result = Ping：{ $value }
tmap-card-copy = 複製 IP
tmap-card-ping = Ping
tmap-card-open = 開啟裝置頁面
tmap-card-close = 關閉
tmap-card-empty = 點擊裝置即可查看其卡片。
