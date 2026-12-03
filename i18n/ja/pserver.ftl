# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = このコンピューターについてのサーバーの回答
pserver-info = 現在のポリシー全体も送信され、両方が許可する内容を比較します。
pserver-info-who = このコンピューターが tailnet にある場合、そのユーザーのログインと、ポート 22 と 443 のアドレスも送信されます。
pserver-info-headscale = Headscale は、誰がこのコンピューターにアクセスできるかを答えられません。問い合わせないため、不明のままです。
pserver-not-asked = 誰がこのコンピューターにアクセスできるかをサーバーに問い合わせていないため、不明です。
pserver-not = これはこのコンピューターについてのサーバーの回答にすぎません。他のデバイス、他の受信ポート、Tailscale SSH は確認されません。

pserver-before-lost = サーバーによると、現在許可されている何かが失われます
pserver-before-unknown = 何かが失われるか不明です
pserver-before-wider = サーバーによると、現在より多くが許可されます
pserver-before-same = これらの質問に対するサーバーの回答は変わりません
pserver-before-absent = このコンピューターはこの tailnet にないため、問い合わせるものがありませんでした

pserver-ask-user = { $name } がアクセスできるもの
pserver-ask-port = { $name } にアクセスできる人
pserver-nobody = このコンピューター
pserver-is-lost = 失われるものがあります
pserver-is-unknown = 不明
pserver-is-wider = 増えます
pserver-is-same = 差はありません
pserver-rewritten = ルールの書き方は変わりましたが、意味は同じです。

pserver-lost = 失われるもの: { $what }
pserver-gained = 新たに加わるもの: { $what }
pserver-less = 想定されていたがないもの: { $what }
pserver-extra = 想定されていないがあるもの: { $what }
pserver-device = { $name }、ポート { $ports }
pserver-device-both = { $name }、ポート { $ports } (ポート { $both } は差なし)
pserver-wildcard = ポート { $ports } に対する「*」。ルーターの背後のネットワークとインターネットも含まれます。
pserver-word = { $word } (TailSocks はこれがどのデバイスか把握していません)
pserver-more = 一覧にないその他のエントリ: { $count }

pserver-why-devices = すべてのデバイスを読み取れなかったため、どれがこのコンピューターか不明です
pserver-why-account = このアカウントがどのデバイスか不明です
pserver-why-unsupported = Headscale はこれに答えられません。そのため何も送信していません。
pserver-why-way = 質問がサーバーにどう届くか不明です。そのため何も送信していません。
pserver-why-limit = 質問が多すぎます。この数だけは問い合わせていません
pserver-why-version = サーバーのポリシーが別のものになっているため、問い合わせていません
pserver-why-changed = このコンピューターまたはサーバーへの経路が変わったか不明なため、サーバーに問い合わせていません
pserver-why-no-save = 比較対象がありません。保存内容がもう不明か、すでに確認済みです
pserver-why-before = 保存前の回答に不明なものがあったため、比較対象がありません

pserver-after-title = 保存後の確認
pserver-after-info = ポリシーは保存されました。この確認では、何も再保存せず、何も元に戻しません。
pserver-asking = このコンピューターについてサーバーに問い合わせ中…
pserver-after-lost = サーバーによると、想定されていた何かが許可されていません
pserver-after-unknown = アクセスが想定どおりか不明です
pserver-after-wider = サーバーによると、想定より多くが許可されています
pserver-after-same = これらの質問に対するサーバーの回答は想定どおりです
pserver-after-absent = このコンピューターはこの tailnet にないため、問い合わせるものがありませんでした
pserver-outdated = この確認の後に何かが変わったため、その結果はもう当てはまりません。アクセスが想定どおりか不明です。
