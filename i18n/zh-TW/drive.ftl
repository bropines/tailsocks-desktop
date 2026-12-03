# Messages start with "drive-".
drive-title = 共用資料夾
drive-line = 其他裝置分享的內容（Taildrive）
drive-tab-folders = 資料夾
drive-tab-downloads = 下載
drive-none-here = 不知道這個帳號有哪些共用資料夾

# Folders
drive-devices = 裝置
drive-unknown = 不知道這裡有什麼
drive-asking = 詢問中…
drive-refresh = 重新整理
drive-up = 上一層
drive-open = 開啟
drive-download = 下載
drive-first = 第一頁
drive-next = 下一頁
drive-no-more = 後面沒有內容了
drive-skipped = 因名稱無法使用而未顯示：{ $count }
drive-empty = 這個資料夾是空的
drive-no-devices = 目前沒有裝置與你共用資料夾
drive-no-devices-help = 離線的裝置不會列在這裡。
drive-no-shares = 這台裝置沒有與你共用任何資料夾

# Why a folder or a file could not be had. The end is the layer's code.
drive-no-shares-help = 擁有者可能沒有分享任何資料夾，或是網路的規則不讓你看到它們。
drive-problem-other = 無法完成
drive-problem-not_connected = 這個帳號未連線
drive-problem-not_allowed = 網路不允許這台裝置使用 Taildrive
drive-help-not_allowed = 請洽管理員，請他在存取規則中允許。
drive-problem-denied = 網路的規則不讓你進入這裡
drive-help-denied = 請洽管理員，請他授予這個資料夾的存取權。
drive-problem-not_found = 已經不在那裡了
drive-help-not_found = 它可能已被移動，或不再與你共用。
drive-problem-offline = 裝置已離線
drive-help-offline = 請開啟並連線它，然後再試一次。
drive-problem-unreachable = 裝置不提供它的檔案
drive-help-unreachable = 在 Windows 和 macOS 上，它的 Tailscale 應用程式必須開啟。手機可能正在休眠。
drive-problem-timeout = 沒有及時收到回應
drive-help-timeout = 裝置可能正在休眠，或連線很慢。
drive-problem-too_large = 這個資料夾的內容太多，無法顯示
drive-problem-broken = 連線過早結束
drive-help-broken = 請確認帳號和裝置都已連線，然後再試一次。
drive-problem-not_folder = 這是檔案，不是資料夾
drive-help-not_folder = 請開啟它所在的資料夾，並在那裡下載。
drive-problem-exists = 這裡已有同名項目
drive-help-exists = 請換一個名稱。
drive-own-server = 你自己的伺服器（例如 Headscale）可能沒有 Taildrive。
drive-rules-info =
    Taildrive 需要網路存取規則的許可。只有管理員可以變更這些規則。
    這台裝置需要屬性 drive:access，而負責分享的裝置需要 drive:share。
    還必須有一條從這台裝置到負責分享的裝置、使用 tailscale.com/cap/drive 的授權。它會指明你可以看到哪些資料夾，以及你是否可以變更它們。

# Downloads
drive-save-to = 儲存到
drive-save-info =
    在你選擇其他資料夾之前，這是帳號的 Taildrop 資料夾。
    已經存在的檔案絕不會被取代。在 Windows 和 macOS 上，下載的檔案會標示為來自網際網路的檔案。
    若下載中斷，會從頭開始。帳號停止、中斷連線或登出時，下載也會停止。
drive-taildrop-folder = Taildrop 資料夾
drive-use = 使用
drive-no-downloads = 尚未下載任何內容
drive-queued = 等待中
drive-loading = 下載中
drive-done = 已下載
drive-failed = 未下載
drive-canceled = 已取消

# A whole folder
drive-whole = 這整個資料夾
drive-whole-count = 下載…
drive-whole-yes = 下載資料夾
drive-whole-info =
    TailSocks 會先計算資料夾中有什麼，然後詢問你。若開始時內容變多了，就不會下載任何東西。
    所有內容都會放進新的資料夾，不會取代任何東西。已儲存的內容會保留，即使你取消也一樣。
    連結看起來像一般的檔案和資料夾，因為由另一台裝置負責跟隨它們。若某個連結指回上層的資料夾，就會超出限制，該資料夾不會被下載。
drive-whole-counting = 正在計算資料夾中的內容…
drive-whole-found = 檔案：{ $files }，資料夾：{ $folders }，共 { $size }
drive-whole-skipped = 因名稱無法使用或大小未知而未下載：{ $count }
drive-whole-unlisted = 無法讀取而會是空的資料夾：{ $count }
drive-whole-to = 儲存到：{ $folder }
drive-whole-new = 所有內容都會放進新的資料夾。不會取代任何東西。
drive-whole-limits = 一次最多 { $entries } 個檔案和資料夾、{ $depth } 層資料夾深度，共 { $size }
drive-whole-over = 這個資料夾的內容超過一次能下載的量。請開啟它，並逐一下載其中的資料夾。
drive-whole-nothing = 沒有儲存任何內容
drive-whole-saved = 已儲存：檔案 { $files }／{ $all-files }，資料夾 { $folders }／{ $all-folders }
drive-whole-left-out = 已略過（無法使用或已變更）：{ $count }
drive-whole-failed = 無法下載的檔案：{ $count }
drive-whole-unread = 無法讀取的空資料夾：{ $count }

