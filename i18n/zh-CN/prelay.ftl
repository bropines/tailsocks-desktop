# Messages start with "prelay-". They are about peer relays in the access policy.
prelay-intro = 对等中继是为无法直连的设备转发流量的设备。规则决定谁可以使用哪些中继。
prelay-device = 请在设备本身上开启中继，例如使用 tailscale set --relay-server-port=40000。其 UDP 端口必须可以访问。
prelay-cut-off = 如果你更改或移除规则，无法直连的设备可能会变慢或断开连接。
prelay-clients = 请选择位于严格防火墙之后的设备，而不是手机、笔记本电脑或所有人：每台设备都会尝试使用这些中继。
prelay-setting = 设备的中继是否开启是它自己的设置，所以这里不会显示。请在设备上运行 tailscale status 查看。
prelay-field-src = 谁可以使用中继
prelay-field-dst = 中继
prelay-more = 另有未参与的设备：{ $count } 台
prelay-mixed = 此授权还包含：{ $names }
prelay-mixed-info = 请在“授权”下更改其设备。若要在此更改，请为中继单独建立一条授权。
prelay-split = 为中继单独建立授权
prelay-remove = 仅移除中继
