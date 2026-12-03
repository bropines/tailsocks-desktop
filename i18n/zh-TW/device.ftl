# Messages start with "device-". They are about more details of a device, its
# QR codes, and whose an address is.

# Details
device-ago = { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}前
device-group-can = 功能
device-relay = 主中繼
device-relay-hint = 這是裝置預設使用其中繼的地區。「目前連線」會顯示實際使用的是哪個。
device-handshake = 最後交握
device-write = 最後傳送
device-routes = 子網路
device-peer-api = PeerAPI
device-peer-api-hint = 裝置之間會使用它，例如用於 Taildrop。
device-services = 服務
device-services-hint = 這些是可能有網頁的 TCP 連接埠。裝置會自行回報它們與程式的名稱，而且只有部分 tailnet 會收集。連接埠可能對你是關閉的。
device-user = 使用者
device-created = 加入時間
device-node-key = 公開金鑰
device-taildrop = Taildrop
device-taildrop-yes = 可接收檔案
device-ssh = Tailscale SSH
device-ssh-yes = 在該裝置上執行中
device-ssh-hint = 這是裝置自行回報的。你能否連線取決於 tailnet 的規則。
device-capabilities = 功能旗標
device-capabilities-hint = 這些是控制伺服器賦予此裝置的項目名稱。
device-grants = 對此裝置的存取權
device-grants-hint = 這些是 tailnet 的規則讓該裝置在這裡能做的事項名稱，例如在這台電腦上的程式中。它們不會說明對它開放了哪些連接埠。

# QR codes
device-qr = QR 碼
device-qr-service = 連接埠 { $port } 上的服務
device-qr-where = 只適用於能在 tailnet 中連到這台裝置的裝置
device-qr-too-long = 這段文字對這裡的 QR 碼來說太長了。請改為複製。
device-qr-show = 顯示
device-qr-hint = 供另一台裝置的相機使用。代碼在這裡產生，而且只含這個位址。
device-qr-internet = 網際網路上的所有人都能開啟這個位址
device-qr-tailnet = 若規則允許，tailnet 中的裝置能開啟這個位址

# Whose an address is
device-who = 這個位址屬於誰？
device-who-address = 位址
device-who-address-hint = 一個 IP 位址，或帶有連接埠的連線位址，例如 127.0.0.1:50123 或 [fd7a::1]:443。這台電腦上的程式會把來自 tailnet 的連線視為 127.0.0.1 加上連接埠。只要這類連線還開著，就能在這裡找到對應的裝置。
device-who-result = 裝置
device-who-ask = 尋找
device-who-found = 已找到
device-who-nobody = 找不到任何裝置
device-who-open = 開啟裝置
