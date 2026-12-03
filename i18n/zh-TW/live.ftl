# Messages start with "live-".
live-title = 即時狀態
live-line = 帳號目前正在做什麼
live-hint = 此頁面開啟期間，每隔幾秒更新一次
live-about = 「設定」會顯示帳號的代理是否在其連接埠上監聽，記錄中則有其錯誤。報告中有相同的數字，但不含中繼的名稱。

live-runs = 期望與實際
live-on = 執行中，符合你的期望
live-starting = 啟動中，符合你的期望
live-not-on = 你希望它執行，但它沒有
live-off = 已關閉，符合你的期望
live-not-off = 你已將它關閉，但無法確定

live-state = tailscaled 的狀態
live-no-process = 未執行
live-no-warnings = 無

live-relay = 專用中繼
live-relay-hint = 在有直接路徑之前，其他裝置會透過這個中繼連到這台裝置。若 tailscaled 沒有連到它，就會出現警告。
live-no-relay = 未選擇
live-not-connected = 未連線

live-ways = 通往裝置的路徑
live-direct = 直連：{ $count }
live-relayed = 透過中繼：{ $count }
live-peer-relay = 透過另一台裝置：{ $count }
live-way-unknown = 路徑未知：{ $count }
live-quiet = 最近沒有傳送任何內容

live-traffic = 流量
live-traffic-hint = 這個帳號的 tailscaled 與它目前所知裝置之間的流量。數字可能會變小，例如在它重新啟動之後。
live-bytes = 已接收 { $rx }，已傳送 { $tx }
