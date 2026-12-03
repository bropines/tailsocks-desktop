# Messages start with "sysnet-".
sysnet-title = 這台電腦的網路
sysnet-line = 系統的路由和 DNS
sysnet-hint = 這會讀取系統對自己的描述。它不會變更任何內容、不會傳送任何內容，也不需要特殊權限。它不會說明某些功能為什麼無法運作。

sysnet-ways = 通往網際網路的新連線
sysnet-tunnel = 類似 VPN：{ $names }
sysnet-normal = 不像 VPN：{ $names }
sysnet-mixed = 對網際網路的不同部分各不相同：{ $names }
sysnet-none = 沒有路徑
sysnet-unknown = 未知：{ $reason }
sysnet-ways-hint = TailSocks 會詢問系統，對網際網路的兩個部分它會使用哪個位址，並找出擁有該位址的網路介面。不會傳送任何封包。「類似 VPN」是指該介面只連接兩個點。有些數據機也是如此，有些 VPN 則看起來像一般網路。若只能連到其中一個部分，也算「不同」。VPN 可以讓個別程式走另一條路，這裡看不出來。這與 TailSocks 的代理無關。

sysnet-dns = 系統的 DNS 伺服器
sysnet-no-servers = 沒有列出任何伺服器
sysnet-dns-nothing = DNS 伺服器
sysnet-dns-missing = 並非所有內容都能讀取
sysnet-dns-file = 來自 /etc/resolv.conf。若它只列出這台電腦上的 systemd-resolved (127.0.0.53)，你也會看到它自己檔案中的伺服器。那些是所有網路合在一起的伺服器。個別名稱的伺服器，以及這台電腦上另一個 DNS 程式所詢問的內容，不在這裡。
sysnet-dns-mac = 來自 /etc/resolv.conf。macOS 會把它的主要伺服器寫在那裡，但大多數程式不會讀取這個檔案。個別名稱的伺服器和部分 VPN 的伺服器不在那裡。這裡不知道某個名稱會使用哪個伺服器。
sysnet-dns-adapters = 來自已啟用的網路卡。Windows 可以詢問多張網路卡的伺服器。個別名稱的規則 (NRPT) 和 DNS over HTTPS 不會被讀取。
sysnet-dns-other = 這個應用程式不知道背景程式是從哪裡取得這些資料的。可能缺少某些內容。
