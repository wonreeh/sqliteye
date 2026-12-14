# SQLiteye 

SQLite TUI Client

![SQLiteye 실행 화면: 테이블 탐색, 스키마 확인, 더보기](docs/demo.gif)

## SQLiteye ?

SQLite + Eye = SQLiteye

## 목적

- SQLite의 특성상 서버의 데이터를 확인하려면 서버에서 DB 파일을 직접 접근해야 합니다.
- 터미널 환경으로 접속시 SQLite DB파일 조회를 간편하게 하면 좋겠다는 생각으로 직접 사용하기 위해 AI와 함께 개발하게 되었습니다.
- 이미 범용 DB를 지원하는 TUI 툴들이 존재하지만 SQLiteye는 SQLite 전용의 심플한 도구가 되었으면 합니다.
- 부디 AI Slop이 되지 않기를...

## 기술 스택

| 기술 | 용도 |
| --- | --- |
| Go | 애플리케이션 구현 |
| Bubble Tea v2 | TUI 상태 및 이벤트 처리 |
| Bubbles v2 | 테이블과 키 바인딩 등 TUI 컴포넌트 |
| Lip Gloss v2 | 터미널 레이아웃과 색상 스타일 |
| modernc.org/sqlite | CGO가 필요 없는 SQLite 드라이버 |

## 설치

최소 빌드 버전은 Go 1.26.0입니다. SQLite 드라이버는 CGO 없이 빌드할 수 있습니다.

```sh
go install github.com/wonreeh/sqliteye@latest
sqliteye /path/to/database.db
```

