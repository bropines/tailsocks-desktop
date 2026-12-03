# Messages start with "tailcat-". Ports are text, so that no language writes
# them like an amount.
tailcat-title = TailCat
tailcat-about = TailCat 無需帳號即可連接兩台電腦。用戶端會在這裡提供 TailCat 伺服器的連接埠，或透過 SOCKS5 代理經由它連線。伺服器的位址是機密：如果伺服器允許任何人進入，任何擁有其位址的人都可以使用它，直到伺服器換上新位址為止。此流量會繞過所有帳號、出口節點和 Kill Switch。中繼可能會使用系統代理，但直連絕不會。不支援 UDP，而且 TailCat 不會與 TUN 同時啟動。
tailcat-row = 已開啟：{ $on } / { $count }
tailcat-row-none = 沒有隧道
tailcat-tunnels = 隧道
tailcat-none = 尚無隧道
tailcat-none-line = 請在另一台電腦上啟動 TailCat 伺服器，然後在這裡新增它的位址。
tailcat-add = 新增隧道
tailcat-gone = 此隧道已不存在。
tailcat-unknown = 背景程式太舊，不支援 TailCat。

# The state
tailcat-state = 狀態
tailcat-state-offline = 目前未知
tailcat-state-stopped = 已停止
tailcat-state-starting = 正在連線…
tailcat-state-silent = 執行中，但未回報狀態
tailcat-state-connected = 已連線
tailcat-state-direct = 已直接連線，{ $ms } ms
tailcat-state-relay = 已透過中繼連線，{ $ms } ms
tailcat-state-no-answer = 沒有回應。伺服器可能已關閉，或不認識此金鑰
tailcat-state-waiting = 已結束，正在重新啟動
tailcat-state-ask = 未執行，等待你的回應
tailcat-state-failed = 失敗
tailcat-state-other = 未知狀態：{ $state }
tailcat-start = 啟動…
tailcat-stop = 停止
tailcat-give-up = 之後也不要啟動
tailcat-give-up-line = 它仍是開啟狀態
tailcat-stop-first = 請先停止它

# One tunnel
tailcat-here = 在這台電腦上
tailcat-to = 到伺服器上的 { $to }
tailcat-socks = SOCKS5 代理
tailcat-socks-info = 這會複製代理的位址，連同其使用者名稱和密碼。主機為「server.tailcat」就是伺服器本身。其他位址需要作為出口節點的伺服器。這台電腦會在隧道之外查詢它們的名稱。不支援 UDP。
tailcat-server = 伺服器
tailcat-address = 伺服器位址
tailcat-address-info = 位址以「tc」開頭。它是機密，因此絕不會顯示。TailSocks 將它保存在只有你能讀取的檔案中。
tailcat-key = 此用戶端的金鑰
tailcat-key-info = 請將此公開金鑰加入伺服器的允許用戶端清單。這樣其他持有該位址的人就無法連線。每條隧道都有自己的金鑰。
tailcat-relay = 中繼
tailcat-relay-forget = 忘記
tailcat-change = 設定
tailcat-change-do = 變更…
tailcat-remove = 移除隧道
tailcat-remove-do = 移除…

# The form
tailcat-form-title = 隧道
tailcat-form-name = 名稱
tailcat-form-keep = 留空以保留舊的
tailcat-form-forwards = 連接埠
tailcat-form-forwards-info = 「8080」會將伺服器的連接埠 8080 在這裡以 127.0.0.1:8080 提供。「18080:80」會在這裡使用連接埠 18080 對應它的連接埠 80。「3001:192.168.1.5:3001」需要作為出口節點的伺服器。多個請用逗號分隔。這台電腦上的每個程式和每位使用者都可以不需密碼使用這些連接埠。它們絕不會自行變更，而且對你 tailnet 中的裝置是關閉的。
tailcat-form-socks = SOCKS5 連接埠
tailcat-form-socks-info = 選填。在 127.0.0.1 上經由伺服器的代理。TailSocks 一律會為它設定使用者名稱和密碼。
tailcat-form-port = SOCKS5 連接埠是 1 到 65535 之間的數字
tailcat-form-no-name = 請輸入名稱
tailcat-form-no-address = 請輸入伺服器的位址
tailcat-form-no-ports = 請輸入連接埠或 SOCKS5 連接埠
tailcat-form-save-title = 儲存不會啟動它
tailcat-form-save = 儲存

