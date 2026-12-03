# Messages start with "ptpl-". They are about the templates of the policy. Their own texts come from the layer.
ptpl-title = 範本
ptpl-intro = 範本只會新增到你的文字中。然後請檢查變更，並照常儲存。
ptpl-added = 已新增到你的文字中。尚未儲存。
ptpl-back = 所有範本
ptpl-missing = 此版本的背景程式沒有這個範本
ptpl-unusable = Headscale 無法使用的範本：{ $count }
ptpl-partial = Headscale 只支援其中一部分
ptpl-partial-line = 閱讀缺少的部分
ptpl-required = 必填
ptpl-optional = 選填
ptpl-add-value = 新增
ptpl-remove = 移除
ptpl-plan = 顯示它會新增什麼
ptpl-planning = 計算中…
ptpl-noted = 文字中已有
ptpl-broad = 這代表太多裝置：{ $names }
ptpl-kept = 已存在：{ $count }
ptpl-existing = 文字中有 { $value }
ptpl-add-info = 這只會變更你的文字。不會傳送或儲存任何內容。
ptpl-add = 新增到我的文字

ptpl-category-access = 存取
ptpl-category-baseline = 基礎
ptpl-category-dns = DNS
ptpl-category-exit-nodes = 出口節點
ptpl-category-funnel = Funnel
ptpl-category-guests = 訪客
ptpl-category-k8s = Kubernetes
ptpl-category-relays = 對等中繼
ptpl-category-remote-management = 遠端管理
ptpl-category-ssh = SSH
ptpl-category-subnets = 子網路
ptpl-category-taildrive = Taildrive

ptpl-problem-missing = 缺少值
ptpl-problem-bad-value = 此值不適用
ptpl-problem-self-without-owner = 「自己的裝置」需要使用者，而帶有標籤的裝置沒有擁有者
ptpl-problem-not-on-headscale = Headscale 沒有這個
ptpl-problem-conflict = 此名稱已經有另一個位址
ptpl-problem-unwritable = 無法新增到此文字中
ptpl-problem-unreadable = 請先更正文字：它目前不是有效的政策
ptpl-problem-nothing-to-add = 沒有可新增的內容
ptpl-problem-empty = 值為空
ptpl-problem-not-allowed-here = 此處不允許
ptpl-problem-undefined = 文字中尚未定義
ptpl-problem-bad-ports = 連接埠有誤
ptpl-problem-needs-one-port = 需要剛好一個連接埠
ptpl-problem-unknown-form = 未知的值類型
ptpl-problem-unknown-autogroup = 未知的 autogroup，可能是新的

ptpl-relay-cannot-relay = 手機和電視無法作為中繼
ptpl-relay-too-old = 需要 Tailscale 1.86 或更新版本
ptpl-relay-shared = 屬於另一個 tailnet

ptpl-here = 在這台電腦上
ptpl-here-tailsocks-remote = 用於管理手機和電視，以及這台電腦
ptpl-here-tailsocks-remote-info = 它會開啟受管理裝置的 TCP 連接埠 28115。那裡必須開啟遠端管理，且每台都需要配對。只有你在設定中為帳號開啟後，才能管理這台電腦。

ptpl-download = 下載較新的範本
ptpl-download-info = 只有在你點擊時才會下載：範本來自 { $url }，經由此設定檔自己的連線（它的帳號或代理）。它們只是資料：其中沒有任何東西會執行，而且它們產生的任何文字，在儲存之前都會顯示給你檢查。如果下載失敗，內建的範本仍可繼續使用。
ptpl-downloading = 下載中…
ptpl-download-failed = 未下載：{ $error }
ptpl-download-when = 下載於 { $ago }，使用中：{ $count }
ptpl-download-done = 已下載。新增：{ $added }，比內建的新：{ $newer }
ptpl-download-not-kept = 在程式結束前有效，但無法儲存：{ $error }
ptpl-download-skipped = 未使用：{ $file }。{ $reason }
ptpl-downloaded = 已下載，版本 { $version }
