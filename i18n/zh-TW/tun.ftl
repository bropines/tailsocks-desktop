# Messages start with "tun-". Every one of them gets $os: linux, macos or
# windows. On macOS the block is only partial, so only Linux may say "kill
# switch". Nothing here may promise what the limits deny: TUN is not tested.

tun-title = TUN
tun-preview = TUN 是實驗性功能。它只在虛擬機器中測試過，請勿依賴它。它會變更整台電腦的網路，影響所有使用者。

# The state in a few words. "Not known" never means "off".
tun-now-absent = TUN 服務未執行
tun-now-no-layer = 未知：未連線到 TailSocks
tun-now-unknown = 未知
tun-now-blocking = 無法上網：封鎖已啟用，TUN 無法運作
tun-now-lost = 出口節點已遺失，封鎖仍維持
tun-now-stopped = 已關閉
tun-now-starting = 啟動中
tun-now-waiting = 已停止，將會重新啟動
tun-now-failed = 無法運作
tun-now-conflict = 目前無法啟動
tun-now-running = 執行中，連線狀態未知
tun-now-connected = 已連線
tun-now-disconnected = 已中斷連線
tun-now-connecting = 連線中
tun-now-login = 需要登入
tun-now-approval = 網路管理員必須核准此裝置

# One line each. The whole text opens below it.
tun-line-preview = 實驗性：僅在虛擬機器中測試過
tun-line-blocking = 封鎖已啟用，因此無法上網
tun-line-direct = 沒有封鎖，TUN 運作時也一樣
tun-line-other-program = 另一個程式已結束封鎖
tun-line-unknown = 不知道封鎖是否已啟用
tun-line-browser = 封鎖已啟用：這裡的任何瀏覽器都無法開啟登入頁面
tun-browser-text = 請在另一台裝置上開啟連結（使用 QR 碼或複製連結），或使用授權金鑰登入。這樣加入的是這台電腦，而不是另一台裝置。
tun-line-owner-other = TUN 屬於另一位使用者
tun-line-owner-none = TUN 目前沒有擁有者
tun-line-owner-unknown = 不知道誰擁有 TUN
tun-line-service = TUN 的狀態未知
tun-line-node = 有些內容無法讀取
tun-lost = 出口節點已遺失，請重新選擇
tun-lost-text = tailscaled 已不認得所選的出口節點。TUN 開啟期間，封鎖會一直維持，直到你選擇出口節點為止。若要在沒有出口節點的情況下繼續，請先關閉 TUN 再重新開啟。TUN 關閉時，程式可以直接連線。
tun-lost-choose = 選擇出口節點

# Its own account
tun-account-title = 帳號
tun-node-later = 未知。TUN 執行且你是擁有者時才會顯示。
tun-value-unknown = 未知
tun-wait = 目前無法操作
tun-only-owner = 只有擁有者可以在狀態已知時變更此項
tun-choose-server = 請選擇伺服器。自架的伺服器需要輸入完整位址。
tun-login-key = 使用金鑰登入
tun-user = 使用者
tun-tailnet = 網路
tun-device = 這台裝置
tun-key = 金鑰到期
tun-key-never = 永不
tun-key-expired = 已過期
tun-key-days = { $days ->
        [0] 今天
        [one] { $days } 天後
       *[other] { $days } 天後
    }
tun-connection = 連線
tun-login-row = 登入
tun-disconnect = 中斷連線
tun-logout = 登出
tun-new-link = 要取得 TUN 的新連結嗎？
tun-new-link-server = 新連結屬於此伺服器：{ $server }
tun-unconfirmed = 已在此登出。控制伺服器未確認，可能仍會列出這台裝置

# Its exit node
tun-exit-title = 出口節點
tun-exit-now = 目前
tun-exit-choose = 選擇
tun-exit-without = 不使用出口節點
tun-exit-remove = 移除
tun-exit-lan = 出口節點旁的區域網路
tun-exit-login = 請先登入並連線。tailscaled 不會儲存登入前所做的選擇。
tun-exit-none = 無
tun-exit-automatic = 自動選擇，不知道是哪一個
tun-exit-online = { $name }，在線
tun-exit-offline = { $name }，離線
tun-exit-gone = { $name } 已不是此網路的出口節點
tun-exit-unsure = { $name }，不知道是否在線
tun-exit-unknown = 未知
tun-exit-search = 依名稱搜尋
tun-exit-nothing = 此網路沒有出口節點。
tun-exit-not-found = 沒有出口節點使用這個名稱。
tun-exit-suggested = 建議

