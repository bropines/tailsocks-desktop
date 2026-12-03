# Messages start with "fhist-". They are about the history of sent and received files: search and CSV.

fhist-search = 依名稱、裝置或日期搜尋
fhist-export = 匯出 CSV
fhist-none = 尚未傳送或接收任何檔案
fhist-received = 已接收
fhist-unsure = 不知道是否已送達
fhist-problem = 無法讀取記錄
fhist-kept = 它的檔案維持原樣。在能讀取之前，不會傳送任何新檔案，已接收的檔案會在帳號的私人資料夾中等待，記錄也不會新增任何內容。
fhist-only-newest = 只顯示最新的檔案
fhist-last-known = 這是最後已知的內容
fhist-info-title = 檔案記錄
fhist-info = 此帳號有自己的記錄，最多 500 個已傳送或已接收的檔案，失敗或已取消的也包含在內。更舊的會被忘記。每次嘗試各有一行。「不知道是否已送達」表示該裝置可能已有完整的檔案，但沒有回報。日期是結束時間，採用 UTC，例如 2026-09-21。當機後，它們顯示的是發現當機的時間，舊版本傳送的檔案則沒有日期。
fhist-store = 記錄存放在 TailSocks 資料目錄中該帳號資料夾的 taildrop.json。在 macOS 與 Linux 上只有你能讀取該檔案 (0600)。其中有名稱、裝置、大小、時間與原因，但不含檔案的任何內容。對於最多 200 次傳送與 50 個已接收的檔案，還包含它們在這台電腦上的位置，以便重新傳送或顯示它們。
fhist-export-info = 此檔案為 UTF-8，開頭帶有標記，每個找到的檔案各佔一列，最新的在前，數量與搜尋結果相同。其中沒有路徑或資料夾。日期格式如 2026-09-21T14:13:20+00:00。以 = + - 或 @ 開頭的文字前面會加上 '，以免試算表將它當作公式執行。
fhist-saved = 已儲存的列數：{ $count }。檔案：{ $path }
fhist-failed = 無法儲存檔案：{ $reason }
