# Messages start with "share-".
share-file = 分享…
share-address = 分享地址…
share-none = { $os ->
        [windows] 此版本的 Windows 表示它没有分享窗口。
        [linux] TailSocks 在 Linux 上无法与其他程序分享。
       *[other] 此系统没有 TailSocks 可以打开的分享菜单。
    }
share-missing = 已不存在这个文件：{ $path }
share-failed = 分享未成功。
share-no-answer = Windows 没有向 TailSocks 询问要分享什么。如果没有打开分享窗口，此版本的 Windows 可能没有该窗口。
# Other programs may show these two. They must not name anything.
share-title-file = 文件
share-title-address = IP 地址
