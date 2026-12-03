# Messages start with "apps-".
apps-title = 應用程式
apps-scope = 只有使用代理的應用程式會經過 Tailscale。
apps-scope-tray = 經過 Tailscale：僅限使用代理的應用程式
apps-proxies = 「{ $name }」的代理
apps-device = 裝置
apps-no-device = 此網路沒有其他可供使用的裝置。
apps-connection = 連線
apps-connect-first = 請先連線此帳號
apps-not-connected = 請先連線此帳號。在未連線時，它的代理無法運作，或會繞過 tailnet 直接連線。
apps-copy = 複製
apps-copied = 已複製

# The check
apps-check = 檢查
apps-check-title = 檢查代理
apps-check-website = 裝置的網站
apps-check-hint = TailSocks 會像瀏覽器一樣，經由此帳號的代理開啟 http://device/。它不會跟隨重新導向。
apps-check-running = 檢查中，最多 15 秒…
apps-check-failed = 無法完成檢查。
apps-check-url = 已檢查：{ $url }
apps-check-answered = 運作正常：裝置回應了 HTTP 代碼 { $status }。
apps-check-redirect = 裝置重新導向到這個位址，TailSocks 並未開啟：
apps-check-refused = 代理與網路運作正常：已連到裝置，但它拒絕了連線。很可能它沒有網站（連接埠 80）。
apps-check-timeout = 裝置沒有及時回應。它可能已離線，或網路規則或防火牆封鎖了連線。
apps-check-not-http = 連線成功，但回應看起來不像網站。
apps-check-unreachable = 代理運作正常，但無法連到該裝置。
apps-check-no-proxy = 此帳號的代理無法運作。
apps-check-other = 檢查以未知的結果結束：{ $result }

# The browser
apps-browser-title = 經由代理的瀏覽器
apps-browser-hint = 開啟一個獨立的瀏覽器設定檔，使用此帳號的代理。你平常的設定檔不會改變：它的書籤與登入資訊都不在這裡。一般網站也會經過代理，但這台電腦本身的位址除外。WebRTC 直接連線已關閉，因此部分通話可能無法使用。若瀏覽器由機構管理，其代理設定可能優先。
apps-browser-supported = 支援 Google Chrome、Chromium、Microsoft Edge、Brave、Vivaldi 與 Firefox。
apps-browser-snap = 在 Linux 上，Snap 與 Flatpak 的瀏覽器無法使用：它們無法使用設定檔的資料夾。
apps-browser-password = 瀏覽器會詢問代理的使用者名稱與密碼。你可以在帳號設定的「代理密碼」中查看。
apps-browser-asks = 它會詢問代理的密碼
apps-browser-finding = 正在尋找瀏覽器…
apps-browser-none = 找不到可搭配使用的瀏覽器
apps-browser-open = 開啟
apps-browser-opening = 正在開啟瀏覽器
apps-browser-failed = 無法開啟瀏覽器
apps-browser-profiles = 即使帳號被移除，設定檔仍會保留在這裡。瀏覽器關閉時，你可以刪除這個資料夾：{ $folder }

# Settings for other programs
apps-snippets-title = 其他程式的設定
apps-snippets-hint = 其中不含代理密碼。
apps-ssh = SSH 設定檔 (~/.ssh/config)
apps-ssh-note = 請將這段加到檔案開頭，並使用 Host 那一行中的名稱或位址連線，其中 * 代表裝置的名稱。其他 SSH 連線不會改變。若代理需要密碼，tailsocks 程式會自行取得。
apps-ssh-none = 無法使用
apps-ssh-missing = 沒有 SSH 的設定。應用程式旁缺少 tailsocks 程式、無法使用它的路徑，或裝置沒有可用的名稱或位址。
apps-curl = curl
apps-curl-password = curl 會自行詢問代理密碼。你可以在帳號設定的「代理密碼」中查看。預設使用者名稱是 tailsocks。若你的不同，請自行替換。
apps-env-sh = 環境變數：sh、bash、zsh
apps-env-powershell = 環境變數：PowerShell
apps-env-cmd = 環境變數：cmd
apps-env-note = 它們只在這個終端機視窗，以及從它啟動的程式中有效。並非所有程式都會使用。一般網站也會經過代理。請勿從這個視窗啟動 TailSocks。
apps-env-password = 請將 USER 與 PASSWORD 替換為代理的使用者名稱與密碼。你可以在帳號設定的「代理密碼」中查看。拉丁字母與數字維持原樣，其他字元請寫成編碼，例如 @ 寫成 %40。終端機可能會把含有密碼的指令存入歷史記錄。

