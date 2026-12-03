# Messages start with "diag-".
diag-title = 診斷
diag-tab-state = 狀態
diag-tab-logs = 記錄
diag-tab-report = 報告
diag-close = 關閉
diag-no-service = 與背景程式沒有連線
diag-needs-service = 這需要 TailSocks 的背景程式，但目前沒有與它連線。
diag-old-service = 正在執行的 TailSocks 背景程式可能比此視窗舊，還不認得這項功能。請更換它：按鈕在此視窗頂端，或在設定的「關於 TailSocks」下。

diag-warnings = 警告
diag-warnings-none = Tailscale 沒有回報任何問題
diag-warnings-unknown = 沒有帳號正在執行
diag-health-last-known = 最後已知的警告
diag-since-now = 不到一分鐘
diag-since-minutes = 已持續 { $count ->
        [one] { $count } 分鐘
       *[other] { $count } 分鐘
    }
diag-since-hours = 已持續 { $count ->
        [one] { $count } 小時
       *[other] { $count } 小時
    }
diag-since-days = 已持續 { $count ->
        [one] { $count } 天
       *[other] { $count } 天
    }

diag-checks = 設定檢查
diag-checks-hint = 這些檢查只會查看。不會變更或傳送任何內容。
diag-checks-again = 重新檢查
diag-checks-fine = 沒有問題
diag-checks-fine-count = 正常：{ $count }
diag-checks-problems = 問題：{ $count }
diag-checks-unknown = 未知：{ $count }

diag-report = 報告
diag-report-line = 複製之前你可以先看到內容
diag-report-hint = 包含版本、狀態、設定（只有是、否和數量）、檢查結果以及記錄的最後幾行，不含私人資料。複製之前你可以看到全部內容。TailSocks 不會把它傳送到任何地方。
diag-report-make = 建立報告
diag-report-read = TailSocks 無法辨識所有私人資料。分享之前，請先閱讀報告。
diag-report-copy = 複製

diag-log-service = 背景程式
diag-log-search = 搜尋
diag-log-pause = 暫停
diag-log-continue = 繼續
diag-log-about = 複製與儲存
diag-log-hide = 隱藏私人資料
diag-log-hide-hint = 私人資料會在這裡、搜尋中，以及你複製和儲存的內容中被隱藏。這會隱藏節點金鑰、登入連結、電子郵件位址、tailnet 名稱、這台電腦及其使用者的名稱，以及公開 IP 位址。本機位址（例如 100.64.0.0/10）會保留。其他私人資料也可能保留。用於登入的金鑰和密碼一律會隱藏。
diag-log-not-hidden = 這裡顯示私人資料，複製的內容和檔案也會包含它。
diag-log-copy = 複製所選
diag-log-copy-all = 複製顯示的
diag-log-copy-hint = 點擊一行即可選取。按住 Shift 再點擊，可選取到該行為止所有顯示的行。沒有選取時，會複製所有顯示的行。儲存會包含整份記錄。
diag-log-save = 儲存…
diag-log-older = 載入較舊的行
diag-log-many = 如果行數非常多，此頁面只會保留最新的行。全部的行都保留在檔案中。
diag-log-gap = 有些行遺失：它們在被讀取之前就已被移除。
diag-log-old = 可能有更新的行：與背景程式沒有連線。
diag-log-loading = 正在載入記錄…
diag-log-no-layer = 與背景程式沒有連線
diag-log-no-layer-line = 它負責讀取記錄。它回應後，這些行就會出現。
diag-log-failed = 無法讀取記錄
diag-log-again = TailSocks 每隔幾秒會重試一次。
diag-log-empty = 此記錄是空的
diag-log-empty-line = 新的行會自動出現在這裡。
diag-log-filtered = 篩選條件隱藏了所有行
diag-log-loaded = 已載入的行數：{ $count }
diag-log-reset = 重設
diag-level-all = 所有行
diag-level-warnings = 警告與錯誤
diag-level-errors = 錯誤
diag-level-hint = 層級是依文字內容推測的。沒有已知層級的行一律會顯示。
diag-save-path = 將整份記錄儲存到此檔案（完整路徑）：
diag-save-replace = 取代已存在的檔案
diag-save = 儲存
diag-saved = 已儲存：{ $path }

