# Messages start with "nodes-". They are about details of devices, and the
# suggested exit node.

# Rows and details
nodes-seen = { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}前在線
nodes-size = { $amount } { $unit ->
    [b] B
    [kb] kB
    [mb] MB
    [gb] GB
   *[tb] TB
}
nodes-expired = 金鑰已過期
nodes-shared-in = 與你共用
nodes-shared-out = 只能連到你的裝置
nodes-way-direct = 直連
nodes-way-relay = 中繼
nodes-way-peer-relay = 對等中繼
nodes-way-idle = 閒置
nodes-way-unknown = 未知

# Details
nodes-group-way = 連線
nodes-group-addresses = 名稱和位址
nodes-group-owner = 擁有者和存取權
nodes-group-system = 關於裝置
nodes-gone = 這台裝置已不在網路中。
nodes-not-known = 未知
nodes-name = 完整名稱
nodes-state = 狀態
nodes-way = 目前的連線
nodes-received = 已接收
nodes-sent = 已傳送
nodes-addresses = 位址
nodes-owner = 擁有者
nodes-tags = 標籤
nodes-shared = 共用
nodes-key = 金鑰
nodes-key-never = 不會過期
nodes-key-over = 時間已到
nodes-key-in = { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}後到期
nodes-system = 系統
nodes-model = 型號
nodes-program = 程式
nodes-version = Tailscale 版本
nodes-exit-node = 出口節點
nodes-exit-node-offered = 已提供
nodes-id = ID
nodes-way-problem = 不知道目前的連線：{ $reason }
nodes-more-problem = 不知道系統的更多資訊：{ $reason }

# Copy as…
nodes-copy-http = HTTP 位址
nodes-copy-https = HTTPS 位址
nodes-copy-ssh-cmd = 命令提示字元的 SSH 指令
nodes-copy-ssh-powershell = PowerShell 的 SSH 指令
nodes-url-note = 只適用於使用這個帳號代理的程式：SOCKS5 { $proxy }。
nodes-ssh-note = 只會透過這個帳號的代理連線。TailSocks 必須開啟。
nodes-ssh-windows-note = 適用於 Windows 內建的 OpenSSH。只會透過這個帳號的代理連線。TailSocks 必須開啟。
nodes-ssh-missing = 應用程式旁沒有「tailsocks」程式，或其路徑無法使用，所以這是另一個指令。

# The suggested exit node
nodes-suggest = 建議的出口節點
nodes-suggest-ask = 建議
nodes-suggest-hint = 詢問合適的出口節點，但不會選取它。
nodes-suggest-asking = 詢問中…
nodes-suggest-long = 這比平常花費更久…
nodes-suggest-found = 建議：{ $name }
nodes-suggest-nearest = tailscaled 不會說明原因。它通常會選擇中繼最近或位置最近的出口節點。若有多個相同，則隨意選擇其中一個。
nodes-suggest-priority = tailscaled 不會說明原因。在這個網路中，它依控制伺服器提供的優先順序選擇。
nodes-suggest-no-reason = tailscaled 不會說明原因。
nodes-suggest-use = 使用它
nodes-suggest-selected = 已選取 { $name }
nodes-suggest-changed = 已無法再使用 { $name }
nodes-suggest-none = 伺服器沒有建議
nodes-suggest-none-info = 控制伺服器沒有推薦目前可連線的出口節點。並非每個控制伺服器都會推薦出口節點。你仍可以在下方自行選取。
nodes-suggest-not-ready = 尚未測量，請幾秒後再試
nodes-suggest-not-ready-info = tailscaled 尚未測量連線。
nodes-suggest-unavailable = 這個 tailscaled 無法建議出口節點
nodes-suggest-unknown = 應用程式無法理解回應
nodes-suggest-unknown-info = 請更新 TailSocks。
nodes-suggest-failed = 沒有建議：{ $reason }
nodes-suggest-again = 再問一次
