# AI agents (MCP).

agents-title = AI 代理 (MCP)
agents-line = 僅限持有權杖才能存取
agents-experimental = 實驗性功能：目前已關閉。開啟後即可使用。
agents-state = AI 代理的存取
agents-state-hint = Claude Code 或 Codex 等程式可以透過「tailsocks mcp」使用 TailSocks。沒有權杖就什麼都無法使用，連讀取或工具清單都不行。背景程式會在每次呼叫時檢查權杖的權限。
agents-limits = 代理永遠拿不到金鑰、密碼、權杖或登入連結，也無法建立、查看或變更權杖。但它看得到裝置的名稱和位址，它的程式可能會把這些傳送給其模型的供應商。
agents-threat = 權杖可以防範代理的失誤，並區分多個代理的權限。它無法防範以你的身分執行的惡意程式：那種程式不需要權杖就能控制 TailSocks。
agents-untrusted = 對代理而言，來自網路的名稱和訊息都會標示為資料，而不是指令。但它仍可能會相信這些內容。
agents-unknown = 未知
agents-older = 背景程式版本太舊
agents-refused = 全部拒絕：無法讀取權杖
agents-off = 沒有權杖，因此無法存取
agents-count = { $count ->
    [one] { $count } 個權杖
   *[other] { $count } 個權杖
}
agents-problem = 代理被拒絕
agents-unsaved = 變更尚未儲存

# A new token
agents-created = 新權杖
agents-created-once = 請現在儲存：它不會再顯示在任何地方。請勿在聊天中把它傳給代理。最好儲存在只有你能讀取的檔案中。
agents-copy = 複製
agents-created-close = 我已儲存權杖

# The list
agents-tokens = 權杖
agents-list = 權杖清單
agents-none = 還沒有權杖
agents-change = 變更
agents-revoke = 刪除
agents-expired = 已過期
agents-until-never = 永不過期
agents-until = 剩餘 { $count } { $unit ->
    [minutes] 分鐘
    [hours] 小時
   *[days] 天
}
agents-for-all = 適用於所有帳號，包含新帳號。
agents-for = 僅適用於這些帳號：{ $names }
agents-account-gone = 已移除的帳號
agents-made = 建立時間：{ $ago }
agents-last = 上次呼叫：{ $call }
agents-last-none = 尚未有任何呼叫。

# Creating and changing
agents-new = 代理的新權杖
agents-new-hint = 最好為每個程式各建立一個。這樣記錄就能顯示誰做了什麼，你也可以分別結束各自的存取。
agents-new-button = 建立
agents-change-title = 變更權杖
agents-name = 權杖名稱
agents-name-hint = 例如程式的名稱。記錄會顯示它。
agents-level = 可以做什麼
agents-level-read = 僅讀取
agents-level-read-hint = 僅讀取：代理可以查看狀態、裝置、警告、檔案清單，以及不含機密的記錄。它無法變更任何內容。
agents-level-ask = 每項變更都詢問
agents-level-ask-hint = 每項變更都詢問：代理也可以建議變更。每一項都需要你在應用程式中同意。
agents-level-normal = 有風險的才詢問
agents-level-normal-hint = 有風險的才詢問：讓情況更安全的操作和網路測試不需詢問。其他所有操作都需要你同意。
agents-level-full = 完整存取
agents-level-full-hint = 完整存取：不會詢問，有風險的變更之前也一樣。無論哪個層級，機密、權杖和 TailSocks 自己的詢問都無法觸及。
agents-level-other = 未知：{ $level }
agents-lifetime = 有效期限
agents-lifetime-hint = 從你儲存時開始計算。過期的權杖不能存取，但仍會留在清單中。
agents-lifetime-same = 不變更
agents-lifetime-never = 無期限
agents-lifetime-days = { $count ->
    [one] { $count } 天
   *[other] { $count } 天
}
agents-all = 所有帳號
agents-all-hint = 也包含你之後新增的帳號。若關閉此項，權杖就看不到其他帳號，連名稱也看不到。
agents-accounts = 可使用的帳號
agents-choose = 請至少選擇一個帳號
agents-changed = 權杖在這段期間已有變更。請重新開啟。
agents-save = 變更
agents-create = 建立權杖
agents-create-button = 建立

