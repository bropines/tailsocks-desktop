# Messages start with "net-". They are about pings, the network test and DNS.

net-title = 帳號的網路
net-now = 剛剛
net-ago = { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}前
net-ms = { $ms } ms
net-unknown = 未知
net-not-understood = 應用程式無法理解回應
net-stop = 停止
net-stopped = 已停止
net-again = 重新測量
net-more = 這裡未顯示：{ $count }
net-cut = 還有更多內容，但未顯示。
net-tun = 這是關於代理模式中的帳號。TUN 有自己的 tailscaled，這裡對它沒有任何說明。

# Pings to one device
net-ping-title = Ping
net-ping = 立即 Ping
net-ping-again = 再次 Ping
net-ping-hint = 帳號的 tailscaled 會傳送 5 次 ping，就像它自己尋找路徑時那樣。它們會顯示裝置是否回應，以及如何回應。程式可能使用其他路徑。「停止」會停止傳送。每次 ping 最多等待 5 秒。Mullvad 的出口節點無法回應。
net-ping-try = 第 { $n } 次 ping，共 { $count } 次
net-ping-none = { $count ->
    [one] ping 沒有回應
   *[other] { $count } 次 ping 都沒有回應
}
net-ping-some = 已回應：{ $answered }／{ $count }
net-ping-silent = 沒有回應
net-ping-impossible = 它無法回應 ping
net-ping-failed = 失敗：{ $reason }
net-way-direct = 直連，{ $addr }
net-way-relay = 透過中繼 { $addr }
net-way-peer-relay = 透過對等中繼，{ $addr }
net-way-unknown = 路徑未知

# Pings to all exit nodes
net-all = 延遲
net-all-start = Ping 全部
net-all-again = 再次 Ping 全部
net-all-hint = 會測試下方顯示的出口節點中最多 50 個，同時測試 4 個。搜尋決定要測試哪些。這只會在此頁面開啟時進行，而且不會選取其中任何一個。只會測試在線的節點。Mullvad 的出口節點無法回應 ping。「建議」會比較它們。時間短並不代表出口節點的網路速度快。
net-all-none = 這些節點都無法回應 ping
net-all-tested = 已測試：{ $n }／{ $count }
net-all-fastest = 最快：{ $name }，{ $time }
net-all-silent = 沒有任何節點回應
net-all-sort = 最快的在前
net-all-this = 最快
net-all-no-answer = 沒有回應
net-all-failed = 失敗

# The network test
net-check = 網路測試
net-measure = 立即測量
net-check-hint = 帳號的 tailscaled 現在會測量它的網路，就像它自己不時會做的那樣。它會以一般方式詢問控制伺服器的中繼伺服器和路由器：控制伺服器的代理和 kill switch 都不會改變。這些詢問絕不會經過出口節點。中繼一如往常會看到這台電腦的位址。
net-measured = 測量時間：{ $ago }
net-no-relays = 控制伺服器沒有提供中繼，因此無法測量任何內容
net-no-report = tailscaled 沒有及時回報任何內容。有網路嗎？
net-connection = 連線
net-works = 正常
net-works-not = 無法運作
net-udp = UDP
net-udp-blocked = 已封鎖：只能透過中繼連到裝置
net-udp-hint = 與其他裝置直連需要 UDP。
net-ipv4 = IPv4
net-ipv6 = IPv6
net-ipv6-off = 已在系統中關閉
net-ip-hint = 這個位址是這台電腦的公開位址，也就是中繼看到的位址。它不是出口節點的位址。
net-nat = NAT
net-nat-easy = 簡單：通常可以直連
net-nat-hard = 困難：常常無法直連
net-nat-hint = 在困難的 NAT 下，路由器會為每個目的地使用不同的連接埠。路由器中的連接埠對應可能有幫助。
net-mapping = 連接埠對應
net-mapping-none = 路由器不提供
net-mapping-hint = 有了它，路由器會讓其他裝置直接連線。這說明的是路由器提供的功能，不代表目前有連接埠已開放。
net-mtu = MTU
net-mtu-fine = { $mtu }，足以容納 { $needed }
net-mtu-small = { $mtu } 太小，需要 { $needed }
net-mtu-hint = 通往網際網路的介面所能傳送的最大封包。若太小，直連時大型封包可能會遺失：小型請求可以運作，但大型回應永遠收不到。中繼不受影響。原因可能是另一個 VPN 或虛擬機器。
net-portal = 網路的登入頁面
net-portal-off = 未搜尋
net-portal-hint = 旅館和咖啡廳常有這種頁面（強制入口網頁）。搜尋它會繞過控制伺服器的代理，直接詢問 Tailscale 的伺服器。因此 TailSocks 在建置時沒有包含這項功能。
net-relays = 中繼：{ $count }
net-relay-home = 主要
net-relay-unmeasured = 這次未測量
net-relays-hint = tailscaled 每 5 分鐘才會測量一次所有中繼。

