# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }：{ $count }
afind-count = 顯示：{ $shown } / { $count }
afind-clear = 清除篩選條件
afind-owner-all = 所有擁有者
afind-tag-all = 任何標籤或無標籤
afind-offline-title = 離線多久
afind-offline-all = 離線與否皆可
afind-offline =
    { $count ->
        [one] 離線超過一天
       *[other] 離線超過 { $count } 天
    }