# Questions
tailcat-ask-start = 要啟動「{ $name }」嗎？
tailcat-start-yes = 啟動
tailcat-plan-forward = 這台電腦上的 { $from } 將通往伺服器上的 { $to }。
tailcat-plan-users = 這台電腦上的每個程式和每位使用者都可以不需密碼使用這些連接埠。
tailcat-plan-socks = SOCKS5 代理 { $address } 將通往伺服器。如果它是出口節點，代理也能連到它後方的一切。它需要密碼。這台電腦會在隧道之外查詢網站的名稱。
tailcat-plan-outside = 此流量會繞過所有帳號、出口節點和 Kill Switch。
tailcat-plan-protected = 這些帳號的 Kill Switch 已開啟，或不知道是否已開啟：{ $names }。它不會保護此隧道。
tailcat-plan-site = 尚不知道中繼。TailSocks 會先向 https://{ $site } 詢問。該網站會看到這台電腦的真實位址。之後就會知道中繼。
tailcat-plan-relay = 中繼：{ $relays }
tailcat-plan-sees = 中繼會看到這台電腦的真實位址，而且可以傳送流量，但無法讀取。直連時，另一台電腦也會看到真實位址。
tailcat-plan-insecure = TLS 不會檢查此中繼的身分，因此途中的某人可以取而代之。只有在中繼是你自己的時才使用。
tailcat-plan-proxy = 系統代理 { $proxy } 可能會用於中繼和查詢它，但直連絕不會。
tailcat-ask-remove = 要移除此隧道嗎？
tailcat-ask-remove-text = 它的位址、金鑰和密碼會從這台電腦刪除。此動作無法復原。
tailcat-remove-yes = 移除

# A server
tailcat-form-kind = 這台電腦是
tailcat-form-client = 用戶端
tailcat-form-server = 伺服器
tailcat-form-targets = 要分享的連接埠
tailcat-form-targets-info = 用戶端只能連到這台電腦 127.0.0.1 上的這些 TCP 連接埠，例如「22, 8080」。TailSocks 的代理和隧道無法分享：否則用戶端會進入你的網路，包括經由你的出口節點。
tailcat-form-no-targets = 請至少輸入一個連接埠
tailcat-form-access = 誰可以連線
tailcat-form-access-info = 使用清單中的金鑰時，只有位址是不夠的。清單為空表示沒有人，此時伺服器不會啟動。
tailcat-form-listed = 清單中的金鑰
tailcat-form-anyone = 任何人
tailcat-form-keys = 用戶端的金鑰
tailcat-form-keys-info = 公開金鑰以「nodekey:」開頭。TailSocks 會在每個用戶端隧道的頁面顯示其金鑰。多個請用逗號分隔。
tailcat-for-clients = 供用戶端使用
tailcat-targets = 已分享的連接埠
tailcat-who = 誰可以連線
tailcat-who-listed = 只有金鑰在清單中的用戶端。金鑰：{ $count }
tailcat-who-anyone = 任何擁有位址的人
tailcat-own-address = 供用戶端使用的位址
tailcat-own-address-info = 位址是機密，因此絕不會顯示。請只交給應該連線的人。在你建立另一個之前，它一直有效。
tailcat-no-address = 尚無位址
tailcat-new-address = 另一個位址
tailcat-create = 建立…
tailcat-create-yes = 建立位址
tailcat-state-no-client = 執行中，目前尚無連線
tailcat-state-serving = 執行中，開啟的連線：{ $count }
tailcat-plan-targets = 網際網路上的其他電腦將連到這台電腦的這些連接埠，且僅限於此：{ $targets }
tailcat-ask-create = 要建立位址嗎？
tailcat-ask-create-site = TailSocks 會向 https://tailcat.dev 詢問它的中繼，然後詢問每個中繼回應需要多久。它們全都會看到這台電腦的真實位址。最快的一個會成為此伺服器的中繼。其中一部分可能會使用系統代理。
tailcat-ask-create-old = 如果伺服器已有位址，它會失效，連清單中有金鑰的用戶端也一樣。在你啟動伺服器之前，不會分享任何內容。
tailcat-ask-anyone = 要允許任何擁有位址的人連線嗎？
tailcat-ask-anyone-text = 每個取得位址的人都可以使用這台電腦的這些連接埠：{ $ports }。這包括別人轉傳位址的對象。在你建立另一個之前，位址一直有效。
tailcat-anyone-yes = 允許任何人連線

# On the other pages
tailcat-waits = TailCat：「{ $name }」正在等待你的回應
tailcat-waits-text = 此隧道未執行。自你允許以來，它有某些地方已變更：Kill Switch 或它的中繼。請查看現在啟動會做什麼。
tailcat-waits-show = 開啟隧道
tailcat-to-udp = UDP，到伺服器上的 { $to }
tailcat-form-udp-forwards = UDP 連接埠
tailcat-form-udp-forwards-info = 選用。寫法與上面的連接埠相同，但用於 UDP，例如 DNS 用「5353:53」。UDP 連接埠可以與 TCP 連接埠同號。這裡看不到伺服器是否共用它：如果沒有共用，就不會有任何回應。
tailcat-plan-forward-udp = UDP：本機的 { $from } 將通往伺服器上的 { $to }。
tailcat-form-udp-targets = 要共用的 UDP 連接埠
tailcat-form-udp-targets-info = 選用。本機 127.0.0.1 的 UDP 連接埠，例如「53, 51820」。規則與 TCP 連接埠相同。
tailcat-udp-targets = 已共用的 UDP 連接埠
tailcat-plan-udp-targets = 網際網路上的其他電腦將能連到本機的這些 UDP 連接埠：{ $targets }
