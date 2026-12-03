# Messages start with "own-".
own-title = 我的共享資料夾
own-info = 網路中的其他裝置可以讀取這些資料夾，若規則允許，也能修改。在那些裝置上，它們位於 Taildrive 中。
own-info-when = 只有在 TailSocks 與此帳號執行時，資料夾才可使用。即使視窗關閉，TailSocks 仍會在背景運作。檔案是以你在這台電腦上的權限開啟的。
own-none-here = 此版本的背景程式無法共享資料夾
own-line-off = 未共享任何內容
own-line-none = 已開啟，但目前沒有共享任何資料夾
own-line-on = 資料夾已共享
own-line-problem = 目前無法共享資料夾
own-line-unknown = 不知道可以共享什麼，因此什麼都不共享
own-switch = 共享資料夾
own-add-first = 請先新增資料夾
own-impossible = 目前無法進行，原因見上方
own-asking = 詢問中…
own-not-known = 不知道有哪些資料夾

# Why nothing can be shared. The end is the layer's code.
own-problem = 共享無法運作
own-problem-other = 目前無法共享資料夾
own-problem-not_connected = 帳號未連線
own-help-not_connected = 請啟動並連線帳號。之後資料夾會再次共享。
own-problem-share_not_allowed = 網路不允許此裝置共享
own-help-share_not_allowed = 網路管理員可以在存取規則中賦予此裝置 drive:share 屬性 (nodeAttrs)。
own-problem-share_root = TailSocks 以 root 身分執行
own-help-share_root = 這也會共享只有 root 能讀取的檔案。請以一般使用者身分啟動 TailSocks。
own-problem-share_core = 不確定正在執行的是哪個 tailscaled
own-help-share_core = 另一個 tailscaled 可能會嘗試使用 sudo 與 su。請停止帳號後再重新啟動。
own-problem-share_failed = 發生錯誤，TailSocks 會再試一次
own-problem-share_consent = 無法讀取你已同意的內容
own-help-share_consent = 目前不共享任何內容。若問題未消失，請關閉共享後重新開始。
own-problem-share_running = 可能仍有變更正在進行
own-help-share_running = 存取已結束。但其他裝置開始的操作（例如複製、移動或刪除）尚未結束，或是資料夾的伺服器尚未關閉。也許有磁碟機沒有回應。在此之前不會共享任何內容。若一直無法結束，請檢查你的磁碟機並重新啟動電腦。
own-problem-share_unsaved = 無法儲存
own-help-share_unsaved = 存取已結束，但下次 TailSocks 啟動時可能會再次共享某些內容。請檢查磁碟是否還有可用空間，然後關閉共享。

# If what was agreed to cannot be read
own-reset = 關閉並重新開始
own-reset-info = 若問題無法自行消失，請使用此項。
own-reset-button = 關閉…
own-reset-ask = 要關閉共享並重新開始嗎？
own-reset-ask-yes = 關閉並忘記
own-reset-ask-lost = TailSocks 會忘記你同意過哪些資料夾，以及清單中的名稱各對應哪個資料夾。
own-reset-ask-again = 若要再次共享，請從清單中移除每個名稱，並重新新增其資料夾。資料夾本身與其中的檔案維持不變。
own-reset-ask-file = 無法讀取的檔案也會保留在此帳號的資料目錄中，名稱為 drive-shares.damaged.json。同名的舊檔案會被取代。

own-shields = 傳入連線已被封鎖
own-shields-line = 沒有人能存取這些資料夾
own-shields-info = 此帳號封鎖了傳入連線，因此目前沒有人能存取這些資料夾。一旦你允許這類連線，它們就能被存取。

# The folders
own-folders = 資料夾
own-empty = 資料夾
own-empty-line = 目前沒有任何項目
own-served = 已共享
own-off = 目前未共享
own-new = 未共享：由其他程式新增或變更
own-gone = 資料夾已不存在
own-denied = 無法讀取資料夾
own-ours = 絕不共享：它屬於 TailSocks
own-silent = 資料夾沒有回應
own-unknown = 未知
own-agree = 有新的資料夾
own-agree-line = 其他程式新增或變更了它們
own-agree-info = TailSocks 只會共享你同意過的資料夾。其他程式新增了這個資料夾，或變更了它指向的位置。你可以同意清單中的所有資料夾，或移除不需要的。
own-agree-button = 查看並同意…
own-again = 清單與存取
own-again-info = 若有人變更了網路或資料夾的規則，請重新整理清單以查看。
own-removed = 此資料夾已不在清單中