# The warnings of tailscaled, as on Android.
diag-health-no-derp-connection = 無法連線到中繼
diag-health-no-derp-home = 無法連線到中繼
diag-health-derp-timed-out = 中繼沒有回應
diag-health-derp-region-error = 中繼區域無法使用
diag-health-not-in-map-poll = 無法連到協調伺服器
diag-health-mapresponse-timeout = 協調伺服器沒有回應
diag-health-tls-connection-failed = 安全連線失敗
diag-health-network-status = 沒有網路
diag-health-no-udp4-bind = UDP 無法使用
diag-health-magicsock-receive-func-error = 網路錯誤
diag-health-login-state = 需要登入
diag-health-tailsocks-login-unconfirmed = 登入伺服器尚未確認此次登入
diag-health-dns-forward-failing = Tailscale DNS 沒有回應
diag-health-local-log-config-error = 網路要求上傳記錄
diag-health-local-log-config-error-text = 此網路要求其裝置上傳記錄。TailSocks 絕不會這麼做，因此它的 tailscaled 會中斷連線。網路管理員可以關閉網路流量記錄。
diag-health-tailsocks-exit-guard = Kill Switch 正在封鎖流量
diag-health-tailsocks-exit-guard-text = 經由所選出口節點沒有可用的路由，因此 TailSocks 正在封鎖會繞過它的流量。如果你在連線時看到這個訊息，請稍等一下。如果持續出現，請選擇另一個出口節點或將它關閉。沒有出口節點時，網站會看到這台裝置的位址。
diag-health-tailsocks-exit-guard-dns = DNS 請求正在直接送出
diag-health-tailsocks-exit-guard-dns-text = DNS 無法經由出口節點運作，因此 TailSocks 依你的允許從這台裝置查詢。DNS 伺服器可以看到網站名稱和這台裝置的位址。連到網站的連線仍然不會繞過出口節點。

