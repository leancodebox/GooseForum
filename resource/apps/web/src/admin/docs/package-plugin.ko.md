### 슬롯에 맞는 플러그인 만들기

ZIP 루트에 `plugin.json`을, `assets/`에 스크립트를 넣으세요. 아래는 테마 전용 예제입니다. 전역 플러그인은 `format: 2`, `target: "global"`을 사용하며 `theme`, `slot`, `contract`를 생략합니다. 내장 테마가 지원하는 표준 사이드바는 `theme` 없이 `format: 2`, `target: "slot"`, `slot: "sidebar"`, `contract: 1`을 사용합니다.

#### plugin.json

`theme`, `slot`, `contract`가 대상과 일치해야 합니다. `fields`로 정의한 설정은 공개되므로 비밀 키를 넣지 마세요.

```json
{{manifest}}
```

#### assets/main.js

이 ES 모듈은 `official-site`의 `sidebar` v1용입니다. 버전이 같아도 테마에 따라 API가 다를 수 있으니 제작자 문서를 확인하세요.

```js
{{entry}}
```

### 마운트 및 정리

`settings`는 플러그인 설정이고 `slotSettings`는 슬롯 설정입니다. `signal`로 비동기 작업을 중단하고 반환하는 함수에서 리스너와 노드를 제거하세요.

### 설치 및 디버깅

```sh
zip -r plugin.zip plugin.json assets
```

테마를 선택하고 ZIP을 검사해 설치하세요. `message`를 입력해 활성화하고 사이트를 새로고침하세요. 한 슬롯에는 하나만 활성화할 수 있습니다. 변경 후 `version`을 올리세요. `resource/`에서 `pnpm build:theme`을 실행하면 `dist/notice.zip`이 생성됩니다.
