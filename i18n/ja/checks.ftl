# The admin console: checks in the background
checks-title = バックグラウンド
checks-switch = バックグラウンドで確認
checks-info = TailSocks は約 6 時間ごとに、このプロファイルのデバイス、ユーザー、キーを読み取ります。新しく対応が必要なものがある場合、プロファイル名と数字だけを含む通知が届きます。設定で通知がオンになっていて、アプリが実行中である必要があります。バックグラウンドプログラムが終了すると、確認は止まります。
checks-ask = 「{ $name }」をバックグラウンドで確認しますか?
checks-ask-what = TailSocks は、毎回確認せずに、約 6 時間ごとにこのプロファイルのデバイス、ユーザー、キーを読み取ります。何も変更しません。
checks-ask-stops = この接続、その出口ノード、同意が必要なリスク、いずれかのアカウントのキルスイッチ、TUN の状態が変わった場合、3 回連続でエラーになった場合、またはバックグラウンドプログラムが終了した場合、確認は止まります。その後は、もう一度オンにする必要があります。
checks-yes = オンにする
checks-again = もう一度オンにする
checks-way-direct = このプロファイルと同様に、直接接続だけを使います。TUN の場合は TUN を通ります。
checks-way-proxy = このプロファイルと同様に、プロキシ { $proxy } だけを使います。
checks-way-account = アカウント「{ $name }」経由でのみ行います。接続されていない場合、何も送信されません。
checks-running = 確認中…
checks-next = 次回は { $span } 後
checks-last = 最後の回答 { $ago }。対応待ちが見つかりました: { $count }
checks-unknown = 不明: { $parts }
checks-error = エラー: { $reason }

admin-stop-start = 停止: 再び許可が必要です
admin-stop-way = 停止: 接続、その出口ノードやリスク、キルスイッチ、TUN が変わった可能性があります
admin-stop-refused = 停止: サーバーがトークンまたはキーを拒否しています
admin-stop-errors = エラーのため停止
