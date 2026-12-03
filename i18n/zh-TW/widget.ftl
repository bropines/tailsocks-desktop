# Messages start with "widget-". The app uses widget-problem. The others are
# for the widgets and Shortcuts of macOS: scripts/widget-strings.py makes their
# String Catalogs from them. { $name } becomes %@ there, @app the name of the app.

widget-problem = 無法更新 macOS 小工具。
widget-name-status = TailSocks
widget-desc-status = 帳號的狀態及其出口節點。
widget-name-accounts = 帳號
widget-desc-accounts = 最多四個帳號，各有開關。
widget-name-overview = 帳號與保護
widget-desc-overview = 帳號的開關、出口節點和終止開關。
widget-not-running = TailSocks 未執行。
widget-no-data = 開啟一次 TailSocks，此處就會顯示其狀態。
widget-newer = 請更新 TailSocks 以在此處顯示其狀態。
widget-no-accounts = 沒有帳號。
widget-open = 開啟 TailSocks
widget-exit = 出口節點：{ $name }
widget-exit-none = 無出口節點
widget-choose-exit = 出口節點…
widget-kill-on = 終止開關已開啟
widget-kill-off = 終止開關已關閉
widget-kill-unknown = 終止開關狀態未知
widget-intent-connect = 連線
widget-intent-connect-desc = 如果系統匣選單目前提供此操作，則連線 TailSocks 帳號。
widget-intent-disconnect = 中斷連線
widget-intent-disconnect-desc = 如果系統匣選單目前提供此操作，則中斷 TailSocks 帳號的連線。
widget-intent-toggle = 開啟或關閉帳號
widget-intent-toggle-desc = 執行系統匣選單中該帳號按鈕目前的操作。
widget-intent-exit = 設定出口節點
widget-intent-exit-desc = 如果系統匣選單目前提供，則為帳號選擇出口節點。
widget-intent-status = 取得 TailSocks 狀態
widget-intent-status-desc = 每個帳號的狀態，與系統匣選單顯示的一致。
widget-intent-send = 透過 Taildrop 傳送
widget-intent-send-desc = 用這些檔案開啟 TailSocks 的傳送視窗。不在那裡點擊就不會傳送任何內容。
widget-param-account = 帳號
widget-param-node = 出口節點
widget-param-files = 檔案
widget-error-not-running = TailSocks 未執行。請開啟後重試。
widget-error-not-now = 現在無法執行。可執行的操作見 TailSocks 系統匣選單。
widget-error-unknown = 現在沒有這樣的帳號或出口節點。
widget-error-failed = 無法寫入請求：{ $name }
widget-asked = 已請求 TailSocks 執行。結果見系統匣選單。
widget-phrase-status = @app 狀態
widget-phrase-connect = 連線 @app
widget-phrase-disconnect = 中斷連線 @app
widget-phrase-toggle = 切換 @app