# For other programs
drive-tab-proxy = 其他程式
drive-proxy = 供其他程式使用的 WebDAV
drive-proxy-hint = 這台電腦上的其他程式可以開啟共用資料夾，例如檔案管理員或播放器。它們需要下方的位址、使用者名稱和密碼。
drive-proxy-only = 代理只會連到這個帳號的共用資料夾。它只監聽 127.0.0.1，並有自己的連接埠。任何 tailnet 都無法連到該連接埠，也沒有任何設定可以開放它。
drive-proxy-closed = 帳號已連線且 TailSocks 在背景執行時，它就會運作，即使視窗已關閉。TUN 沒有這項功能。
drive-proxy-read-only = 唯讀
drive-proxy-read-only-hint = 這樣程式只能開啟和下載檔案。網路的規則也可以禁止變更。
drive-proxy-again = 無法開啟
drive-proxy-unknown = 狀態未知
drive-proxy-off = 已關閉
drive-proxy-starting = 等待到沒有 tailnet 能連到它的連接埠
drive-proxy-waits = 已開放，但帳號未連線
drive-proxy-open = 已開放，可變更
drive-proxy-open-read = 已開放，唯讀
drive-proxy-working = 儲存中…

drive-proxy-ask-open = 要對其他程式開放共用資料夾嗎？
drive-proxy-yes-open = 開放
drive-proxy-ask-write = 要讓其他程式變更檔案嗎？
drive-proxy-yes-write = 允許變更
drive-proxy-can-write = 這台電腦上的程式將可以讀取、變更和刪除其他裝置上的檔案，就像你在這台裝置上操作一樣。TailSocks 不會每次都詢問。
drive-proxy-can-read = 這台電腦上的程式將只能讀取其他裝置上的檔案，就像這台裝置一樣。它們無法變更任何內容。
drive-proxy-who = 每個知道密碼的程式都可以這麼做，包括這台電腦上其他使用者的程式。代理只監聽 127.0.0.1，所以其他電腦無法連到它。
drive-proxy-rules = 網路的規則決定哪些資料夾可以開啟和變更。只有在你信任取得密碼的程式時才開啟此項。
drive-proxy-store = TailSocks 會產生隨機密碼，並儲存在只有你能讀取的檔案中。程式也可能會儲存這個密碼。

drive-proxy-address = 位址
drive-proxy-programs = 這個位址會通往你的網路，再到各裝置及其共用資料夾。透過它開啟的檔案可能不會被標示為來自網際網路的檔案，所以執行之前請先檢查。
drive-proxy-mac = macOS：在 Finder 中選擇「前往」→「連接伺服器」，並輸入這個位址。
drive-proxy-linux = Linux：在檔案管理員中使用這個位址，並以 dav:// 取代 http://（KDE 使用 webdav://）。
drive-proxy-windows = Windows：檔案總管不會把密碼傳送到這樣的位址，而為整台電腦變更這一點並不安全。請使用可以這麼做的程式，例如 WinSCP 或 rclone。 或者使用下方的「磁碟」，需要 WinFsp。
drive-proxy-user = 使用者名稱
drive-proxy-password = 密碼
drive-proxy-copy = 複製
drive-proxy-new-password = 新密碼
drive-proxy-new-port = 新連接埠
drive-proxy-replace = 更換…
drive-proxy-ask-password = 要更換密碼嗎？
drive-proxy-ask-port = 要更換連接埠嗎？
drive-proxy-yes-new = 更換
drive-proxy-new-password-text = 舊密碼會立即失效。請在你的程式中輸入新密碼。
drive-proxy-new-port-text = 位址會改變。請在你的程式中輸入新位址。在確定 TailSocks 沒有任何東西使用舊連接埠之前，它會繼續對 tailnet 保持關閉。
drive-proxy-breaks = 其他程式的連線會被切斷，正在複製的檔案可能會不完整。

drive-guard = 供其他程式使用的 WebDAV
drive-guard-redirects = 封鎖來自裝置的重新導向
drive-guard-redirects-hint = 若裝置嘗試把程式導向另一個位址，程式會改為收到錯誤。TailSocks 本身絕不會跟隨這種重新導向。
drive-guard-redirects-off = 關閉：裝置可以把程式導向其他位址
drive-guard-redirects-ask = 要允許來自裝置的重新導向嗎？
drive-guard-redirects-risk = 被變更過的裝置可以把程式導向另一台裝置或外部網站，繞過出口節點和 kill switch。不夠謹慎的程式也可能把它的 WebDAV 密碼送到那裡。
drive-guard-pages = 保護在瀏覽器中開啟的頁面
drive-guard-pages-hint = 來自共用資料夾的頁面無法執行指令碼或載入其他檔案。這使用與 Tailscale 相同的規則。其他程式會忽略這些規則。
drive-guard-pages-off = 關閉：只套用裝置本身對頁面的規則
drive-guard-pages-ask = 要停止保護頁面嗎？
drive-guard-pages-risk = 若瀏覽器知道 WebDAV 密碼，從一個共用資料夾開啟的頁面可以讀取或變更其他資料夾中的檔案。
drive-guard-yes = 關閉