# The checks. A Go test compares these with go/internal/doctor/findings.go.
diag-check-check-not-finished = 此檢查未能及時完成。
diag-check-check-not-finished-advice = 請重試。磁碟或網路資料夾可能沒有回應。
diag-check-check-failed = 此檢查失敗：{ $reason }
diag-check-layer-ok = TailSocks 的背景程式與此程式的版本號相同（{ $version }）。
diag-check-layer-old = 正在執行的 TailSocks 背景程式（{ $version }）比此程式（{ $client }）舊。
diag-check-layer-old-advice = 請點擊 TailSocks 視窗頂端的「更換」。如果 tailscaled 或其啟動設定已變更，執行中的帳號會重新啟動一次，其連線會短暫中斷。
diag-check-layer-new = 此程式（{ $client }）比正在執行的 TailSocks 背景程式（{ $version }）舊。
diag-check-layer-new-advice = 請啟動此程式的新版本。
diag-check-layer-unknown = 無法比較版本。背景程式：{ $version }，此程式：{ $client }
diag-check-tailscaled-ok = TailSocks 的 tailscaled 存在（{ $version }）。
diag-check-tailscaled-missing = 缺少 tailscaled：{ $path }
diag-check-tailscaled-missing-advice = 請重新安裝 TailSocks。
diag-check-tailscaled-other = TailSocks 旁邊的 tailscaled 不是為它製作的（{ $version }）。它不認得 Kill Switch。
diag-check-tailscaled-other-advice = 請重新安裝 TailSocks。
diag-check-tailscaled-version = tailscaled 的版本是 { $version }，但 TailSocks 需要 { $wanted }。
diag-check-tailscaled-version-advice = 請重新安裝 TailSocks。
diag-check-tailscaled-unknown = 不知道 tailscaled 的版本：{ $reason }
diag-check-daemon-ok = 正在執行的 tailscaled 版本正確（{ $version }）。
diag-check-daemon-other = 正在執行的 tailscaled 不是為 TailSocks 製作的（{ $version }）。它不認得 Kill Switch。
diag-check-daemon-other-advice = 請停止此帳號後再重新啟動。這會中斷經由其代理的連線。
diag-check-daemon-version = 正在執行的 tailscaled 版本仍是 { $version }，而不是 { $wanted }。
diag-check-daemon-version-advice = 請停止此帳號後再重新啟動。這會中斷經由其代理的連線。
diag-check-daemon-unknown = 不知道正在執行的 tailscaled 的版本：{ $reason }
diag-check-rights-ok = 只有你可以開啟資料夾。
diag-check-rights-open = 不只有你擁有此項目的權限：{ $path }。這台電腦的其他使用者可能可以查看或變更其中的內容。
diag-check-rights-open-advice = 請只允許你自己開啟資料夾。
diag-check-rights-owner = 這屬於另一位使用者：{ $path }
diag-check-rights-owner-advice = 請讓自己成為擁有者。以系統管理員身分啟動後會發生這種情況。
diag-check-rights-unknown = 不知道誰可以開啟資料夾：{ $reason }
diag-check-write-ok = 資料夾的權限允許寫入。
diag-check-write-no = TailSocks 可能無法寫入 { $path }
diag-check-write-no-advice = 請允許自己寫入該處，並確認磁碟不是唯讀。
diag-check-write-unknown = 不知道 TailSocks 是否可以寫入其資料夾：{ $reason }
diag-check-space-ok = 資料夾有 { $free } MB 的可用空間。
diag-check-space-low = 資料夾只有 { $free } MB 的可用空間。沒有空間就無法儲存設定和金鑰。
diag-check-space-low-advice = 請釋放一些空間。
diag-check-space-unknown = 不知道可用空間：{ $reason }
diag-check-place-ok = 資料夾位於本機磁碟，而不是 OneDrive 或 iCloud Drive 的已知資料夾中。
diag-check-place-network = 資料夾位於網路資料夾（{ $name }）中。設定和金鑰在那裡可能會遺失。
diag-check-place-network-advice = TailSocks 執行期間請勿移動任何內容。請先將它連同其帳號一起關閉。
diag-check-place-cloud = 資料夾位於 { $name } 中。這會複製金鑰，而兩台電腦絕不能使用相同的金鑰。
diag-check-place-cloud-advice = TailSocks 執行期間請勿移動任何內容。請先將它連同其帳號一起關閉。
diag-check-place-unknown = 不知道資料夾是否位於本機磁碟：{ $reason }
diag-check-ports-unknown = 不知道哪些連接埠正在使用：{ $reason }
diag-check-port-ours = 此帳號的 tailscaled 使用它的連接埠 { $port }。
diag-check-port-free = 連接埠 { $port } 是空閒的。
diag-check-port-others-unknown = 你的程式都沒有使用連接埠 { $port }。系統不會說明其他使用者的程式是否使用它。
diag-check-port-others-unknown-advice = 如果有，帳號啟動時會告訴你。
diag-check-port-missing = tailscaled 正在執行，但沒有任何東西在監聽它的連接埠 { $port }。
diag-check-port-missing-advice = 如果它不是剛啟動，請查看它的記錄。
diag-check-port-busy = 另一個程式使用連接埠 { $port }：{ $process }
diag-check-port-busy-advice = 請結束該程式。在此之前，此帳號可能無法啟動。
diag-check-port-busy-unknown = 另一個程式使用連接埠 { $port }。不知道它的名稱。
diag-check-port-busy-unknown-advice = 它可能屬於另一位使用者。在它結束之前，此帳號可能無法啟動。
diag-check-port-user-unknown = 連接埠 { $port } 正在使用中。不知道是否由此帳號的 tailscaled 使用。
diag-check-port-account-unknown = 不知道誰應該使用連接埠 { $port }，因為不知道此帳號的 tailscaled：{ $reason }
diag-check-tailscale-none = 沒有其他 Tailscale 用戶端的跡象。
diag-check-tailscale-installed = 已安裝另一個 Tailscale 用戶端，但它沒有執行：{ $what }
diag-check-tailscale-running = 另一個 Tailscale 用戶端正在執行：{ $what }。兩者可以同時使用。
diag-check-tailscale-running-advice = 這台電腦可能會以相似的名稱在同一個網路中出現兩次。如果另一個用戶端使用出口節點或前往其他網路的路由，TailSocks 的連線也會經過它們。
diag-check-tailscale-unclear = 不知道此 tailscaled 是否屬於 TailSocks：{ $what }。{ $reason }
diag-check-tailscale-unknown = 不知道另一個 Tailscale 用戶端是否正在執行：{ $reason }
diag-check-netbird-running = NetBird 正在執行：{ $what }。TailSocks 可與它並行運作。
diag-check-netbird-running-advice = 兩者可能都使用 100.64.0.0/10 的位址。啟用 Kill Switch 時，除非你在設定的 Kill Switch 下允許 NetBird 的網路，否則 TailSocks 會拒絕 NetBird 的位址。
diag-check-clock-maybe-wrong = tailscaled 表示伺服器的憑證在此時間無效。這台電腦的時鐘可能不正確。
diag-check-clock-maybe-wrong-advice = 請檢查日期、時間和時區。
diag-check-byedpi-ok = 此套件的 ByeDPI 存在。
diag-check-byedpi-missing = 有帳號使用此套件的 ByeDPI，但它不存在或無法執行。沒有它，帳號不會啟動。
diag-check-byedpi-missing-advice = 請重新安裝 TailSocks。如果此套件沒有 ByeDPI，請在帳號的設定中選擇它的程式，或在那裡關閉 ByeDPI。
diag-check-share-ok = 其他裝置可以使用的共享資料夾：{ $count } 個。誰可以讀取或變更它們由網路規則決定。
diag-check-share-shields = 資料夾已分享，但帳號封鎖了傳入連線，因此沒有人能連到它們。
diag-check-share-problem = 資料夾分享已開啟，但沒有分享任何資料夾：{ $reason }
diag-check-share-problem-advice = 共享資料夾頁面會說明可以怎麼做。
diag-check-share-folder = 已不存在或無法使用的共享資料夾：{ $count } 個
diag-check-share-folder-advice = 請將它們恢復，或從共享資料夾中移除。
diag-check-share-new = 被其他程式新增或變更的資料夾：{ $count } 個。它們未被分享。
diag-check-share-new-advice = 請在共享資料夾頁面查看它們。在那裡同意或移除它們。
diag-check-lan-open = 代理已在以下位址對區域網路開放：{ $addresses }。那裡的每個人都可以連線，但需要密碼，而密碼是未加密傳送的。
diag-check-lan-closed = 代理已在 { $address } 對區域網路關閉：{ $reason }
diag-check-lan-closed-advice = 如果這是你指的網路，請在代理設定中重新開放該位址。在這台電腦上它們仍可運作。
diag-check-lan-unknown = 不知道代理是否在 { $address } 對區域網路開放。
diag-check-lan-problem = 來自區域網路的存取有問題：{ $reason }
diag-check-lan-problem-advice = 在解決此問題之前，請在代理設定中將它關閉。
diag-check-dpi-both = 帳號已開啟 ByeDPI，而此程式也會變更連線以繞過封鎖：{ $what }。兩者一起可能會使連線中斷。
diag-check-dpi-both-advice = 如果無法連到控制伺服器，請關閉其中一個。
diag-check-dpi-other = 此程式會變更連線以繞過封鎖：{ $what }。所有帳號都已關閉 ByeDPI，因此它們不會互相干擾。
diag-check-dpi-unknown = 帳號已開啟 ByeDPI。不知道其他程式（例如 zapret 或 GoodbyeDPI）是否也會變更連線：{ $reason }
