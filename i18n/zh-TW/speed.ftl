# Messages start with "speed-".
speed-title = 速度與記錄
speed-line = 目前的流量，以及連線狀況
speed-tab = 速度
speed-history = 記錄

# The speed
speed-rx = 接收
speed-tx = 傳送
speed-about = 與其他裝置（包括出口節點）之間的加密流量，依 tailscaled 的計算方式。包含 WireGuard 自身的資料。繞過 tailnet 的流量、終止開關封鎖的流量、尋找通往裝置路徑的過程，以及 UDP、IP 與中繼的標頭都不計入。
    同時直接傳送又經由中繼傳送的內容會算兩次。已送出的封包即使系統無法傳送也會計入。任何到達 tailscaled UDP 連接埠的內容都可能計為已接收。只有在此頁面開啟，或首頁上的圖塊可見時才會測量。
speed-exact = 為 { $seconds } 秒內的平均值。由於測量時間的關係，誤差可能高達 { $percent }%。
speed-first = 需要兩次測量
speed-tile = 進 { $rx }，出 { $tx }
speed-tile-time = { $seconds } 秒內的平均值
speed-unavailable = 此 tailscaled 不計算流量
speed-minute = 最近一分鐘
speed-graph = 最近一分鐘。接收最高：{ $rx }，傳送最高：{ $tx }
speed-missing = 未測量：{ $seconds } 秒
speed-top = 峰值：{ $speed }
speed-legend = 填滿：接收。線條：傳送。斜線：未測量。
speed-last-gap = 最後一次空白：{ $reason }

speed-gap-missed = 太久沒有測量
speed-gap-failed = 有一次測量失敗
speed-gap-connection = 沒有連線
speed-gap-layer = 背景程式未連線
speed-gap-restarted = tailscaled 已重新啟動，或它的狀態已改變
speed-gap-clock = 電腦曾休眠，或它的時鐘已變更
speed-gap-inexact = 回應耗時過長，無法精確
speed-gap-reset = tailscaled 重新開始計算

speed-ways = 最近一分鐘的路徑
speed-ways-about = 接收與傳送合計，僅限已測量的時間。WireGuard 的交握與其他小型訊息也會計入。長條顯示此路徑的使用時間。
speed-way-direct = 直接
speed-way-relay = 經由中繼
speed-way-peer = 經由其他裝置
speed-way-other = 其他路徑
speed-way-unused = 未使用

# The history
speed-hours = { $count } 小時
speed-sum = 這段期間
speed-connected = 開啟期間有 { $percent }% 的時間已連線
speed-no-breaks = 沒有中斷
speed-breaks = { $count ->
    [one] 中斷 { $count } 次
   *[other] 中斷 { $count } 次
}
speed-off = 曾關閉
speed-nothing = 尚未監看任何內容
speed-since = 監看起始時間
speed-watched = 首次看到於 { $ago }
speed-gaps = 未知
speed-unwatched = 無人監看達 { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}
speed-history-about = 最近 25 小時的記錄，最多 500 筆變更。它只存在於記憶體中，並會隨背景程式重新開始，或在時鐘倒退時重新開始。對於更早的時間、休眠期間，或沒有 tailscaled 消息的時刻，一概不知道。這類時間不算作中斷。
    「或更早」表示在開始監看時就已經是那樣。長條越高，連線越好。斜線的時間沒有被監看。流量走哪條路徑只在「速度」分頁中測量。
speed-changes = 變更
speed-more = 更多
speed-seen = 或更早
speed-exit = 出口節點：{ $name }
speed-exit-none = 無出口節點
speed-exit-gone = 已不存在的裝置

speed-kind-connected = 已連線
speed-kind-blocked = 終止開關已封鎖
speed-kind-trouble = 已連線，但有問題
speed-kind-network = 沒有網路
speed-kind-connecting = 連線中
speed-kind-you = 需要登入或核准
speed-kind-disconnected = 已中斷連線
speed-kind-stopped = 已關閉
speed-kind-failed = 錯誤
speed-kind-unknown = 無人監看