# What is known now
tun-asking = 正在詢問 TUN 服務…
tun-no-layer = TailSocks 的背景程式沒有回應，因此不知道 TUN 的狀態。這並不表示 TUN 或其封鎖已關閉。
tun-absent = TUN 服務尚未安裝或未執行。若它先前已設定封鎖，封鎖可能仍然存在。下方的管理員指令可以結束封鎖。
tun-unknown = 不知道 TUN 服務正在做什麼。這並不表示 TUN 或其封鎖已關閉。
tun-says = 服務或背景程式表示：
tun-state-stopped = TUN 已停止
tun-state-starting = TUN 正在啟動
tun-state-running = TUN 的程序正在執行。這裡不知道它的網路是否正常
tun-state-waiting = TUN 已結束，服務會再次啟動它
tun-state-failed = TUN 無法運作：服務已放棄，或不知道正在執行什麼
tun-state-conflict = 目前無法啟動 TUN：可能有另一個 Tailscale 用戶端正在執行。原因消失後，請再次開啟 TUN
tun-state-other = 此版本不認得的狀態：{ $state }
tun-wanted-on = 擁有者已開啟 TUN。
tun-wanted-off = 擁有者已關閉 TUN。
tun-owner-you = 你是 TUN 的擁有者（{ $owner }）。
tun-owner-other = TUN 的擁有者是另一位使用者（{ $owner }）。只有擁有者可以控制它。
tun-owner-none = TUN 沒有擁有者。管理員必須使用下方的指令指定一位。
tun-owner-unknown = TUN 的擁有者是 { $owner }。不知道那是否是你。
tun-ssh-on = 管理員已在 TUN 中允許 Tailscale SSH。
tun-ssh-off = TUN 中的 Tailscale SSH 已關閉。

# The block now
tun-block-blocking = 封鎖已啟用且 TUN 無法運作，因此無法上網。TUN 恢復運作，或你允許直接連線後，網路就會恢復。瀏覽器也無法開啟登入頁面。
tun-block-on = 封鎖已啟用。其限制列於下方。若 TUN 要求登入，瀏覽器無法開啟其頁面。
tun-block-lan = 封鎖會放行區域網路，但不包含其 DNS。
tun-block-off = 目前沒有封鎖。這並不表示可以直接連線。
tun-block-no-exit = 目前沒有封鎖。服務只會在已選擇出口節點或不確定時設定封鎖。這並不表示可以直接連線。
tun-block-direct = 沒有封鎖，TUN 運作時也一樣，因為已選擇允許直接連線。這並不表示可以直接連線。
tun-block-unknown = 不知道封鎖是否已啟用（{ $block }）。請不要假設它在保護你，也不要假設它已關閉。
tun-block-other-program = 另一個程式已移除封鎖，或把自己的規則放在前面，服務無法復原。流量可能繞過出口節點直接連線。請不要假設封鎖在保護你，也不要假設它已關閉。

# Turning it on and off
tun-on = 開啟 TUN
tun-on-again = 重試
tun-off = 關閉 TUN 並結束封鎖
tun-allow = 允許直接連線
tun-off-hint = TUN 會關閉，其封鎖也隨之結束。封鎖的設定會保留給下次使用。此按鈕在狀態未知時也能使用。若沒有幫助，擁有者可以執行 tailsocks-service off，管理員可以使用下方的指令。
tun-changing = 正在等待服務。關閉 TUN 可能需要超過一分鐘。
tun-error-tun_absent = 沒有任何變更：TUN 服務尚未安裝或未執行。封鎖可能仍然存在
tun-error-tun_no_connection = 沒有任何變更：無法連上 TUN 服務。封鎖可能仍然存在
tun-error-tun_unclear = 不知道 TUN 服務是否已執行此操作。請查看其狀態
tun-error-tun_not_allowed = TUN 服務不允許此操作
tun-error-tun_busy = TUN 服務的請求太多。請在幾秒後重試
tun-error-tun_failed = TUN 服務回報了錯誤
tun-error-tun_bad_request = TUN 服務不接受此請求
tun-error-tun_protocol_mismatch = TUN 服務的版本不同。請更新它和 TailSocks
tun-error-tun_not_owner = 只有 TUN 的擁有者可以執行此操作
tun-error-tun_not_running = 沒有任何變更：TUN 未執行

# The settings
tun-protection-title = 保護
tun-protection = { $os ->
        [linux] Kill switch（未經測試）
        [macos] 部分保護（未經測試）
       *[other] 封鎖（未經測試）
    }
