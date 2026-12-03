# Messages start with "sysi-". They are about the menus of the system.

sysi-title = 選單和快速鍵
sysi-line = 從檔案管理員傳送檔案、連結、快速鍵

# The name of the item in the menu of a file on Windows. The Finder and the
# file managers of Linux have the same one, see packaging/.
sysi-send = 使用 TailSocks 傳送

sysi-links = 開啟 tailsocks:// 連結
sysi-links-hint = 之後程式和網站可以開啟 TailSocks 的某個頁面。連結只會開啟頁面，不會變更、填寫或傳送任何內容，也不會啟動帳號。這會在登錄檔中你的類別下新增「tailsocks」機碼，關閉時會將它移除。其他使用者不受影響。
sysi-menu = 檔案選單中的「使用 TailSocks 傳送」
sysi-menu-hint = 它會開啟附帶這些檔案的傳送視窗。在你選擇裝置並按下「傳送」之前，不會傳送任何內容。在 Windows 11 中，它位於「顯示更多選項」之下。超過 15 個檔案時 Windows 不會顯示它：請使用「傳送到」。這會在登錄檔中你的類別下新增機碼，關閉時會將它移除。其他使用者不受影響。
sysi-send-to = 「傳送到」中的 TailSocks
sysi-send-to-hint = 它會開啟附帶所有選取檔案的傳送視窗。在你選擇裝置並按下「傳送」之前，不會傳送任何內容。這會在你的「傳送到」資料夾中新增捷徑，關閉時會將它移除。
sysi-finder = 從 Finder 傳送
sysi-finder-line = 在檔案選單中，也在「服務」下
sysi-finder-hint = 「使用 TailSocks 傳送」隨應用程式一起提供，TailSocks 位於「應用程式」資料夾時 macOS 就會顯示它。它只會開啟傳送視窗。在你選擇裝置並按下「傳送」之前，不會傳送任何內容。你可以在 macOS 的設定中關閉它：鍵盤、鍵盤快速鍵、服務、檔案和資料夾。若應用程式被刪除，它就會消失。
sysi-linux = 從檔案管理員傳送
sysi-linux-line = 在 TailSocks 的資料夾中執行「./menu.sh add」
sysi-linux-hint = 這會在 Nautilus、Nemo、Caja、Dolphin 和 Thunar 的選單中新增「使用 TailSocks 傳送」（若已安裝），並在桌面的選單中新增 TailSocks。Nautilus、Nemo 和 Caja 把它放在「Scripts」下，Thunar 則放在「Send To」下。它只會開啟傳送視窗。在你選擇裝置並按下「傳送」之前，不會傳送任何內容。執行「./menu.sh remove」即可移除。

sysi-checking = 正在詢問系統…
sysi-failed = 變更失敗
sysi-add = 新增
sysi-remove = 移除
sysi-repair = 修復
sysi-use-this = 使用這一個
sysi-part = 只有一部分存在
sysi-part-hint = 有一項變更沒有完成。「修復」會補上缺少的部分，「移除」會移除其餘部分。
sysi-copy = 它會啟動另一個副本：{ $program }
sysi-replaces = 它現在會啟動另一個 TailSocks 副本：{ $program }。之後它會啟動下方這一個。
sysi-other = 這不是由 TailSocks 新增的：{ $what }
sysi-other-hint = TailSocks 不會變更或移除不是它新增的項目。請在它自己的程式中或登錄檔中變更這一項。
sysi-not-chosen = Windows 使用了其他項目：{ $what }
sysi-not-chosen-hint = TailSocks 已新增它的項目，但這些連結選擇了另一個程式。請在 Windows 設定的「應用程式」、「預設應用程式」中選擇 TailSocks。
