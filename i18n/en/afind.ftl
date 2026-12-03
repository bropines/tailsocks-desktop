# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }: { $count }
afind-count = Shown: { $shown } of { $count }
afind-clear = Clear the filters
afind-owner-all = All owners
afind-tag-all = Any tags or none
afind-offline-title = How long offline
afind-offline-all = Offline or not
afind-offline =
    { $count ->
        [one] Offline for over a day
       *[other] Offline for over { $count } days
    }