tun-protection-hint = { $os ->
        [linux] 若已選擇出口節點或不確定，服務會設定封鎖，應該只放行通道和限制中列出的項目。預設為關閉。
        [macos] 若已選擇出口節點或不確定，服務會加入 pf 規則。它們只能提供部分保護：電腦啟動時不會生效，且其他程式可以結束它們。請閱讀下方的限制。預設為關閉。
       *[other] 若已選擇出口節點或不確定，服務會設定封鎖，應該只放行通道和限制中列出的項目。預設為關閉。
    }
tun-failure = TUN 無法運作時
tun-failure-block = 封鎖。在 TUN 恢復運作或你允許直接連線之前無法上網
tun-failure-direct = 允許直接連線。沒有封鎖規則，TUN 運作時也一樣
tun-failure-other = 此版本不認得的選項：{ $value }
tun-routes = 缺少路由時，允許 tailscaled 直接連線
tun-routes-hint = 關閉比較安全。這與 tailscaled 自己應該走通道的連線有關，例如 DNS over HTTPS。在系統取得它們的路由之前，這些連線會被拒絕。啟用此設定後，它們會繞過出口節點直接連出去。
tun-lookup = 最後手段：向目前網路的 DNS 查詢你的控制伺服器
tun-lookup-hint = 關閉比較私密。這是為了以名稱指定的自架控制伺服器。若封鎖已啟用且其他方式都找不到伺服器，就會向目前網路的 DNS（例如路由器）查詢這一個名稱，每 10 分鐘最多一次。該 DNS 伺服器，以及能看到那裡明文 DNS 的人，會得知這個名稱。只會使用已記住金鑰的伺服器。
tun-lan = { $os ->
        [windows] 封鎖一律會關閉區域網路。出口節點旁存取區域網路的設定不會改變這一點。
       *[other] 封鎖是否放行區域網路，取決於 tailscaled 在使用出口節點時對區域網路存取的設定。其 DNS 一律關閉。
    }
tun-restarts = 變更可能會重新啟動 TUN，並中斷經過它的連線。
tun-not-owner = 只有擁有者可以開啟 TUN 並變更其設定，且僅限狀態已知時。

# Who can connect to this computer
tun-reachable = 依規則，Tailscale 網路中的裝置可能連到這台電腦上的程式。代理模式的連接埠保護在這裡不適用。

# The questions
tun-consequences = 這台電腦所有使用者的程式屆時都可以直接連線。網站會看到你的真實位址，你的網路業者會看到網站名稱和你連線的位置。若服務無法清理，直接連線仍可能無法使用。
tun-ask-on = 要為整台電腦開啟 TUN 嗎？
tun-ask-on-text = TUN 是實驗性功能，只在虛擬機器中測試過，請勿依賴它。TUN 會變更所有使用者的網路。重新啟動後，若其服務啟動，TUN 會再次開啟。封鎖有下方列出的限制。
tun-ask-disconnect = 要中斷 TUN 的連線嗎？
tun-ask-disconnect-text = TUN 仍保持開啟，但它的網路會中斷。若封鎖已啟用，將無法上網。沒有封鎖時，會發生以下情況：
tun-ask-no-exit = 要在沒有出口節點的情況下繼續嗎？
tun-ask-no-exit-text = TUN 仍連線到它的網路，但網際網路流量不會經過它。封鎖也會結束。若 tailscaled 已遺失出口節點，封鎖會維持到你關閉 TUN 為止。
tun-ask-no-exit-confirm = 不使用出口節點
tun-ask-lan = 要開放區域網路嗎？
tun-ask-lan-text = { $os ->
        [windows] 沒有封鎖時，程式可以連到出口節點旁的區域網路。其中的裝置和路由器會看到這台電腦的連線。封鎖一律會關閉區域網路。
       *[other] 程式可以連到出口節點旁的區域網路，封鎖啟用時也一樣。其中的裝置和路由器會看到這台電腦的連線。封鎖啟用時，其 DNS 仍會關閉。
    }