# The system's proxy
apps-system-title = 系統代理
apps-system-hint = 預設情況下，TailSocks 不會變更它。若你為某個帳號開啟，所有遵循系統設定的應用程式都會開始使用此帳號的代理。同一時間只能為一個帳號開啟。
apps-system-only-default = 這只適用於預設的資料目錄。目前使用的是另一個。
apps-system-turn-on = 為「{ $name }」開啟…
apps-system-restore = 恢復舊設定
apps-system-forget = 保留目前的設定
apps-system-forget-hint = 「保留目前的設定」不會變更系統中的任何內容。但 TailSocks 會忘記舊設定，之後無法再恢復。
apps-system-checking = 正在檢查系統設定…
apps-system-changing = 正在變更設定。系統可能會要求授權。
apps-system-on = 已為「{ $name }」開啟系統代理：{ $proxy }
apps-system-partly = 系統代理僅部分為「{ $name }」開啟（{ $proxy }）。TailSocks 變更過的內容可以恢復。
apps-system-old = 系統設定已與先前相同。請點擊「{ $button }」以完成。
apps-system-changed = 從那時起已有其他人變更了這些設定，因此 TailSocks 不會動它們。請在系統設定中變更，或保留目前的設定。它們現在是：
apps-system-missing = 此網路目前不存在，因此無法恢復它的設定。若它回來，會帶有 TailSocks 的代理。屆時你可以將它移除。
apps-system-off-line = 系統代理：「{ $name }」未連線
apps-system-moved-line = 系統代理：「{ $name }」使用了另一個連接埠
apps-system-off-warning = 已為「{ $name }」開啟系統代理，但此帳號未連線。應用程式可能無法上網，或會直接連線。
apps-system-moved = TailSocks 已為「{ $name }」以 { $old } 開啟系統代理，但此帳號的 HTTP 代理現在位於 { $new }。應用程式可能無法上網。若其他程式佔用了舊的連接埠，它會收到這些連線。請在「應用程式」頁面點擊「{ $button }」。之後你就能再次開啟系統代理。
apps-system-show = 開啟代理設定
apps-system-quit = 帳號尚未停止：系統代理仍為 TailSocks 開啟。一旦它們停止，應用程式可能無法上網。請先在「應用程式」頁面恢復舊設定。若仍要停止帳號，請再次選擇「停止所有帳號並結束」。
apps-system-question = 要為「{ $name }」開啟系統代理嗎？
apps-system-changes = { $os ->
        [macos] 在所有已啟用的網路服務（VPN 除外）中，HTTP 與 HTTPS 代理會變成 { $proxy }。自動設定 (PAC) 與代理探索會被關閉。例外項目與 SOCKS 代理維持不變。之後新增的服務不會改變。只有管理員能變更這些設定。
        [windows] 在你的 Windows 使用者設定中，代理會變成 { $proxy }。設定指令碼 (PAC) 與自動偵測會被關閉。例外項目維持不變。VPN 與撥號連線有自己的設定，不會改變。
       *[other] 在 GNOME 設定中，HTTP 與 HTTPS 代理會變成 { $proxy }，模式會從自動 (PAC) 或其他模式改為手動。例外項目維持不變。KDE 應用程式有自己的設定，不會改變。
    }
apps-system-saved = TailSocks 會先儲存舊設定。你可以在此頁面恢復它們，即使當機後也可以。若之後有其他人變更了它們，TailSocks 不會覆寫那些變更，而是把它們顯示出來。
apps-system-effects = 一般網站也會經過代理。若你現在需要另一個代理才能上網，可能會因此失去它。帳號中斷連線或停止期間，應用程式可能無法上網，或會直接連線。結束 TailSocks 不會恢復舊設定。
apps-system-may-fail = 其他 VPN 或管理這台電腦的機構可能會取代這些設定，屆時系統代理就無法運作。許多應用程式無法向系統代理傳送密碼。
apps-system-has-password = 此代理有密碼，而 TailSocks 不會把它交給系統。有些應用程式會詢問密碼，有些則無法連線，系統代理也可能無法運作。
apps-system-confirm = 開啟
apps-system-not-done = 並非所有項目都已完成。
apps-problem-not-first = 另一個使用相同資料目錄的 TailSocks 正在執行。只有它能變更設定。
apps-problem-already-on = 系統代理已經開啟。請先恢復舊設定。
apps-problem-already-there = 系統已在使用此代理，但並非 TailSocks 開啟的。它沒有可恢復的舊設定，因此沒有變更任何內容。
apps-problem-password = TailSocks 沒有變更任何內容。系統目前的代理有密碼，而 TailSocks 無法將它放回去。若你不需要該代理，請先在系統設定中移除它的密碼。{ $name }
apps-problem-no-network = 沒有可變更設定的網路。
apps-problem-broken = 無法讀取系統代理舊設定的檔案，因此 TailSocks 不會變更檔案或設定。請在系統設定中檢查代理，然後將此檔案移開並重新啟動 TailSocks。
apps-problem-not-taken = 系統沒有接受變更，儘管它沒有回報錯誤。可能有機構或其他程式在管理這些設定。
apps-problem-failed = 無法讀取或變更設定。
apps-problem-left-half = 發生錯誤後，TailSocks 無法恢復全部的舊設定。它們已被儲存，請再試著恢復一次。
