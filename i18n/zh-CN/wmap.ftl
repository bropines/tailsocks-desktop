# Messages start with "wmap-". They are about the world map of exit nodes.
# The zoom buttons and "Try again" are those of the tailnet map ("tmap-").

wmap-open = 世界地图
wmap-open-line = 按地点显示出口节点
wmap-title = 出口节点世界地图
wmap-info = 每个标记是一个有出口节点的地点。地点由出口节点自己报告：不会在互联网上查询，也不会从互联网加载地图。
    带数字的标记表示在当前缩放比例下靠得太近而无法区分的地点，数字是它们的出口节点数。点击它可放大。放大也无法分开时，会把它们列出来。
    带一圈环的圆点是列在地图下方的地点。带两圈环的圆点是正在使用的出口节点所在的地点。
    点击地点可列出其出口节点，点击某一行即可使用：这与出口节点页面上的选择相同。
    拖动地图可移动它。滚轮、Ctrl 加滚轮、双指捏合和按钮可缩放。键盘操作：方向键移动，加号和减号缩放，0 显示所有地点。
    没有说明地点的出口节点不在地图上。它在出口节点列表中，地图会说明有多少个。
wmap-count = { $places } 个地点，{ $nodes } 个出口节点
wmap-name = 出口节点世界地图：{ $places } 个地点，{ $nodes } 个出口节点。可用 Tab 键访问这些标记。出口节点列表中包含全部节点。
wmap-marker = { $place }，出口节点：{ $count }
wmap-area = 合计出口节点：{ $count }
wmap-hint = 在地图上选择一个地点以查看其出口节点。
wmap-unplaced = 没有地点的出口节点：{ $count }。它们在出口节点列表中。
wmap-show-list = 显示列表
wmap-none = 没有出口节点说明自己的位置
wmap-none-line = 它们都在出口节点列表中。
wmap-places-failed = 无法查询地点：{ $reason }
wmap-asking = 正在询问出口节点的位置
wmap-unknown = 目前不知道地点。