tun-ask-lan-confirm = 開放
tun-ask-logout = 要登出 TUN 嗎？
tun-ask-logout-text = 這會刪除 TUN 在這台電腦上的登入，連同其設定和出口節點的選擇。刪除這項選擇後，封鎖也會結束，即使控制伺服器沒有回應。若 tailscaled 已遺失出口節點，封鎖會維持到你關閉 TUN 為止。
tun-ask-off = 要關閉 TUN 並允許直接連線嗎？
tun-ask-off-text = TUN 會關閉，重新啟動後仍保持關閉。封鎖會結束。其設定會保留給下次使用。
tun-ask-off-confirm = 關閉並允許
tun-ask-unprotect = 要關閉封鎖嗎？
tun-ask-unprotect-text = 若 TUN 目前無法運作，會立即允許直接連線。若它正常運作，則在每次故障後允許直接連線。
tun-ask-unprotect-confirm = 關閉
tun-ask-direct = TUN 無法運作時要允許直接連線嗎？
tun-ask-direct-text = 封鎖規則會立即結束，即使 TUN 正常運作也一樣。TUN 故障後，程式會直接連線。
tun-ask-direct-confirm = 允許直接連線
tun-ask-routes = 缺少路由時要允許 tailscaled 直接連線嗎？
tun-ask-routes-text = 缺少路由時，tailscaled 所詢問的伺服器會看到你的真實位址，使用 DNS over HTTPS 時還會看到程式查詢的名稱。TUN 會重新啟動，並中斷經過它的連線。
tun-ask-lookup = 要向目前網路的 DNS 查詢你的控制伺服器嗎？
tun-ask-lookup-text = 目前網路的 DNS 伺服器，以及能看到那裡明文 DNS 的人，會得知你的控制伺服器名稱和你的真實位址。只有在封鎖啟用且其他方式都找不到伺服器時才會發生。錯誤的回應無法讓其他伺服器冒充你的伺服器，除非它的金鑰在被記住時就已經是錯的。
tun-ask-lookup-confirm = 允許查詢
tun-cancel = 取消

# The limits of the block. The codes are in go/internal/tunservice/limits.go.
tun-limits = 封鎖的限制
tun-limits-unknown = 服務回應之前，不知道有哪些限制。
tun-limits-none = 服務沒有列出任何限制。這並不表示沒有限制。
tun-other-limit = 此版本不認得的限制：{ $code }
tun-limit-not_at_boot = 電腦啟動時，在服務設定好封鎖之前，流量會直接連線。
tun-limit-boot_needs_unit = 電腦啟動時，由另一個單元設定封鎖。若它已關閉或失敗，在服務啟動之前，流量會直接連線。
tun-limit-boot_not_known = 不知道封鎖在電腦啟動後的最初片刻是否有效。
tun-limit-other_programs_can_end_it = 擁有管理員權限的其他程式可以結束封鎖。
tun-limit-noticed_late = 服務在封鎖被移除或變更後，要過幾秒才會發現。這段期間流量可能直接連線。
tun-limit-gap_after_removal = 若封鎖被移除，在它恢復之前流量會直接連線。已停止的服務不會把它加回來。
tun-limit-root_with_our_group = 封鎖放行的不只是 tailscaled，還有 root 底下屬於 TailSocks 群組的任何程式。
tun-limit-root_with_our_mark = 封鎖會放行 root 底下以和 tailscaled 相同方式標記連線的任何程式。
tun-limit-tailscaled_without_route = 封鎖會放行 tailscaled 的所有連線。系統沒有對應路由時，應該走通道的連線可能繞過通道。
tun-limit-neighbour_discovery_anywhere = 任何程式都可以向任何位址傳送 IPv6 鄰居探索封包。
tun-limit-raw_frames = 封鎖看不到管理員的程式直接寫入網路卡的內容。
tun-limit-bridged_frames = 封鎖看不到橋接器不經路由直接轉送的內容，例如橋接虛擬機器的流量。
tun-limit-virtual_machines_not_known = 不知道封鎖是否涵蓋虛擬機器和容器。
tun-limit-earlier_connections = 在封鎖之前已被其他程式的規則放行的連線會繼續。
tun-limit-lan_closed = 即使允許在出口節點旁存取區域網路，封鎖仍會關閉區域網路。
tun-limit-dns_ports_closed = 在通道之外，連接埠 53 和 853 對 tailscaled 也是關閉的。使用它們的伺服器和裝置在那裡無法連線。
tun-limit-control_by_name = 通道無法運作時，可能無法以名稱找到控制伺服器。TUN 可能因此無法自行恢復。
tun-limit-lookup_exception = 若已啟用向目前網路 DNS 的查詢，查詢進行期間，封鎖會開放該 DNS 伺服器的連接埠 53，能冒充我們的特權程式也一樣可以使用。

