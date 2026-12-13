### 최소 테마 만들기

빈 디렉터리에 다음 두 파일을 만드세요. GoHTML과 관리자 화면은 코어에서 관리합니다. 이 예제는 사이트에 제목만 표시하므로 테스트 환경에서 확인하세요.

#### theme.json

`format`과 `pageMajor`는 1입니다. `id`는 영문 소문자로 시작하고 영문 소문자, 숫자, 하이픈만 사용합니다. `default`는 예약어입니다. `fields`로 설정 양식을 만들며 값은 공개됩니다.

```json
{{manifest}}
```

#### assets/main.js

페이지 데이터와 테마 설정을 읽습니다. 실제 테마에서는 `page.component`에 따라 화면을 렌더링하고 리소스에는 상대 경로를 사용하세요.

```js
{{entry}}
```

### 플러그인 슬롯 추가

아래 속성을 추가하세요. 테마가 `bundle.slots`를 읽고 플러그인을 직접 로드하고 해제해야 합니다. 호출 방식이 바뀌면 `contract`를 올리세요.

```json
"slots": [{ "id": "sidebar", "name": "Sidebar", "contract": 1 }]
```

### 패키징과 테스트

```sh
zip -r theme.zip theme.json assets
```

테마 관리에서 ZIP을 검사하고 설치한 뒤 설정하고 활성화하세요. 사이트를 새로고침하고 리소스가 준비되지 않았으면 다시 동기화하세요. 변경 후 `version`을 올리세요. `resource/`에서 `pnpm build:theme`을 실행하면 `dist/official-site.zip`이 생성됩니다.

### 페이지 경로

- **둘러보기**: `/` `/search` `/members` `/links` `/sponsors`
- **게시글**: `/p/post/:id` `/p/post/:id/:postNo`
- **카테고리**: `/categories` `/c/:slug/:id` `/c/:slug/:id/l/:sort`
- **사용자**: `/u/:userId` `/u/:userId/:section` `/u/:userId/:section/:subsection`
- **계정**: `/login` `/reset-password` `/oauth2/consent`
- **개인 메뉴**: `/messages` `/notifications` `/drafts` `/settings` `/access-groups`
- **작성 및 관리**: `/publish` `/moderation` `/theme-preview`
- **테마 적용 제외**: `/admin` `/admin/*path` `/terms` `/privacy` `/activate`
