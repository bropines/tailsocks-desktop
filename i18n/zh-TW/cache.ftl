# Messages start with "cache-".
cache-title = 不連伺服器就啟動
cache-use = 從已儲存的網路地圖啟動
cache-use-hint = tailscaled 可以把網路的最新地圖保存在這台電腦上。這樣啟動後，它會在控制伺服器回應之前就先連到你的裝置，即使伺服器被封鎖或很慢。在伺服器回應之前，新增和移除的裝置以及變更的規則都不會得知。伺服器會針對每台裝置決定是否可以保存地圖。Headscale 可能不支援。
cache-old-hint = 若關閉此項，tailscaled 不會使用也不會儲存地圖，TailSocks 會在每次啟動後要求它刪除舊的地圖。它不會說明是否成功，也不會說明地圖有多大。
cache-allowed = 伺服器允許
cache-refused = 伺服器不允許
cache-offline = 沒有伺服器：使用它現有的地圖
cache-unknown = 連線後才能知道伺服器是否允許
cache-not-deleted = 舊的地圖可能仍然存在
cache-clear = 刪除已儲存的網路地圖
cache-clear-hint = 這只針對這個帳號，而且 tailscaled 必須在執行中。若上方的設定已開啟且伺服器允許，下一份地圖會再次儲存。
cache-clear-button = 刪除
cache-asked = 已要求 tailscaled 刪除