# The question before it can do more
agents-ask = 要讓「{ $name }」做更多事嗎？
agents-ask-yes = 允許
agents-ask-all = 它將可使用所有帳號，包含新帳號。
agents-ask-accounts = 它也將可使用這些帳號：{ $names }
agents-ask-longer = 有效期限將是：{ $lifetime }。這比現在更晚，否則它就會再次生效。
agents-ask-level = 可以做什麼維持不變：{ $level }
agents-ask-new-level = 可以做什麼：{ $level }
agents-gain-ask = 代理可以就任何變更詢問你。沒有你在應用程式中同意，什麼都不會發生，而且每次同意只適用於一次呼叫。
agents-gain-normal = 代理可以不經詢問就開啟 kill switch，這會重新啟動帳號並中斷其連線。它也可以封鎖連入連線、對 tailnet 關閉代理和其他連接埠、儲存收到的檔案，以及測試網路。
agents-gain-risky = 其他所有操作都需要你在應用程式中同意，例如啟動和停止帳號、出口節點，以及所有會削弱保護的操作。
agents-gain-full = 代理可以做它的工具能做的所有事，TailSocks 不會就其中任何一項詢問你。它可能被所讀到的文字誤導。
agents-gain-exit = 它可以開啟繞過受保護出口節點的路徑：關閉 kill switch 或新增例外、移除或更換出口節點、使用其他裝置的子網路、變更 DNS 伺服器和代理連接埠，以及停止或中斷帳號連線。網站和你的網路業者之後就可能看到你的真實位址。
agents-gain-stop = 它可以啟動並連線你已停止或已中斷連線的帳號。
agents-gain-open = 它可以開放你的代理（甚至不設密碼），以及這台電腦的其他連接埠給 tailnet。它也可以在 DNS 中查詢任何名稱，藉此送出它讀到的資料，還可以傳送這台電腦上的任何檔案。
agents-gain-never = 即使如此，它仍無法取得金鑰、密碼和權杖、變更自己的層級、回答 TailSocks 的詢問，或開啟 TailSocks 一律保持關閉的連接埠。

# Ending all
agents-end = 結束所有代理的存取
agents-end-hint = 刪除所有權杖。即使權杖無法讀取，此操作也有效。已經開始的呼叫無法停止，但代理拿不到它的回應。
agents-end-button = 全部刪除
agents-end-question = 要刪除所有代理的權杖嗎？
agents-end-yes = 全部刪除
agents-end-what = 所有代理會立即失去存取權。若要恢復，需要新的權杖。

# Setting up the agent's program
agents-setup = 連接程式
agents-snippet = 其設定的範例
agents-snippet-hint = 範例中沒有權杖。請把權杖儲存在只有你能讀取的檔案中，並把檔案路徑填入範例。TailSocks 不會變更其他程式的設定，它們的格式也可能不同。
agents-check-hint = 若要檢查連線：使用相同的環境變數執行「tailsocks mcp --check」。它不會顯示權杖。
agents-copy-snippet = 複製
agents-no-program = tailsocks 程式不在應用程式旁邊

# The journal
agents-journal = 最近的呼叫
agents-journal-all = 顯示全部
agents-journal-problem = 記錄不完整
agents-who-unknown = 未知的權杖
agents-result-done = 已完成
agents-result-failed = 錯誤
agents-result-refused = 已拒絕
agents-result-no = 你選擇了否
agents-result-expired = 沒有回應
agents-result-unknown = 結果未知

# A question waits
agents-waits = AI 代理正在等待你的回答
agents-waits-text = 它想要變更某些內容。若你在兩分鐘內沒有回答，就不會執行任何操作。
agents-waits-open = 開啟
agents-notify = AI 代理正在等待你的回答。請開啟 TailSocks 查看詳情。
agents-questions = 等待你的回答
agents-question-from = 來自 { $name }
agents-question-look = 檢視
agents-question-no = 拒絕
agents-question-yes = 允許一次
agents-question-close = 關閉
agents-question-who = 代理：{ $name }
agents-question-account = 帳號：{ $name }
agents-question-once = 你的同意只適用於這件事，而且只有一次。若在那之前情況有變，就不會執行任何操作。
agents-question-unknown = 此版本的應用程式不認得這一切，所以只能拒絕。請更新 TailSocks。

