# Messages start with "ports-". Ports are text, so that no language writes
# them like an amount.
ports-title = 代理的連接埠
ports-hint = 每個帳號在 127.0.0.1 上都有自己的 SOCKS5 和 HTTP 連接埠，它們絕不會自行變更。請輸入 1024 到 65535 之間且沒有其他程式使用的數字，或讓 TailSocks 選擇空閒的連接埠。它只會選擇一次，之後就保持不變。
ports-now = SOCKS5 { $socks }，HTTP { $http }
ports-unknown = 不知道連接埠
ports-save = 儲存…
ports-free = 選擇空閒的…
ports-wrong = 連接埠必須是 1024 到 65535 之間的數字。
ports-same = SOCKS5 和 HTTP 不能使用相同的連接埠 { $port }。
ports-used = 連接埠 { $port } 屬於帳號「{ $name }」，即使該帳號已停止也一樣。
ports-changing = 正在變更連接埠。如果帳號正在執行，之後會重新啟動。這需要幾秒鐘。
ports-question = 要變更「{ $name }」的連接埠嗎？
ports-change = { $proxy }：{ $old }，改為連接埠 { $port }
ports-change-free = { $proxy }：{ $old }，改為另一個由 TailSocks 選擇的空閒連接埠
ports-restart = 帳號會重新啟動一次，所有經由其代理的連線都會中斷。如果無法啟動，它會保持停止並說明原因。新的連接埠會保留，你可以再次變更。
ports-stopped = 帳號已停止，且不會啟動。
ports-programs = 你用舊連接埠設定的程式不會跟著更新。請在其中輸入新的連接埠。這也包括已複製的位址和指令、含連接埠的 SSH 設定，以及 HTTP_PROXY 等變數。另一個程式可能取得舊的連接埠，並因此收到它們的連線。
ports-system = 如果此帳號已開啟系統代理，它會保留舊的 HTTP 連接埠。TailSocks 會一直警告你，直到你在「應用程式」頁面還原舊的設定。之後你可以用新的連接埠再次開啟。
ports-browser = 請關閉 TailSocks 為此帳號開啟的瀏覽器視窗，然後重新開啟。
ports-control = 如果帳號透過此帳號連線到其控制伺服器，請在那裡以及已儲存的代理中也變更連接埠。
ports-confirm = 變更

# 帳戶的 HTTP 代理可以關閉。SOCKS5 一律開啟。
http-title = HTTP 代理
http-use = HTTP 代理
http-use-hint = SOCKS5 一律開啟，是主要方式：瀏覽器、系統、程式和檢查都優先使用它。HTTP 代理只供無法使用 SOCKS5 的程式使用，例如代理設有密碼時的瀏覽器。關閉後，tailscaled 會不帶它啟動。連接埠仍為此帳戶保留，再次開啟時維持不變。
http-line-on = 已開啟，連接埠 { $port }
http-line-off = 已關閉，連接埠 { $port } 已保留
http-line-off-new = 已關閉
apps-http-off = 已關閉
apps-http-off-hint = 此帳戶的 HTTP 代理已關閉。SOCKS5 一律開啟。如果程式需要，請在設定的「本機代理」中開啟 HTTP 代理。
apps-env-all = ALL_PROXY 使用 SOCKS5，並透過代理解析名稱。有些程式會忽略它。
apps-env-no-http = HTTP 代理已關閉，所以沒有 HTTP_PROXY 和 HTTPS_PROXY。只認得這兩個變數的程式需要 HTTP 代理：請在設定的「本機代理」中開啟。
apps-needs-http-button = 開啟 HTTP 代理
apps-browser-needs-http = 代理設有密碼。此瀏覽器無法登入 SOCKS5，因此需要 HTTP 代理，但它已關閉。
apps-system-needs-http = 代理設有密碼。系統沒有 SOCKS5 登入，因此系統代理需要帳戶的 HTTP 代理，但它已關閉。
home-proxy-socks = SOCKS5:{ " " }{ $name }
backup-risk-http = HTTP 代理將被開啟。此電腦的另一個連接埠會提供第二種代理協定，發現它的程式可以使用。
apps-system-socks-note = 系統將使用 SOCKS5 代理。有些程式會忽略系統的 SOCKS 設定而直接連線；對它們請使用瀏覽器設定檔或終端機設定。
more-open-http-off = 此帳戶的 HTTP 代理已關閉，沒有可開放的內容。請先在上方開啟。
