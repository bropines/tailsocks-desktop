# Messages start with "files-".
files-title = 檔案
files-window = 開啟專用視窗來傳送
files-window-short = 專用視窗
files-window-title = 傳送檔案
files-window-close = 即使沒有此視窗，傳送仍會繼續
files-window-close-info = 你可以關閉此視窗：傳送會繼續。你可以在 TailSocks 的「檔案」頁面觀看進度。如果 TailSocks 沒有其他視窗，它會留在系統匣中；如果系統匣沒有它的圖示，則會關閉。這不會中止傳送。
files-window-asking = 正在交付檔案…
files-window-asking-info = TailSocks 的背景程式正在接收檔案。它一回應，此視窗就會關閉。如果它拒絕檔案，你會在這裡看到原因。
files-window-close-now = 不等待，直接關閉
files-window-main = 開啟 TailSocks
files-window-no-account = 尚無帳號。請先在 TailSocks 中新增一個。
files-window-notices = TailSocks 中你尚未看過的訊息：{ $count }
files-no-window = 此系統無法開啟專用的傳送視窗，因此請在這裡選擇裝置。
files-last-known = 最後已知：
files-too-many = 檔案太多，無法一次交付：{ $count } 個。請在此視窗中選擇。
files-drop = 放開檔案以選擇傳送的對象
files-old = 背景程式太舊
files-no-taildrop = 它無法傳送或接收檔案。請在此視窗頂端或設定中更換它。
files-tab-send = 傳送
files-tab-received = 已接收
files-tab-history = 紀錄

# Sending
files-send-title = 傳送檔案
files-choose = 選擇檔案…
files-choose-hint = { $os ->
        [linux] 或者，如果你的桌面環境允許，也可以將檔案拖曳到此視窗。在你點擊「傳送」之前，不會傳送任何內容。
       *[other] 或者將檔案拖曳到此視窗。在你點擊「傳送」之前，不會傳送任何內容。
    }
files-no-dialog = 系統的檔案對話方塊未開啟。在 Linux 上需要 xdg-desktop-portal 或 zenity。你也可以將檔案拖曳到這裡，或使用此指令：tailsocks send
files-remove = 移除
files-remove-all = 全部移除
files-chosen = 已選擇：{ $count } 個，{ $size }
files-more = 另外還有 { $count } 個
files-is-folder = 無法傳送資料夾。請建立封存檔，然後傳送它。
files-missing = 沒有這個檔案。
files-not-regular = 這不是一般檔案。
files-unreadable = 無法讀取。
files-device = 傳送到哪台裝置？
files-no-files = 請選擇檔案。
files-no-device = 請選擇裝置。
files-bad-files = 請移除無法傳送的檔案。
files-device-gone = 所選的裝置已不在清單中。
files-outdated = 與 TailSocks 的背景程式沒有連線。
files-offline = 離線
files-other-user = 其他使用者的裝置，網路規則不允許
files-not-allowed = 此網路中已關閉 Taildrop
files-no-taildrop-there = 此裝置沒有 Taildrop
files-not-ready = 此帳號未連線
files-send = 傳送
files-send-to = 傳送給 { $name }

# What is or was sent
files-sends-title = 已傳送的檔案
files-to = 傳送給 { $name }
files-queued = 等待中
files-sending = 傳送中
files-finishing = 裝置正在儲存
files-busy = 裝置忙碌中
files-busy-info = 裝置仍在處理先前同名檔案的傳輸。TailSocks 會重試。
files-error-busy = 裝置拒絕：先前的傳輸尚未結束
files-error-busy-info = 裝置仍保持著先前同名檔案的傳輸開啟，因此拒絕了這一次。這可能持續數小時。請以另一個名稱傳送檔案，或在該裝置上重新啟動 Tailscale 或 TailSocks 後再試一次。
files-error-maybe-there = 它可能已經在那裡了。請先查看該裝置。
files-error-maybe-there-info = 裝置仍保持著先前同名檔案的傳輸開啟，而且可能已經有完整的檔案。因此不會自動重試這一次。請先查看該裝置。
files-done = 已傳送
files-failed = 未傳送
files-canceled = 已取消
files-unknown = 未知狀態
files-cancel = 取消
files-retry = 重試
files-progress = { $done } / { $size }
files-speed = { $speed }/s

# Receiving
files-problem-line = 已接收檔案有問題：{ $reason }
files-folder = 資料夾
files-folder-other = 其他資料夾
files-folder-default = 預設資料夾
files-folder-unknown = 未知
files-folder-change = 變更…
files-folder-own = 使用預設值
files-folder-open = 開啟資料夾
files-waiting = { $count ->
        [one] 已接收 { $count } 個檔案，但尚未放入資料夾。它是安全的，TailSocks 會重試。
       *[other] 已接收 { $count } 個檔案，但尚未放入資料夾。它們是安全的，TailSocks 會重試。
    }
files-problem = 已接收的檔案有問題。已經收到的檔案是安全的。
files-from = 來自 { $name }
files-stalled = 沒有任何內容抵達
files-none = 尚未接收任何檔案
files-not-received = 未接收
files-saved-as = 已儲存為 { $name }
files-open = 開啟
files-show = 在資料夾中顯示
files-moved = 檔案已不在那裡：{ $path }
files-no-folder-yet = 資料夾不存在。第一個檔案抵達時會建立預設資料夾。

# Sizes and times
files-size-b = { $n } B
files-size-kb = { $n } kB
files-size-mb = { $n } MB
files-size-gb = { $n } GB
files-ago-now = 剛剛
files-ago-minutes = { $n } 分鐘前
files-ago-hours = { $n } 小時前
files-ago-days = { $n ->
        [one] { $n } 天前
       *[other] { $n } 天前
    }
files-settings-taildrop = Taildrop 設定
files-settings-drive = Taildrive 設定
