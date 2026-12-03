# Messages start with "protection-".

# The proxies' password
protection-password = 代理密碼
protection-password-set = 已為 SOCKS5 和 HTTP 設定
protection-password-none = 未設定：這裡的所有使用者都可以使用代理
protection-password-none-old = 未設定：tailnet 也可能連到代理
protection-password-off = 沒有密碼時，這台電腦的其他使用者可以使用這個帳號的兩個代理。tailnet 中的裝置只能使用你在「本機代理」中對它們開放的代理。
protection-password-off-old = 沒有密碼時，這台電腦的其他使用者可以使用這個帳號的兩個代理。tailnet 中獲准連到這台電腦的裝置也可以，除非已封鎖連入連線。
protection-password-on = 使用者名稱和密碼適用於兩個代理，SOCKS5 和 HTTP。
protection-password-limits = 有些程式無法傳送代理密碼。例如，以 Chromium 為基礎的瀏覽器無法對 SOCKS5 傳送密碼，Windows 的系統代理則完全無法傳送。
protection-password-udp = 密碼對透過 SOCKS5 的 UDP 保護較弱：SOCKS5 只會檢查程式的 IP 位址和連接埠。若程式沒有指定它的連接埠，這台電腦上的另一個程式可能在它第一次請求之前取而代之。在少數情況下，另一個帳號 tailnet 中的裝置也可能這麼做。
protection-password-udp-title = 透過 SOCKS5 的 UDP
protection-password-udp-short = 未受到 tailnet 的保護
protection-password-udp-off = SOCKS5 已對 tailnet 開放，且其 UDP 的保護已關閉。這個帳號 tailnet 中的另一台裝置可能不用密碼就透過代理傳送資料，或取得程式的回應。保護設定在「本機代理」中。
protection-password-visible = 你自己使用者身分的程式仍然可以讀取密碼：在執行中 tailscaled 的環境變數中，以及在帳號資料夾裡它的檔案中。
protection-restarts = 每次變更時，若這個帳號正在執行，會重新啟動一次，其連線也會中斷。
protection-password-generate = 建立
protection-password-regenerate = 建立新的
protection-password-own = 你自己的密碼
protection-password-enter = 輸入…
protection-password-see = 目前的密碼
protection-password-show = 顯示
protection-password-hide = 隱藏
protection-password-without = 不使用密碼來使用代理
protection-password-remove = 移除
protection-user = 使用者名稱
protection-secret = 密碼
protection-unclear = 無法從回應中讀取密碼。

# On the accounts page
protection-urls = 代理需要使用者名稱和密碼。這些按鈕會複製完整的位址，而其中包含密碼：
protection-url-socks = 複製含密碼的 SOCKS5 URL
protection-url-http = 複製含密碼的 HTTP URL
protection-url-copied = 已連同密碼複製

# On the devices page
protection-ssh = 沒有可複製的 SSH 指令：這些代理需要密碼。nc 無法傳送密碼，而且缺少 tailsocks 程式。

# The kill switch
protection-kill-switch = Kill switch
protection-kill-hint = 已選擇出口節點但沒有經過它的路由時，透過這個帳號代理的連線和名稱查詢都會被拒絕。否則它們會直接連出去。
protection-kill-limits = 它無法保護不使用這些代理的程式。這個帳號的 tailscaled 停止後也沒有任何保護：此時代理已關閉，若程式的設定如此，就可能直接連線。
protection-around = 允許繞過出口節點
protection-around-on = 可以繞過出口節點
protection-needs = 請先開啟 kill switch
protection-kill-dns = 出口節點找不到時的公開名稱
protection-kill-dns-hint = 公開名稱會直接查詢，但只在經過出口節點的所有方式都失敗之後。此時區域網路、它的 DNS 伺服器和公開 DNS 伺服器可能會看到這些名稱和這台電腦的位址。連線仍會被封鎖。
protection-kill-cgnat = 100.64.0.0/10 中的其他網路
protection-kill-cgnat-hint = 適用於位址與 Tailscale 相同的網路，例如你的網路業者的網路。這個範圍中 tailnet 裡沒有任何裝置使用的位址，會繞過出口節點直接連線。
protection-kill-search = 使用這台電腦搜尋網域的名稱
protection-kill-search-hint = 找不到的名稱會再加上搜尋網域重試，例如 nas.office 之後會試 nas.office.company.example。較長的名稱（也可能屬於另一個網路）之後可能會繞過出口節點被直接查詢。若不啟用，請寫出這類名稱的完整形式。不含點的名稱仍和以前一樣運作。

# Its state in a few words, and as a whole
protection-short-off = kill switch 已關閉
protection-short-ready = 已開啟，且已選擇出口節點
protection-short-no-exit = 沒有出口節點，因此沒有任何保護
protection-short-blocking = 封鎖中：沒有路由
protection-short-direct-dns = 名稱已繞過出口節點被查詢
protection-short-not-running = 沒有任何保護：tailscaled 未執行
protection-short-unknown = 不知道是否有效
protection-kill-not-running = 這個帳號的 tailscaled 未執行，因此 kill switch 目前沒有保護任何東西。
protection-kill-unknown = 不知道 kill switch 目前是否有效。
protection-kill-no-exit = kill switch 已開啟，但未選擇出口節點，因此連線可能直接連出去。
protection-kill-ready = kill switch 已針對所選的出口節點開啟。tailscaled 沒有回報它目前正在封鎖任何內容。
protection-kill-blocking = kill switch 正在封鎖連線：沒有經過所選出口節點的路由。請選擇另一個出口節點，或將它關閉。
protection-kill-direct-dns = DNS 無法經由出口節點運作。最近一分鐘內，名稱依設定中的允許直接查詢。
