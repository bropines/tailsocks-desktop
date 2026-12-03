# Messages start with "lock-". They are about Tailnet Lock.

lock-title = Tailnet Lock
lock-line = デバイスの署名
lock-state = 署名の検証
lock-state-hint = Tailnet Lock が有効な場合、信頼されたキーを持つデバイスが署名したデバイスだけが、他のデバイスに接続できます。コントロールサーバーだけではデバイスを追加できません。これは、このデバイスが把握している内容です。
lock-again = もう一度確認
lock-connect = アカウントの接続中のみ判明します
lock-on = オン
lock-off = このデバイスではオフ
lock-off-hint = このデバイスは署名を検証しません。tailnet でロックがオンでも、そのデータを読み込めなかった場合、tailscaled はこう表示します。
lock-unavailable = このサーバーは提供していません
lock-unavailable-hint = コントロールサーバーがこのデバイスに Tailnet Lock を提供していないため、署名は検証されません。Headscale にはロックがありません。Tailscale では、プランによります。
lock-unclear = アプリが応答を理解できません

# This device
lock-device = このデバイス
lock-self = 署名
lock-can-sign = 署名済みで、他のデバイスに署名できます
lock-is-signed = 署名済み
lock-locked-out = 未署名: 他のデバイスに到達できません
lock-key = 署名用のキー
lock-key-hint = このキーは公開されています。このデバイスが他のデバイスに署名できるようにするには、信頼されたキーに追加できる人にこれを渡してください。
lock-no-key = まだありません
lock-sign-me = 信頼されたデバイス用のコマンド
lock-sign-me-hint = このデバイスに署名します。信頼されたキーを持つデバイスで実行してください。

# The trusted keys
lock-keys = 信頼されたキー
lock-keys-title = キー { $count }
lock-keys-own = このデバイスのもの
lock-keys-auth = 認証キーのもの
lock-keys-device = 別のデバイスのもの
lock-keys-votes = 票数: { $count }

# Devices that are not let in
lock-waiting = 署名待ち
lock-waiting-none = 待機中のデバイスはありません
lock-not-signer = このデバイスは署名できません
lock-not-signer-hint = そのキーは信頼されていません。“コピー” でデバイスに署名するコマンドをコピーします。信頼されたキーを持つデバイスで実行してください。
lock-ask = 署名…
lock-sign = 署名
lock-signing = 署名中…
lock-signed = “{ $name }” の署名が受け入れられました
lock-signed-line = tailscaled が把握すると、一覧が変わります
lock-refused = 署名があるのにブロックされています
lock-refused-why = ここでは署名できません
lock-refused-hint = これらのデバイスの署名は受け入れられていません。署名したキーがもう信頼されていないか、デバイスに新しいキーがあるか、誰かがそのキーをコピーした可能性があります。tailscaled はどれなのかを教えてくれないため、先に調べてください。“コピー” でデバイスのキーをコピーします。
lock-more = 表示されていないデバイス: { $count }

# The question
lock-question = “{ $name }” に署名しますか？
lock-question-changed = このデバイスは、このキーではもう待機していません。これを閉じて、もう一度一覧を確認してください。
lock-question-means = 署名により、このデバイスが tailnet に入れます。その後、tailnet のルールが許す範囲で、あなたや他の人のデバイスに接続できます。ここでは簡単に元に戻せません。
lock-question-check = 名前は偽装できます。キー全体を、デバイス自身のキーと比較してください。

# What is only possible with commands
lock-commands = その他の変更
lock-commands-where = Tailscale 自身のコマンドでのみ可能
lock-commands-hint = TailSocks はロックのオン・オフも、信頼されたキーの変更も行いません。公式の Tailscale プログラムを、信頼されたキーを持つ（または持つ予定の）デバイスで使ってください。ロックをオンにするには、信頼されたキーを渡します。その後、ロックをオフにするためのシークレットが一度だけ表示されます。安全な場所に保管してください。TailSocks はこれを必要としないため、ここには絶対に入力しないでください。
lock-init = ロックをオンにする
lock-add = 別のキーを信頼する
lock-remove = キーの信頼をやめる
lock-disable = 全員のロックをオフにする