# What the agent wants
agents-do-unknown = 未知的動作：{ $tool }
agents-do-start-account = 要啟動「{ $name }」嗎？
agents-do-stop-account = 要停止「{ $name }」嗎？
agents-do-connect-account = 要讓「{ $name }」連線到它的網路嗎？
agents-do-disconnect-account = 要讓「{ $name }」中斷與它的網路的連線嗎？
agents-do-select-exit-node = 要變更「{ $name }」的出口節點嗎？
agents-do-clear-exit-node = 要讓「{ $name }」不使用出口節點嗎？
agents-do-turn-on-kill-switch = 要開啟「{ $name }」的 kill switch 嗎？
agents-do-turn-off-kill-switch = 要關閉「{ $name }」的 kill switch 嗎？
agents-do-set-kill-switch-exceptions = 要變更「{ $name }」可以繞過出口節點的內容嗎？
agents-do-set-network-options = 要變更「{ $name }」的網路設定嗎？
agents-do-block-incoming = 要封鎖「{ $name }」的連入連線嗎？
agents-do-allow-incoming = 要允許「{ $name }」的連入連線嗎？
agents-do-close-proxies-to-tailnet = 要對 tailnet 關閉「{ $name }」的代理嗎？
agents-do-open-proxies-to-tailnet = 要對 tailnet 開放「{ $name }」的代理嗎？
agents-do-close-other-ports = 要對「{ $name }」的 tailnet 關閉其他連接埠嗎？
agents-do-open-other-ports = 要對「{ $name }」的 tailnet 開放其他連接埠嗎？
agents-do-set-proxy-ports = 要變更「{ $name }」的代理連接埠嗎？
agents-do-set-dns-servers = 要變更「{ $name }」的 DNS 伺服器嗎？
agents-do-save-received-files = 要儲存「{ $name }」收到的檔案嗎？
agents-do-send-file = 要透過「{ $name }」傳送檔案嗎？
agents-do-ping-device = 要透過「{ $name }」對裝置執行 ping 嗎？
agents-do-check-network = 要測試「{ $name }」的網路嗎？
agents-do-look-up-name = 要透過「{ $name }」查詢名稱嗎？
agents-do-set-serve = 要把「{ $name }」的本機伺服器分享給其 tailnet 嗎？
agents-do-set-funnel = 要變更「{ $name }」的 Funnel 嗎？
agents-do-share-folder = 要透過「{ $name }」分享資料夾嗎？
agents-do-unshare-folder = 要停止分享「{ $name }」的資料夾嗎？
agents-do-start-tailcat = 要啟動 TailCat 通道嗎？
agents-do-stop-tailcat = 要停止 TailCat 通道嗎？
agents-do-set-node-options = 要變更「{ $name }」提供給其 tailnet 的內容嗎？
agents-do-set-allowed-networks = 要變更「{ $name }」繞過出口節點的網路嗎？

# Exactly what it would do
agents-value-on = 開啟
agents-value-off = 關閉
agents-value-default = 預設
agents-value-none = 無
agents-detail-stopped-by-tailsocks = TailSocks 為了保護你而自行停止了它
agents-detail-exit-node-before = 目前的出口節點
agents-detail-exit-node = 新的出口節點
agents-detail-device = 裝置
agents-detail-device-id = 裝置 ID
agents-detail-kill-dns = 繞過出口節點的公開名稱
agents-detail-kill-cgnat = 繞過出口節點的 100.64.0.0/10 中的其他網路
agents-detail-kill-search = 繞過出口節點、使用這台電腦搜尋網域的名稱
agents-detail-use-subnets = 其他裝置的子網路
agents-detail-exit-node-lan = 繞過出口節點的區域網路
agents-detail-tailnet-dns = tailnet 的 DNS
agents-detail-open-socks = 對 tailnet 開放的 SOCKS5
agents-detail-open-http = 對 tailnet 開放的 HTTP 代理
agents-detail-proxy-password = 代理密碼
agents-detail-ports-before = 目前的代理
agents-detail-socks-port = 新的 SOCKS5 連接埠
agents-detail-http-port = 新的 HTTP 連接埠
agents-detail-dns-before = 目前的 DNS 伺服器
agents-detail-dns-servers = 新的 DNS 伺服器
agents-detail-dns-name = 名稱
agents-detail-dns-type = 記錄類型
agents-detail-path = 完整路徑
agents-detail-file-size = 檔案大小
agents-detail-funnel = Funnel（對整個網際網路開放）
agents-detail-funnel-ports = Funnel 連接埠
agents-detail-serve-target = 指向（這台電腦上）
agents-detail-serve-opens = 將可存取
agents-detail-serve-closes = 將無法存取
agents-detail-drive-name = 分享名稱
agents-detail-drive-folder = 將可存取的資料夾
agents-detail-tailcat-name = 通道
agents-detail-tailcat-forwards = 轉送
agents-detail-tailcat-targets = 提供（這台電腦的連接埠）
agents-detail-tailcat-access = 誰可以連線
agents-detail-tailcat-insecure = 不檢查中繼的 TLS
agents-detail-tailcat-protected = Kill switch 不保護它的帳號
agents-detail-node-exit-node = 作為出口節點提供
agents-detail-node-routes = 提供的子網路
agents-detail-node-tags = 標籤
agents-detail-node-app-connector = 應用程式連接器
agents-detail-node-relay = 對等中繼 UDP 連接埠
agents-detail-node-posture = 裝置狀態檢查（posture）
agents-detail-node-ssh = Tailscale SSH
agents-detail-networks-before = 目前繞過出口節點的網路
agents-detail-networks = 新的繞過出口節點的網路

