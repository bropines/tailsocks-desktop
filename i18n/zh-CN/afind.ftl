# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }：{ $count }
afind-count = 显示：{ $shown } / { $count }
afind-clear = 清除筛选
afind-owner-all = 所有所有者
afind-tag-all = 任意标签或无标签
afind-offline-title = 离线多久
afind-offline-all = 无论是否离线
afind-offline =
    { $count ->
        [one] 离线超过一天
       *[other] 离线超过 { $count } 天
    }
