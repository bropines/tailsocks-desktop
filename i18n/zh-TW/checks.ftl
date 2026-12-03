# The admin console: checks in the background
checks-title = 背景檢查
checks-switch = 在背景檢查
checks-info = TailSocks 大約每六小時讀取一次此設定檔的裝置、使用者和金鑰。如果有新的項目等著你處理，你會收到通知，內容只有設定檔名稱和一個數字。必須在設定中開啟通知，而且應用程式必須正在執行。背景程式結束時，檢查就會停止。
checks-ask = 要在背景檢查「{ $name }」嗎？
checks-ask-what = TailSocks 會大約每六小時讀取一次此設定檔的裝置、使用者和金鑰，每次都不會詢問。它不會變更任何內容。
checks-ask-stops = 如果此連線、它的出口節點、需要你同意的風險、任何帳號的 Kill Switch 或 TUN 的狀態發生變化、連續三次出錯，或背景程式結束，檢查就會停止。之後你必須重新開啟。
checks-yes = 開啟
checks-again = 重新開啟
checks-way-direct = 只使用直接連線，和此設定檔一樣。使用 TUN 時，則經由 TUN。
checks-way-proxy = 只使用代理 { $proxy }，和此設定檔一樣。
checks-way-account = 只經由帳號「{ $name }」。如果它未連線，就不會傳送任何內容。
checks-running = 檢查中…
checks-next = 下一次在 { $span } 後
checks-last = 上次回應於 { $ago }。發現待處理：{ $count }
checks-unknown = 未知：{ $parts }
checks-error = 錯誤：{ $reason }

admin-stop-start = 已停止：需要你再次允許
admin-stop-way = 已停止：連線、它的出口節點或風險、Kill Switch 或 TUN 可能已變更
admin-stop-refused = 已停止：伺服器拒絕了權杖或金鑰
admin-stop-errors = 因錯誤而停止
