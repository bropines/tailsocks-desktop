# Messages start with "wmap-". They are about the world map of exit nodes.
# The zoom buttons and "Try again" are those of the tailnet map ("tmap-").

wmap-open = 世界地圖
wmap-open-line = 依地點分類的出口節點
wmap-title = 出口節點世界地圖
wmap-info = 每個標記都是有出口節點的地點。地點是出口節點自己回報的：不會在網際網路上查詢任何內容，也不會從網際網路載入任何地圖。
    帶有數字的標記表示在目前的縮放比例下太接近、無法區分的地點，數字是它們的出口節點數。點擊它即可放大。若放大後仍無法分開，就會列出它們。
    外面有一圈環的圓點，是列在地圖下方的地點。有兩圈環的圓點，是使用中出口節點的所在地點。
    點擊地點可列出它的出口節點，點擊某一列即可使用該節點：這與出口節點頁面上的選擇相同。
    拖曳地圖即可移動。滾輪、Ctrl 加滾輪、雙指縮放與按鈕可縮放。使用鍵盤：方向鍵移動，加號與減號縮放，0 顯示所有地點。
    沒有回報地點的出口節點不會出現在地圖上。它在出口節點清單中，地圖會說明有幾個這樣的節點。
wmap-count = { $places } 個地點，{ $nodes } 個出口節點
wmap-name = 出口節點世界地圖：{ $places } 個地點，{ $nodes } 個出口節點。可用 Tab 鍵移到各標記。出口節點清單中有全部節點。
wmap-marker = { $place }，出口節點：{ $count }
wmap-area = 合計出口節點：{ $count }
wmap-hint = 請在地圖上選擇地點，以查看它的出口節點。
wmap-unplaced = 沒有地點的出口節點：{ $count }。它們在出口節點清單中。
wmap-show-list = 顯示清單
wmap-none = 沒有出口節點回報它的所在位置
wmap-none-line = 它們都在出口節點清單中。
wmap-places-failed = 無法查詢地點：{ $reason }
wmap-asking = 正在詢問出口節點的位置
wmap-unknown = 目前不知道地點。
