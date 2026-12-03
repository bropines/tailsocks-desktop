# Messages start with "afind-". They are about the filters of the devices in the admin console.
afind-filter = { $name }: { $count }
afind-count = 표시: { $count }개 중 { $shown }개
afind-clear = 필터 지우기
afind-owner-all = 모든 소유자
afind-tag-all = 태그 상관없음
afind-offline-title = 오프라인 기간
afind-offline-all = 오프라인 여부 상관없음
afind-offline =
    { $count ->
        [one] 하루 넘게 오프라인
       *[other] { $count }일 넘게 오프라인
    }