설치 디렉터리인 `GOBIN`을 `PATH`에 추가해야 합니다. `GOBIN`을 설정하지 않았다면
`go env GOPATH`로 확인한 경로의 `bin` 디렉터리에 설치됩니다.
Go 1.21 이상에서 `GOTOOLCHAIN=auto`를 사용하면 필요한 Go 툴체인을 자동으로
내려받을 수 있습니다. 자세한 동작은 [Go 툴체인 문서](https://go.dev/doc/toolchain)를 참고하세요.

## 소스에서 실행

```sh
go run . /path/to/database.db

go build .
./sqliteye /path/to/database.db
```

기존 DB 파일을 읽기 전용으로 엽니다. 파일이 없는 경우 자동으로 생성하지는 않습니다.

## 테마

기본 테마는 `dark`입니다. `-theme` 옵션은 DB 경로 앞에 지정합니다.

```sh
go run . -theme dark testdata/demo.db
go run . -theme light testdata/demo.db
```

지원하는 색상 표현 범위는 터미널 설정에 따라 달라질 수 있습니다.
`NO_COLOR=1`이 설정된 환경에서는 색상을 표시하지 않습니다. 
현재 실행에서만 설정을 해제하려면 다음처럼 실행합니다.

```sh
env -u NO_COLOR go run . -theme dark testdata/demo.db
```

## 테스트용 DB

가상 데이터가 담긴 `testdata/demo.db`로 바로 실행할 수 있습니다.

```sh
go run . testdata/demo.db
```

| 테이블 / 뷰 | 데이터 |
| --- | --- |
| `users` | 사용자 5명: 한글, 중국어, 이모지, 긴 문자열, 줄바꿈, NULL과 빈 문자열 |
| `products` | 상품 4개: 가격과 재고 |
| `orders` | 주문 5개: 외래 키와 상태 |
| `attachments` | 일반 BLOB, 빈 BLOB, NULL |
| `event_logs` | 로그 250개: 100 → 200 → 250행 더보기 확인 |
| `empty_table` | 빈 테이블 |
| `order_summary` | 사용자 - 상품 - 주문을 연결한 뷰 |

생성 SQL은 `testdata/demo.sql`에 있습니다. SQLite CLI가 설치되어 있으면
새 파일에 같은 데이터를 생성할 수 있습니다.

```sh
sqlite3 /tmp/sqliteye-demo-copy.db < testdata/demo.sql
```

## 현재 기능

- 테이블 및 뷰 목록
- 선택한 테이블 또는 뷰의 첫 100행 미리보기와 100행씩 더보기
- 결과 행 탐색과 열 단위 가로 이동
- 테이블/뷰 스키마: 컬럼, 생성 SQL, 인덱스, 외래 키 확인
- 여러 줄 SQL 편집과 읽기 전용 쿼리 실행, 실행 시간 표시
- 비동기 조회, 5초 조회 제한, 이전 조회 결과 무시
- `NULL`, 빈 문자열, BLOB 구분

> (예정) 셀 편집 등.


## 키 조작

| 키 | 동작 |
| --- | --- |
| `Tab` / `Shift+Tab` | 목록과 결과 영역 포커스 이동 |
| `↑` / `↓`, `j` / `k` | 행 이동; 목록에서는 선택한 객체를 조회 |
| `n` | 결과 영역에서 다음 100행을 추가로 불러오기; 실패 시 재시도 |
| `s` | 선택한 테이블 또는 뷰의 스키마 화면 열기 |
| `q` | 왼쪽 목록을 유지하고 오른쪽에 SQL 편집기와 실행 결과 열기 |
| `PgUp` / `PgDn`, `g` / `G` | 페이지 또는 처음·마지막 행 이동 |
| `←` / `→`, `h` / `l` | 결과 영역에서 표시 시작 열 이동 |
| `Enter` / `Esc` | 결과 / 목록으로 포커스 이동 |
| `r` | 목록과 미리보기 새로고침 |
| `x` / `Ctrl+C` | 종료 |

최소 터미널 크기는 60열 × 12행입니다.
결과 영역에서 마지막 행을 선택한 상태로 `↓`, `j`, `PgDn` 등을 누르면 다음 100행을 추가로 로드합니다.
추가 조회 중에도 기존 데이터를 탐색할 수 있으며, 마지막 데이터까지 불러오면 상태 표시가 `all loaded`로 바뀝니다.
결과 패널 제목 오른쪽에는 현재 보이는 열 범위와 전체 열 수(예: `1–3/8`)를 표시합니다.
숨겨진 열이 있는 방향은 `←` 또는 `→`로 강조하고, 이동할 수 없는 방향은 `·`로 표시합니다.
모든 열이 화면에 보이면 오른쪽으로 더 이동하지 않습니다.

## SQL 실행

목록이나 미리보기에서 `q`를 누르면 오른쪽 위에 SQL 편집기, 아래에 결과가 표시됩니다.
처음 열 때는 선택한 테이블이나 뷰를 최대 100행까지 조회하는 기본 SQL이 자동으로 실행됩니다.
결과가 표시된 뒤에도 편집기에 포커스가 유지되므로 바로 SQL을 수정할 수 있습니다.
`Ctrl+G`로 전체를 선택한 뒤 원하는 SQL을 입력하거나 붙여넣고 `Ctrl+R` 또는 `F5`를 눌러 실행합니다.

```sql
SELECT customer, product, total_price
FROM order_summary
WHERE status = 'paid'
ORDER BY total_price DESC;
```

| 키 | 동작 |
| --- | --- |
| `Ctrl+R` / `F5` | 편집기 전체 SQL 실행. 실행 중 다시 누르면 기존 요청을 취소하고 재실행 |
| `Tab` / `Shift+Tab` | 목록 → 편집기 → 결과 순서 또는 역순으로 포커스 이동 |
| `Enter` | 편집기에서 줄바꿈, 목록이나 결과에서 편집기로 이동 |
| `s` | 목록이나 결과에서 선택한 테이블 또는 뷰의 스키마 확인 |
| `Esc` | 실행 중이면 취소, 결과에서는 편집기로 이동, 편집기나 목록에서는 탐색 화면으로 복귀 |
| `q` | 목록이나 결과에서 SQL 편집기로 이동 |
| `x` / `Ctrl+C` | 앱 종료. 편집기에서는 `q`와 `x` 모두 일반 문자로 입력되며 `Ctrl+C`로 종료 |

SQL 화면에서 목록을 이동해도 작성한 SQL과 결과는 바뀌지 않습니다.
탐색 화면으로 돌아가면 원래 선택과 미리보기가 복원됩니다. 다시 `q`를 누르면 재실행 없이 마지막 SQL과 결과가 표시됩니다.
SQL을 수정한 뒤 재실행하기 전에는 결과 제목에 `SQL changed`가 표시됩니다.

한 번에 읽기 전용 SQL 한 문장만 실행합니다. `SELECT`, `WITH`, `EXPLAIN QUERY PLAN SELECT`를 사용할 수 있으며
쓰기, `ATTACH`, 직접 실행하는 `PRAGMA` 등은 허용하지 않습니다.
실행 시간은 5초로 제한합니다. 결과는 최대 1,000행까지 표시하며, 더 많은 행이 있으면
`result truncated`가 표시됩니다. 다음 행을 보려면 정렬 기준과 `LIMIT`, `OFFSET`을 SQL에 지정하세요.

## 스키마 확인

목록이나 결과 영역에서 `s`를 누르면 현재 선택한 객체의 스키마를 엽니다.
`Esc` 또는 `s`로 닫으면 기존 데이터, 선택 행, 열 위치와 포커스를 유지합니다.

| 탭 | 표시 정보 |
| --- | --- |
| `1 Columns` | 컬럼명·타입, 명시된 NOT NULL, 기본값, PK 순서, 생성·숨김 컬럼 |
| `2 SQL` | CREATE TABLE 또는 CREATE VIEW SQL |
| `3 Indexes` | 인덱스 컬럼·정렬·콜레이션, UNIQUE·부분 인덱스, 생성 SQL |
| `4 Foreign keys` | 복합 외래 키의 컬럼 대응, 참조 테이블, ON UPDATE·ON DELETE |

스키마 화면에서 `1`–`4`, `Tab` / `Shift+Tab`, `←` / `→`로 탭을 이동합니다.
`↑` / `↓`, `j` / `k`, `PgUp` / `PgDn`으로 스크롤하고, `g` / `G`로 처음·끝으로 이동합니다.
긴 SQL은 화면 너비에 맞춰 줄바꿈합니다. `r`은 스키마만 다시 조회하며 `x`는 앱을 종료합니다.

NOT NULL 항목은 SQLite 메타데이터에 명시된 플래그입니다. INTEGER PRIMARY KEY처럼
별도 SQLite 규칙이 적용되는 경우가 있으므로 NULL 입력 가능 여부를 단독으로 판정하는 값은 아닙니다.
기본값 없음과 명시적인 DEFAULT NULL을 구분해 표시합니다.


## 라이선스

[MIT License](LICENSE) — Copyright (c) 2026 Won Reeh
