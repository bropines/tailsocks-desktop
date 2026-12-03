# Messages start with "fhist-". They are about the history of sent and received files: search and CSV.

fhist-search = 이름, 기기, 날짜로 검색
fhist-export = CSV 내보내기
fhist-none = 아직 보내거나 받은 파일이 없습니다
fhist-received = 받음
fhist-unsure = 도착했는지 알 수 없음
fhist-problem = 기록을 읽을 수 없습니다
fhist-kept = 해당 파일은 그대로 남습니다. 읽을 수 있게 될 때까지 새로 보내지 않고, 받은 파일은 계정의 비공개 폴더에서 대기하며, 기록에는 아무것도 추가되지 않습니다.
fhist-only-newest = 최신 파일만 표시됩니다
fhist-last-known = 마지막으로 알려진 내용입니다
fhist-info-title = 파일 기록
fhist-info = 이 계정에는 실패하거나 취소된 것을 포함해 보내거나 받은 파일 최대 500개의 자체 기록이 있습니다. 더 오래된 것은 잊습니다. 시도마다 별도의 줄이 있습니다. “도착했는지 알 수 없음”은 기기가 파일 전체를 가지고 있을 수 있지만 알려 주지 않았다는 뜻입니다. 날짜는 종료 시점이며 UTC 기준으로 2026-09-21처럼 표시됩니다. 충돌이 발생한 뒤에는 그것을 알아챈 시점을 나타내며, 이전 버전에서 보낸 항목에는 날짜가 없습니다.
fhist-store = 기록은 TailSocks 데이터 폴더 안의 계정 폴더에 있는 taildrop.json에 있습니다. macOS와 Linux에서는 본인만 이 파일을 읽을 수 있습니다(0600). 이름, 기기, 크기, 시간, 이유가 들어 있지만 파일의 내용은 없습니다. 보내기 200개와 받은 파일 50개까지는 다시 보내거나 표시하기 위해 이 컴퓨터에서의 위치도 저장합니다.
fhist-export-info = 파일은 시작 부분에 표식이 있는 UTF-8이며, 찾은 파일마다 한 행씩 최신순으로 검색 결과만큼 들어 있습니다. 경로나 폴더는 없습니다. 날짜는 2026-09-21T14:13:20+00:00 형식입니다. =, +, -, @로 시작하는 텍스트 앞에는 스프레드시트가 실행하지 않도록 '가 붙습니다.
fhist-saved = 저장된 행: { $count }. 파일: { $path }
fhist-failed = 파일을 저장할 수 없었습니다: { $reason }
