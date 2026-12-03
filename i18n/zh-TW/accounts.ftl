# Messages start with "accounts-".

accounts-several = 所有帳號可以同時連線。
accounts-buttons = 「中斷連線」會離開 tailnet，但代理會繼續執行。「停止」連代理也一併結束，而你仍保持登入。
accounts-choose = 顯示在其他頁面
accounts-chosen = 已顯示在其他頁面
accounts-choose-exit = 選擇出口節點
accounts-settings = 帳號設定
accounts-more = 更多操作：{ $name }
accounts-failed = 無法對這個帳號執行此操作

accounts-state-stopped = 已停止
accounts-state-starting = 啟動中…
accounts-state-waiting = 發生了問題。它很快會再次啟動。
accounts-state-failed = 無法運作，也不會自行再次啟動
accounts-state-no-state = 正在等待控制伺服器。若等很久，請重新登入。
accounts-state-needs-login = 你需要登入
accounts-state-needs-approval = 正在等待 tailnet 的管理員核准這台裝置
accounts-state-disconnected = 已中斷連線
accounts-state-connecting = 連線中…
accounts-state-connected = 已連線
accounts-state-other-user = 這台電腦的另一位使用者正在使用它
accounts-state-unknown = 未知的狀態：{ $state }
accounts-last-known = 最後得知的狀態：{ $state }

accounts-start = 啟動
accounts-start-hint = 啟動這個帳號及其代理
accounts-stop = 停止
accounts-stop-hint = 結束這個帳號及其代理。你仍保持登入。
accounts-connect = 連線
accounts-connect-hint = 連線到 tailnet
accounts-disconnect = 中斷連線
accounts-disconnect-hint = 與 tailnet 中斷連線。代理會繼續執行，但無法連到 tailnet。

accounts-direct = 登入之前，程式會直接連線
accounts-login-direct = 你尚未登入。在登入之前，使用這個帳號代理的程式會不經 Tailscale 直接連線。若要避免這種情況，請停止帳號。
accounts-login = 登入
accounts-login-hint = 取得以瀏覽器登入的連結
accounts-login-sent = 正在等待控制伺服器…
accounts-open-browser = 在瀏覽器中開啟
accounts-new-link = 取得新連結
accounts-new-link-title = 要為「{ $name }」取得新連結嗎？
accounts-new-link-text = 這會中斷正在進行的登入，其連結可能會失效。
accounts-with-key = 使用授權金鑰登入
accounts-key-hint = TailSocks 只會使用這個金鑰一次，不會儲存它。

accounts-socks = SOCKS5
accounts-http = HTTP
accounts-copy = 複製
accounts-copied = 已複製
accounts-close = 關閉
accounts-cancel = 取消

accounts-add = 新增帳號
accounts-new = 新帳號
accounts-name = 名稱
accounts-own-server = 我自己的伺服器，例如 Headscale
accounts-server-address = 控制伺服器的位址（http:// 或 https://）
accounts-more-options = 進階
accounts-with-proxy = 已選擇控制伺服器用的代理
accounts-add-start = 新增並啟動
accounts-unclear-answer = 無法確定帳號是否已新增。無法讀取回應：

accounts-remove = 移除…
accounts-remove-title = 要移除「{ $name }」嗎？
accounts-remove-keys = 這台電腦會刪除帳號的金鑰。這無法復原：若要在這裡再次使用這個帳號，你必須重新新增並以新裝置的身分登入。
accounts-remove-device = 在你於 tailnet 中將它移除之前，這台裝置仍會留在那裡，例如在控制伺服器的管理面板中移除。
accounts-remove-stop-first = 只能移除已停止的帳號。請先停止它。
accounts-remove-now = 移除