# A new folder
own-add = 新增資料夾
own-add-line = 你會先看到誰將有權存取
own-add-info = 請選擇一個存在的資料夾。在你同意之前不會共享任何內容。若共享原本是關閉的，先前的資料夾也會再次共享。
own-folder = 資料夾
own-folder-none = 未選擇資料夾
own-bad-path = 此資料夾的名稱無法使用
own-name = 給其他人看的名稱
own-name-info = 其他人會以此名稱看到該資料夾。可使用拉丁字母、數字、空格、_ 與括號。大寫字母會變成小寫。網路的規則可能適用於這個確切的名稱。
own-name-missing = 請輸入名稱
own-ready = 共享此資料夾
own-ready-line = 會先詢問
own-ready-button = 繼續…

# One folder
own-share = 共享資料夾
own-real = 這是一個連結。資料夾在這裡：{ $path }
own-rename = 新名稱
own-rename-info = 網路的其他規則可能適用於新名稱。因此 TailSocks 會先顯示誰將有權存取。舊名稱會失效。
own-rename-button = 重新命名…
own-remove = 從清單中移除
own-remove-line = 資料夾本身會保留
own-remove-info = 存取會立即結束，包括正在複製檔案的人。所有共享資料夾會短暫中斷連線。
own-remove-button = 移除
own-warning = 請確認
own-warn-home = 其中包含你的家目錄
own-warn-home-info = 這是你的家目錄，或位於其中：裡面有其他程式的金鑰、密碼與設定。任何能在那裡修改檔案的人，也能讓你的程式執行某些內容。
own-warn-system = 涉及系統資料夾
own-warn-system-info = 此資料夾屬於系統，或其中包含系統的資料夾。
own-warn-data = 其中包含 TailSocks 的資料目錄
own-warn-data-info = 此資料夾內含 TailSocks 的資料目錄，其中有它的金鑰與密碼。即使有連結指向那裡，TailSocks 也會略過它，並共享其他所有內容。它無法辨識該資料夾在其他位置的副本。
own-warn-read-only = 你無法修改此資料夾
own-warn-read-only-info = 你的權限不允許你修改資料夾本身，但其中的檔案與資料夾仍可能被修改。

# Who has access
own-access = 目前誰有權存取
own-access-info = 這是網路規則對目前已知裝置的說法。規則可能隨時改變，也可能有新裝置加入。只有網路管理員能變更規則。
own-access-unknown = 不知道目前誰有權存取：{ $reason }
own-access-not-asked = 不知道目前誰有權存取
own-access-none = 目前沒有已知的裝置有權存取
own-access-some = 可修改的裝置：{ $write }，僅可讀取：{ $read }
own-access-part = 可修改：{ $write }，僅可讀取：{ $read }，未檢查：{ $unchecked }
own-device-write = { $name }：可讀取、修改與刪除
own-device-read = { $name }：僅可讀取
own-device-more = 還有其他：{ $count }

# The question
own-ask = 要向網路共享嗎？
own-ask-yes = 共享
own-ask-again = 自上次詢問後有內容已變更。請再次確認。
own-ask-folder = 「{ $name }」是資料夾 { $path }
own-ask-gone = 資料夾目前不存在。它一回來就會共享。
own-ask-denied = 目前無法讀取資料夾：{ $reason }。一旦能讀取就會共享。
own-ask-silent = 資料夾目前沒有回應，因此對它沒有其他資訊，例如其中是否包含你的家目錄。它一有回應就會共享。
own-ask-change = 任何有寫入權限的人也能修改與刪除你的檔案，而且可能無法復原。
own-ask-rules = 只有網路的規則決定誰能讀取、誰能寫入：使用 tailscale.com/cap/drive 的授權。它們可能隨時改變，也可能有新裝置加入。Taildrive 在這台電腦上沒有「唯讀」。
own-ask-links = 資料夾中的連結即使指向資料夾之外也有效。此時它們所指向的內容也會被共享，但絕不包含 TailSocks 的資料目錄。

# On the page of what is reachable
own-fact = 共享資料夾 (Taildrive)
own-fact-hint = 網路規則允許的裝置可以讀取這些資料夾，也許還能修改。你可以在「檔案」頁面查看並結束存取。
own-fact-on = 資料夾：{ $count }，由規則決定誰能存取
own-read-only = 唯讀
own-read-only-hint = 裝置可以讀取此資料夾，但不能變更或刪除其中的檔案。
