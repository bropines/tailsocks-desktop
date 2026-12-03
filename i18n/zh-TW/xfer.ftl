# Messages start with "xfer-". They are about transferring files: typed paths, several downloads and their folder, the file manager, and notifications.

# A typed path
xfer-path = 此共用資料夾中的路徑
xfer-path-go = 前往
xfer-path-info =
    它從目前開啟的共用資料夾開始，名稱之間以「/」分隔，例如 2026/photos。留空會開啟共用資料夾本身。
    它不能通往另一台裝置、另一個共用資料夾或這台電腦。
xfer-path-local = 這是這台電腦的路徑，不是共用資料夾的路徑。
xfer-path-url = 這是位址。請只輸入資料夾的名稱。
xfer-path-up = 路徑不能往上層。請從共用資料夾開始輸入，不要使用「.」和「..」。
xfer-path-name = 路徑中的某個名稱無法使用。

# Several downloads
xfer-choose = 選取多個
xfer-choose-one = 選取：{ $name }
xfer-choose-page = 選取本頁
xfer-choose-info =
    在你按下「下載所選項目」之前，不會下載任何內容。選取的項目會保留在此資料夾的所有頁面上。
    資料夾會先計算，然後 TailSocks 才會詢問你。單純的檔案會立即開始。
xfer-download-chosen = 下載所選項目：{ $count }
xfer-chosen = 下載所選內容
xfer-chosen-files = 已選取的檔案：{ $count }
xfer-chosen-without = 無法下載的資料夾：{ $count }
xfer-chosen-new = 每個資料夾都會放進新的資料夾。不會取代任何東西。若其中一個失敗，其他的會繼續。
xfer-not-begun = 未加入下載：{ $count }
xfer-at-once = 同時下載
xfer-at-once-info = 你單獨下載的每個檔案算一個，整個資料夾也算一個：它的檔案會依序下載。數字調小時，已在進行的下載會繼續。

# Where they are saved
xfer-folder-kept = TailSocks 會為這個帳號記住這個資料夾。
xfer-folder-old = 背景程式太舊，無法記住這個資料夾，所以視窗關閉時就會忘記。
xfer-folder-refused = 沒有下載任何內容：檔案無法儲存到這個資料夾
xfer-folder-choose = 選擇資料夾並下載…

# Notifications. The lock screen shows them, so they have only numbers.
xfer-sent-done = 已傳送的檔案：{ $count }。
xfer-sent-failed = 未傳送的檔案：{ $count }。
xfer-sent-unsure = 可能已送達但無法確認的檔案：{ $count }。
xfer-loaded-done = 已完成的下載：{ $count }。
xfer-loaded-failed = 失敗的下載：{ $count }。
xfer-loaded-unsure = 有遺漏內容的下載：{ $count }。

# The template for Taildrive in the admin console
xfer-policy = 規則範本…
xfer-policy-info = 此按鈕會在管理主控台中開啟「個人自有裝置之間的 Taildrive」範本。它本身不會變更任何內容：你會在那裡看到它新增了什麼、檢查它，並像其他政策變更一樣儲存。
xfer-policy-server = 管理主控台有 Taildrive 的範本，但只適用於 Tailscale 自家伺服器上的網路。
xfer-policy-hidden = 管理主控台有這些規則的範本。若要查看，請在「設定」→「{ $category }」中開啟「{ $switch }」。
xfer-policy-none = 沒有任何設定檔可以變更「{ $name }」網路的規則
xfer-policy-how = 它需要一個 Tailscale 的設定檔，並附有其權杖或用戶端密鑰。請為它開啟「允許變更」。可以在這裡新增或變更一個，然後在此訊息中選擇它。
xfer-policy-which = 哪個設定檔屬於「{ $name }」的網路？
xfer-policy-check = 請確認設定檔「{ $profile }」屬於「{ $name }」的網路。目前尚未變更任何內容。
xfer-policy-missing = 此版本的背景程式沒有 Taildrive 範本

# The WebDAV proxy in the file manager
xfer-dav = 在檔案管理員中開啟
xfer-dav-open = 連線…
xfer-dav-info = Finder 或你桌面的檔案管理員會開啟上方的位址。系統會把共用資料夾顯示為伺服器，直到你在那裡中斷連線為止。
xfer-dav-password = 系統會要求輸入使用者名稱和密碼。請輸入上方的名稱，並在複製到這裡之後貼上密碼。TailSocks 不會把密碼交給任何程式。系統可能會提供儲存選項。
xfer-dav-asked = 請回答系統的詢問
xfer-dav-closed = 請先開啟上方的代理
xfer-dav-address = 它的位址不是這台電腦的
xfer-dav-windows = 檔案總管不會把密碼傳送到這樣的位址
xfer-dav-no-webdav = 檔案管理員沒有 WebDAV：缺少 gvfs-backends 或 gvfs
xfer-dav-unknown = 不認得這個桌面的檔案管理員。請使用上方的位址。
