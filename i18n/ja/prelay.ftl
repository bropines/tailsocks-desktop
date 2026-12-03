# Messages start with "prelay-". They are about peer relays in the access policy.
prelay-intro = ピアリレーは、直接接続できないデバイスの通信を中継するデバイスです。誰がどれを使えるかは、ルールで決めます。
prelay-device = リレーはデバイス自身でオンにしてください。たとえば tailscale set --relay-server-port=40000 を使います。その UDP ポートに到達できる必要があります。
prelay-cut-off = ルールを変更または削除すると、直接接続できないデバイスは遅くなったり、接続を失ったりする可能性があります。
prelay-clients = 厳しいファイアウォールの内側にあるデバイスを選んでください。スマートフォン、ノートパソコン、全員を選ばないでください。それぞれがリレーを試すことになります。
prelay-setting = デバイスのリレーがオンかどうかはデバイス自身の設定なので、ここでは分かりません。デバイス上の tailscale status で分かります。
prelay-field-src = リレーを使える人
prelay-field-dst = リレー
prelay-more = 関係しないデバイス: { $count } 台
prelay-mixed = このグラントには次も含まれています: { $names }
prelay-mixed-info = そのデバイスは「グラント」で変更してください。ここで変更するには、リレー専用のグラントを作成してください。
prelay-split = リレー専用のグラントを作成
prelay-remove = リレーだけを削除