# DNS
net-dns = DNS
net-dns-network = 針對詢問 100.100.100.100 的程式
net-dns-state = 網路的 DNS
net-dns-settings = DNS 設定
net-dns-on = 開啟
net-dns-none = 無
net-dns-off = 這裡未使用
net-dns-off-line = 你已關閉網路的 DNS
net-dns-off-hint = 只影響 100.100.100.100。代理查詢的名稱不受它影響。這張卡片的其餘部分是控制伺服器傳來的內容。
net-dns-magic = MagicDNS
net-dns-magic-off = 此網路中已關閉
net-dns-magic-hint = tailscaled 自己知道裝置的名稱，不會向任何伺服器詢問。
net-dns-servers = DNS 伺服器
net-dns-servers-hint = 用於所有其他名稱。使用出口節點時，通常會改為詢問該節點。
net-dns-with-exit = { $addr }（使用出口節點時也一樣）
net-dns-search = 搜尋網域
net-dns-records = 來自伺服器的更多名稱
net-dns-routes = 網域專用的伺服器
net-dns-routes-hint = 這個網域中的名稱會詢問這些伺服器。使用出口節點時，通常不會使用它們。
net-dns-route-none = 只有 tailscaled 知道的名稱
net-dns-proxies = 帳號的代理
net-dns-proxies-row = 網路以外的名稱
net-dns-proxies-hint = SOCKS5 與 HTTP 代理知道裝置的名稱，以及控制伺服器提供的其他名稱。其餘名稱依此處所示方式查詢，絕不使用這台電腦的 DNS。若程式在使用代理前自行查詢名稱，則此處不適用。
net-dns-proxies-tailscaled = 與上方相同的 Tailscale DNS：分割 DNS、出口節點的 DNS 或上方的伺服器，否則為 { $servers }。絕不使用這台電腦的 DNS。
net-dns-proxies-doh = DNS-over-HTTPS 伺服器 { $server }，有出口節點時經由出口節點。網路中的名稱仍由 Tailscale DNS 查詢。
net-dns-proxies-system = 這台電腦自己的 DNS
net-dns-proxies-exit = 出口節點，否則透過它使用 { $servers }。kill switch 可能在其設定中允許更多。
net-dns-proxies-either = 出口節點，若它不提供則使用這台電腦自己的 DNS
net-dns-lookup = 查詢名稱
net-dns-name = 名稱
net-dns-kind = 類型
net-dns-result = 結果
net-dns-look-up = 查詢
net-dns-lookup-hint = 這會詢問 tailscaled 的解析器，就像詢問 100.100.100.100 的程式一樣。適用相同的伺服器、備援和 kill switch。帳號的代理以另一種方式查詢名稱，所以可能找到不同的結果。若受保護出口節點之外的 DNS 伺服器可能看到這個名稱，會先詢問你。
net-dns-empty = 沒有這個類型的記錄
net-dns-found = 記錄：{ $count }
net-dns-no-name = 沒有這個名稱
net-dns-error = 回應是錯誤：{ $code }
net-dns-answer = 回應
net-dns-ttl = 有效 { $seconds } 秒
net-dns-asked = 此名稱的伺服器
net-dns-asked-hint = tailscaled 不會說明是哪一個回應的。它可能自己知道這個名稱，或已詢問了備援 DNS。
net-dns-question = 要查詢這個名稱嗎？
net-dns-question-text = 目前尚未傳送任何內容。名稱「{ $name }」可能被受保護出口節點之外的 DNS 伺服器看到：
net-dns-question-long = 它們以及途中的網路可以看到這個名稱和這台電腦的位址。在你離開此頁面，或帳號的出口節點或保護變更之前，相同原因不會再次詢問你。
net-dns-question-yes = 查詢
net-dns-question-no = 取消
net-dns-leaves-no_exit_node = 未選擇出口節點，因此可能會直接詢問網路的 DNS 伺服器或備援伺服器。
net-dns-leaves-no_kill_switch = kill switch 已關閉，因此名稱可能繞過出口節點。
net-dns-leaves-direct_dns = 若出口節點找不到，kill switch 可能會直接查詢公開名稱。然後會詢問備援 DNS 伺服器。
net-dns-leaves-networks = kill switch 允許某些網路繞過出口節點。那裡的 DNS 伺服器可能被直接詢問。
net-dns-leaves-other = 另一個原因：{ $reason }