# Beside the accounts
tun-more = 更多
tun-details = 詳細資料
tun-accounts = TUN 與代理帳號
tun-accounts-login = TUN 有自己獨立的登入。下方的帳號都不在 TUN 中，也不會在它們之間複製金鑰。
tun-accounts-ports = 代理帳號會與 TUN 同時運作。它們的位址和連接埠維持不變，TUN 本身不會開啟任何代理連接埠。
tun-accounts-traffic = 代理帳號的連線應該經過 TUN 及其出口節點，並在封鎖啟用且 TUN 無法運作時停止。這一點尚未測試。
tun-account = { $name }：SOCKS5 { $socks }，HTTP { $http }
tun-accounts-none = 沒有代理帳號。

# The commands
tun-admin = 管理員指令
tun-admin-hint = { $os ->
        [windows] TailSocks 不會執行這些指令，也不會要求更多權限或密碼。請以系統管理員身分開啟命令提示字元（cmd，不是 PowerShell），並依序輸入這些行。
       *[other] TailSocks 不會執行這些指令，也不會要求密碼。請在終端機中依序輸入這些行。sudo 會要求輸入密碼。
    }
tun-copy = 複製
tun-command-install = 安裝服務
tun-command-install-hint = 以系統管理員身分執行一次，在 TailSocks 套件的「tun」資料夾中。在 Windows 上，請先把 wintun.dll（amd64，來自 wintun.net）放進該資料夾。TailSocks 自己從不執行這些指令。
tun-command-take = 讓這位使用者成為 TUN 的擁有者
tun-command-take-hint = 若 TUN 有另一位擁有者，或其設定無法讀取，這會關閉 TUN 並結束其封鎖。新的擁有者不會取得舊擁有者的節點，設定也會恢復為預設值。
tun-command-ssh_on = 允許 Tailscale SSH
tun-command-ssh_on-hint = 使用 Tailscale SSH 時，控制 TUN 所登入之 tailnet 的人，可以用這台電腦任何使用者的身分登入，包括 root。TUN 的擁有者會選擇那個 tailnet。TUN 可能會重新啟動。
tun-command-ssh_off = 關閉 Tailscale SSH
tun-command-ssh_off-hint = TUN 可能會重新啟動。
tun-command-reset = 停止服務、關閉 TUN 並結束封鎖
tun-command-reset-hint = 適用於服務沒有回應或擁有者無法使用時。流量之後可以直接連線。若第二個指令顯示服務仍在執行，請稍候再執行一次。
tun-command-last_way = 服務的程式消失後結束封鎖
tun-command-last_way-hint = 這只會移除 TailSocks 的規則。流量之後可以直接連線。若服務正在執行，請先停止它，否則它會再次設定封鎖。
tun-mac-leaks-title = macOS：部分保護，有已知的洩漏
tun-mac-leaks = 洩漏：啟動後的最初幾秒、變更 pf 的其他程式、規則被移除後的幾秒。
tun-mac-leaks-more = 在以下情況 pf 規則不會攔下流量：電腦啟動後的最初幾秒；另一個程式取代 pf 的主要規則、把自己的規則放在我們之前，或略過某個網路介面時（此時狀態為「未知」）；規則被移除後、服務把它們放回之前的幾秒內。tailscaled 本身一律可以出去。
tun-reveal = 顯示指令
tun-confirming = 正在等待系統確認…

# TUN via hev
tun-hev-title = 透過 hev 的 TUN
tun-hev-about = hev-socks5-tunnel 把整台電腦的流量送進一個帳戶的 SOCKS5 代理。該帳戶的 tailscaled 仍是沒有管理員權限的一般代理，TUN 服務只執行 hev。名稱由該帳戶解析（包括 MagicDNS）。開啟期間，即使 hev 或代理停止，保護也只允許 tailscaled 本身繞過通道。TUN 一次只能開啟一種模式。尚未在真實系統上測試。{ $os ->
        [macos] macOS 上的已知洩漏：自行綁定到網路介面的你自己的程式，以及你到區域網路的連線，可能繞過通道。
       *[other] {""}
    }
tun-hev-off = 已關閉
tun-hev-guard-unknown = 不確定透過 hev 的 TUN 的保護是否仍在。請關閉它以確定狀態。
tun-hev-stopping = 正在關閉透過 hev 的 TUN
tun-hev-running = 所有流量都經過 { $name }（連接埠 { $port }）
tun-hev-starting = 正在啟動透過 hev 的 TUN
tun-hev-blocked = 透過 hev 的 TUN 未在執行：在它恢復執行或被關閉之前，流量會被封鎖
tun-hev-turn-on = 為此帳戶開啟
tun-hev-turn-off = 關閉透過 hev 的 TUN
tun-hev-lan = 允許程式直接存取本地網路
tun-hev-native-on = 請先關閉 TUN：一次只能開啟一種模式。