# What it may break, where the app has no question of its own
agents-risk-stopped = 可能是有人刻意停止或中斷了這個帳號。程式可以再次使用它的代理，它網路中的裝置可以存取你分享的內容，而且重新啟動後它仍會保持開啟。
agents-risk-direct = 經過這個帳號代理的連線之後可以直接連線，繞過你目前保護的出口節點。網站和你的網路業者可能看到這台電腦的真實位址。
agents-risk-exit = 這台裝置及其供應商之後會看到你的流量，而不是你目前使用的出口節點。kill switch 保護的是新的出口節點，不是舊的。請檢查名稱和 ID：裝置的名稱由它們自己決定。
agents-risk-subnets = 之後連到其他裝置子網路的連線會經過那些裝置，而不是經過出口節點。子網路由它們的管理員決定，也可能是公開位址。
agents-risk-incoming = 若網路的規則允許，這個帳號 tailnet 中的裝置之後可以連到這台電腦。它們可以存取你在那裡分享和開放的所有內容。
agents-risk-no-password = 未設定密碼，因此每台能連線的裝置都可以使用代理。
agents-risk-ports = 使用舊連接埠的程式會失去它們的代理，之後可能直接連線，繞過受保護的出口節點。沒有人會替你變更它們的設定。
agents-risk-ping = 這台裝置會看到這台電腦正在詢問。kill switch 不適用於 tailnet 內的 ping。
agents-risk-name = DNS 伺服器會看到這個名稱。代理可以把資料放進名稱中，藉此送出。請檢查名稱是否合理。
agents-risk-send-file = 這個檔案會離開這台電腦，傳到那台裝置。請檢查完整路徑、大小和裝置：代理可以選擇這台電腦上的任何檔案。
agents-risk-serve = 此帳號 tailnet 中的裝置，在網路規則允許的範圍內可以連到這個目標，而它提供的內容可能是私密的。裝置的完整名稱可能出現在公開的憑證記錄中。不會對網際網路開放任何內容。
agents-risk-funnel = 網際網路上的任何人都能連到這些項目，而不只是你的 tailnet。請檢查每個連接埠及其指向。
agents-risk-share = 此帳號 tailnet 中的裝置可以讀取這些資料夾中的檔案，網路規則允許時還能修改或刪除。請檢查路徑：資料夾由代理選擇。
agents-risk-tailcat = TailCat 通道不屬於任何帳號：它會繞過所有出口節點和 kill switch。能使用提供連接埠之通道的人就能連到這些連接埠。使用者可能是刻意停止它的。
agents-risk-tailcat-insecure = TLS 不會檢查中繼是誰，因此流量可能被攔截。
agents-risk-node = 這台電腦將對其 tailnet 提供更多內容：若網路管理員核准，其他裝置可以經由它傳送流量或連到它的網路。標籤和 SSH 會改變誰可以連線。未指定的維持不變；清單會取代舊的。
agents-risk-networks = 前往這些網路的流量會繞過出口節點和 kill switch 直接送出，網站和你的網路業者能看到這台電腦的真實位址。若帳號正在執行，它會重新啟動一次。
