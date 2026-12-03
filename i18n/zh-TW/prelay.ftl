# Messages start with "prelay-". They are about peer relays in the access policy.
prelay-intro = 對等中繼是為無法直連的裝置轉送流量的裝置。規則會指定誰可以使用哪些中繼。
prelay-device = 請在裝置本身開啟中繼，例如使用 tailscale set --relay-server-port=40000。它的 UDP 連接埠必須可以連通。
prelay-cut-off = 如果你變更或移除規則，無法直連的裝置可能會變慢或失去連線。
prelay-clients = 請選擇位於嚴格防火牆後的裝置，而不是手機、筆記型電腦或所有人：每一台都會嘗試使用這些中繼。
prelay-setting = 裝置的中繼是否開啟是它自己的設定，因此這裡不會顯示。請在該裝置上執行 tailscale status 查看。
prelay-field-src = 誰可以使用中繼
prelay-field-dst = 中繼
prelay-more = 另有未參與的裝置：{ $count } 台
prelay-mixed = 此授權還包含：{ $names }
prelay-mixed-info = 請在「授權」下變更其裝置。若要在這裡變更，請為中繼建立專屬授權。
prelay-split = 為中繼建立專屬授權
prelay-remove = 僅移除中繼
