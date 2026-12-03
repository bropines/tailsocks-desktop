# Messages start with "cat-". They are about more of TailCat: the tailcat
# command, the events, the clients and the QR code. The rest is in tailcat.ftl.
cat-command = tailcat 指令
cat-command-info = 它可以在另一台電腦上用 tailcat 程式連到同一個伺服器，也可以用 TailSocks 的「貼上」或在手機上連線。它包含位址，而位址是機密。其他程式可能讀得到你複製的內容。以此方式啟動的 SOCKS5 代理沒有密碼。

# Paste
cat-paste = 位址或 tailcat 指令
cat-paste-info = TailSocks 只把複製的文字當作資料來讀取，絕不執行。它能理解 TailCat 位址，以及「tailcat forward」和「tailcat socks」指令，包括同一個伺服器的多行內容。其他一律拒絕。填入表單不會儲存或啟動任何東西。連接埠一律只監聽 127.0.0.1，而 SOCKS5 代理一律會有密碼。
cat-paste-do = 貼上
cat-paste-done = 已填入。儲存前請先檢查
cat-paste-empty = 剪貼簿中沒有文字
cat-paste-long = 此文字太長
cat-paste-none = 這不是 TailCat 位址，也不是它的指令
cat-paste-other = 這裡只能使用「tailcat forward」和「tailcat socks」
cat-paste-option = 此指令含有 TailSocks 不支援的選項
cat-paste-lan = 此指令會對網路開放連接埠，TailSocks 不會
cat-paste-program = 此指令還會啟動程式，TailSocks 不會
cat-paste-ports = 指令中的連接埠缺少或有誤
cat-paste-any-port = 連接埠 0 表示任一空閒連接埠。請在這裡選擇一個
cat-paste-two = 此文字含有多個伺服器
cat-paste-two-proxies = 此文字含有多個 SOCKS5 連接埠

# Events
cat-events = 事件
cat-events-line = 自背景程式啟動以來
cat-events-info = TailSocks 自己看到的最近 50 次變更。它們只保存在記憶體中。不會顯示 TailCat 程式庫的記錄：其中含有位址和金鑰。
cat-events-show = 顯示
cat-events-hide = 隱藏
cat-events-none = 尚無事件
cat-events-serving = 執行中
cat-events-direct = 直連
cat-events-relay = 經由中繼

# Clients
cat-state-clients = 執行中。開啟的連線：{ $count }，其用戶端：{ $clients }

# The QR code
cat-qr = 位址的 QR Code
cat-qr-info = 手機或另一台電腦上的 TailSocks 可以讀取它。此代碼含有位址，而位址是機密。它只在你看著此頁面時顯示，且不會儲存。
cat-qr-show = 顯示…
cat-qr-ask = 要顯示含有機密位址的代碼嗎？
cat-qr-ask-anyone = 任何取得此位址的人都可以使用這台電腦的這些連接埠：{ $ports }。拍下代碼的照片就夠了，而且他們可以轉傳。位址在你建立另一個之前都有效。
cat-qr-ask-unknown = TailSocks 不知道該伺服器允許誰進入。如果它允許任何人進入，拍下此代碼的照片就足以使用它。只有它的擁有者可以建立另一個位址。
cat-qr-yes = 顯示代碼
cat-qr-title = 「{ $name }」的位址
cat-qr-listed = 光靠此代碼還不夠。伺服器還需要用戶端列在清單中的金鑰。但仍請保密此代碼：如果你之後允許任何人進入，它就夠了。
cat-qr-anyone = 別人只需要此代碼就夠了。請確保沒有其他人能看到你的螢幕。
cat-qr-unknown = 別人可能只需要此代碼就夠了。請確保沒有其他人能看到你的螢幕。
cat-qr-long = 位址太長，無法做成 QR Code。你仍然可以複製它。
