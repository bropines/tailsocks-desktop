# Messages start with "pderp-". They are about the DERP relay regions in the access policy.
pderp-intro = DERP リレーは、直接接続できないデバイスの通信を中継し、直接の経路を見つける手助けをします。
pderp-cut-off = 除外したリージョンを使っているデバイスは、別のリージョンに切り替わります。他のリージョンに到達できない場合、接続が失われる可能性があります。
pderp-account = Tailscale のリージョンとホームリージョンは「{ $name }」から取得しています。
pderp-account-sees = このアカウントには一部のデバイスしか見えません。何もダウンロードも測定もしていません。
pderp-tailscale = Tailscale のリージョン
pderp-excluded-list = テキストで除外
pderp-own = テキストのリージョン
pderp-region = リージョン { $id }
pderp-used = 使用中
pderp-excluded = 除外
pderp-last = 最後の既知のものなので、ここでは除外できません
pderp-unknown = 不明
pderp-not-listed = 名前は不明です
pderp-no-servers = サーバーが不明です
pderp-odd = リージョンではない別のものです
pderp-servers = サーバー: { $count }
pderp-homes = 表示されているデバイスのホームリージョン: { $count }
pderp-exclude = 除外
pderp-yes = テキストで除外
pderp-include = 再び使う
pderp-show = テキストのマップを表示
pderp-omit = OmitDefaultRegions がオンのため、テキストのリージョンだけが使われ、Tailscale のものは使われません。
pderp-none = サーバーのある既知のリージョンがありません。直接接続できないデバイスは互いに到達できません。

pderp-why-headscale = Headscale は、このマップではなく独自の設定のリージョンを使います。ここにはテキストの内容だけが表示されます。
pderp-why-account = Tailscale のリージョンは不明です。この tailnet に接続された、このコンピューターのアカウントが必要です。除外したリージョンを再び使うことだけができます。
pderp-why-devices = このコンピューターのデバイスを読み取れなかったため、Tailscale のリージョンは不明です。除外したリージョンを再び使うことだけができます。
pderp-why-version = どのリージョンが Tailscale のものか不明です。ポリシーを更新してください。それまでは、除外したリージョンを再び使うことだけができます。

pderp-lock-spelling = セクション名は「derpMap」と綴る必要があります。それまでは、テキストでしか変更できません。
pderp-lock-shape = マップに想定外の値があります。修正するまで、テキストでしか変更できません。
pderp-lock-twice = マップに同じものが 2 回あり、どちらが有効か不明です。それまでは、テキストでしか変更できません。
pderp-lock-unclear = 別のセクションが 2 回あるか、綴りが違います。先にテキストで修正してください。

pderp-ask = { $name } を除外しますか?
pderp-ask-homes = これは、表示されているデバイスのホームリージョンです: { $count }。それらは別のリージョンに切り替わります。
pderp-ask-more = ほか: { $count }
pderp-ask-own = テキストのリージョンだけが残ります。それらが失敗すると、直接接続できないデバイスは互いに到達できなくなります。
pderp-ask-others = このアカウントからは見えない他のデバイスも、このリージョンを使っている可能性があります。
pderp-ask-text = これはあなたのテキストを変更するだけです。保存する前に、別の確認があります。
