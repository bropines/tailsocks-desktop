# Messages start with "fhist-". They are about the history of sent and received files: search and CSV.

fhist-search = 按名称、设备或日期搜索
fhist-export = 导出 CSV
fhist-none = 尚未发送或接收任何文件
fhist-received = 已接收
fhist-unsure = 不知道是否已送达
fhist-problem = 无法读取历史记录
fhist-kept = 其文件保持原样。在能够读取之前，不会发送任何新文件，已接收的文件会留在该账号的私有文件夹中，也不会向历史记录添加任何内容。
fhist-only-newest = 只显示最新的文件
fhist-last-known = 这是最后已知的内容
fhist-info-title = 文件历史
fhist-info = 此账号有自己的历史记录，最多 500 个已发送或已接收的文件，失败或已取消的也包括在内。更早的会被忘记。每次尝试各占一行。“不知道是否已送达”表示设备可能已有完整文件，但没有说明。日期是结束时间，使用 UTC，形如 2026-09-21。崩溃后，日期表示发现崩溃的时间，旧版本发送的文件没有日期。
fhist-store = 历史记录保存在 TailSocks 数据文件夹中该账号文件夹里的 taildrop.json 中。在 macOS 和 Linux 上，只有你能读取该文件 (0600)。其中有名称、设备、大小、时间和原因，但没有文件内容。对于最多 200 次发送和 50 个已接收文件，还保存了它们在这台电脑上的位置，用于重新发送或显示它们。
fhist-export-info = 该文件为 UTF-8 编码并在开头带有标记，每个找到的文件占一行，最新的在前，数量与搜索结果一致。其中没有路径或文件夹。日期形如 2026-09-21T14:13:20+00:00。以 = + - 或 @ 开头的文本前会加一个 '，以免电子表格运行它。
fhist-saved = 已保存的行数：{ $count }。文件：{ $path }
fhist-failed = 无法保存文件：{ $reason }
