# Messages start with "pserver-". They are about what the server says about this computer's access, before and after a policy is saved.
pserver-title = 서버가 이 컴퓨터에 대해 알려 주는 내용
pserver-info = 두 정책이 허용하는 것을 비교하기 위해 현재 정책 전체도 함께 전송됩니다.
pserver-info-who = 이 컴퓨터가 tailnet에 있으면 사용자의 로그인과 22번, 443번 포트가 포함된 주소도 함께 전송됩니다.
pserver-info-headscale = Headscale은 누가 이 컴퓨터에 접근할 수 있는지 알려 주지 못합니다. 문의하지 않으므로 알 수 없는 상태로 남습니다.
pserver-not-asked = 누가 이 컴퓨터에 접근할 수 있는지 서버에 문의하지 않았으므로 알 수 없습니다.
pserver-not = 이 컴퓨터에 대한 서버의 답변일 뿐입니다. 다른 기기, 다른 들어오는 포트, Tailscale SSH는 점검하지 않습니다.

pserver-before-lost = 서버에 따르면 지금 허용된 것 중 일부가 사라집니다
pserver-before-unknown = 사라지는 것이 있는지 알 수 없습니다
pserver-before-wider = 서버에 따르면 지금보다 더 많이 허용됩니다
pserver-before-same = 이 질문에 대한 서버의 답변은 바뀌지 않습니다
pserver-before-absent = 이 컴퓨터는 이 tailnet에 없으므로 문의할 것이 없었습니다

pserver-ask-user = { $name }이(가) 접근할 수 있는 것
pserver-ask-port = { $name }에 접근할 수 있는 사람
pserver-nobody = 이 컴퓨터
pserver-is-lost = 일부 사라짐
pserver-is-unknown = 알 수 없음
pserver-is-wider = 더 많아짐
pserver-is-same = 차이 없음
pserver-rewritten = 규칙이 다르게 작성되었지만 의미는 같습니다.

pserver-lost = 사라질 항목: { $what }
pserver-gained = 새로 생길 항목: { $what }
pserver-less = 예상했지만 없음: { $what }
pserver-extra = 예상하지 않았지만 있음: { $what }
pserver-device = { $name }, 포트 { $ports }
pserver-device-both = { $name }, 포트 { $ports } (포트 { $both }은(는) 차이 없음)
pserver-wildcard = 포트 { $ports }에 대한 “*”. 라우터 뒤의 네트워크와 인터넷도 포함합니다.
pserver-word = { $word } (TailSocks는 어떤 기기인지 알지 못합니다)
pserver-more = 나열되지 않은 추가 항목: { $count }

pserver-why-devices = 모든 기기를 읽지 못해서 어느 것이 이 컴퓨터인지 알 수 없습니다
pserver-why-account = 이 계정이 어느 기기인지 알 수 없습니다
pserver-why-unsupported = Headscale은 이에 답할 수 없습니다. 이에 대해 아무것도 전송하지 않았습니다.
pserver-why-way = 질문이 서버에 어떻게 도달할지 알 수 없습니다. 이에 대해 아무것도 전송하지 않았습니다.
pserver-why-limit = 질문이 너무 많습니다. 이만큼은 문의하지 않았습니다
pserver-why-version = 서버에 이제 다른 정책이 있어서 문의하지 않았습니다
pserver-why-changed = 이 컴퓨터나 서버로 가는 경로가 바뀌었거나 알 수 없어서 서버에 문의하지 않았습니다
pserver-why-no-save = 비교할 대상이 없습니다. 저장 내용을 더 이상 알 수 없거나 이미 점검했습니다
pserver-why-before = 저장 전에 일부 답변을 알 수 없어서 비교할 대상이 없습니다

pserver-after-title = 저장 후 점검
pserver-after-info = 정책이 저장되었습니다. 이 점검은 아무것도 다시 저장하거나 되돌리지 않습니다.
pserver-asking = 서버에 이 컴퓨터에 대해 문의하는 중…
pserver-after-lost = 서버에 따르면 예상했던 것이 허용되지 않습니다
pserver-after-unknown = 접근이 예상과 같은지 알 수 없습니다
pserver-after-wider = 서버에 따르면 예상보다 더 많이 허용됩니다
pserver-after-same = 이 질문에 대한 서버의 답변이 예상과 같습니다
pserver-after-absent = 이 컴퓨터는 이 tailnet에 없으므로 문의할 것이 없었습니다
pserver-outdated = 이 점검 이후 상태가 바뀌어 결과가 더 이상 적용되지 않습니다. 접근이 예상과 같은지 알 수 없습니다.
