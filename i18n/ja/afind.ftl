# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }: { $count }
afind-count = 表示中: { $count } 件中 { $shown } 件
afind-clear = フィルターをクリア
afind-owner-all = すべての所有者
afind-tag-all = タグの有無を問わない
afind-offline-title = オフラインの期間
afind-offline-all = オフラインかどうかを問わない
afind-offline =
    { $count ->
        [one] 1 日以上オフライン
       *[other] { $count } 日以上オフライン
    }
