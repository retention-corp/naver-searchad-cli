# 네이버 검색광고 CLI

## 로그인 없이 바로 실행하기

**[맥 공용 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-macos.zip) · [윈도우 x64 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-windows-x64.zip) · [윈도우 ARM64 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-windows-arm64.zip)**

1. 브라우저에서 위 링크로 ZIP을 받습니다. GitHub 로그인이나 AI 앱의 GitHub 연결, Git·Go 설치는 필요 없습니다. 맥은 애플 실리콘과 인텔이 같은 파일을 씁니다.
2. 압축을 풀고 `시작하기.txt`를 엽니다. 실행 파일이 있는 폴더에서 터미널 또는 파워셸을 엽니다.
3. 맥은 `./naver-searchad keywords compare --demo 커피 원두 콜드브루`, 윈도우는 `.\naver-searchad.exe keywords compare --demo 커피 원두 콜드브루`를 실행합니다. `"mode": "demo"`와 `"status": "ok"`가 보이면 정상입니다.

데모는 오프라인에서 합성 데이터로 실행됩니다. 실조회는 [본인 계정의 네이버 검색광고 API 인증 정보](#실제-계정-연결)가 필요합니다. 맥은 애플 공증을 받지 않았고 윈도우는 배포자 서명이 없습니다. 기기 정책이 실행을 제한하면 관리자에게 확인하세요. [개발판 안내와 파일 검증값](https://github.com/retention-corp/naver-searchad-cli/releases/tag/v0.1.0-dev)

## 지원 범위

네이버 검색광고 계정의 광고 운영, 입찰 예측, 전환 분석, 비즈머니, 보고서를 터미널에서 다룹니다. 개발 버전은 0.1.0-dev입니다. [공식 API 문서](https://naver.github.io/searchad-apidoc/)의 공개 작업 125개를 33개 그룹으로 묶었습니다. 동일한 경로도 조회 조건이나 메서드가 다르면 별도 작업으로 셉니다.

네이버의 공식 배포 프로그램이 아닙니다. 현재 버전은 공개 작업 125개의 요청 생성과 모의 전송을 테스트했습니다. 실제 광고 계정에서는 키워드 조회를 검증했습니다. 변경·삭제 명령은 미리보기로 대상과 요청 내용을 먼저 확인하세요.

## 소스에서 빌드하기

Git과 Go 1.22 이상이 필요합니다. 실행 파일에 API 명세가 포함되며 데모에는 인증 정보가 필요 없습니다.

```sh
git clone https://github.com/retention-corp/naver-searchad-cli.git
cd naver-searchad-cli
go build -trimpath -o naver-searchad .
./naver-searchad keywords compare --demo 커피 원두 콜드브루
```

윈도우 파워셸(PowerShell)에서는 위의 첫 두 줄을 실행한 뒤 아래 명령으로 빌드합니다. 이후 예제의 `./naver-searchad`는 `.\naver-searchad.exe`로 바꿉니다.

```powershell
go build -trimpath -o naver-searchad.exe .
.\naver-searchad.exe keywords compare --demo 커피 원두 콜드브루
```

## 명령 찾기

```sh
./naver-searchad api groups
./naver-searchad api list campaigns
./naver-searchad api campaigns update --help
./naver-searchad api campaigns update --schema
```

`api list --json`은 전체 작업의 경로와 옵션을 반환합니다. `--schema`는 해당 작업의 본문 속성, 자료형, 열거값과 참고할 객체 정의를 보여 줍니다. 옵션 이름은 대소문자를 구분합니다.

## 요청 미리보기

다음 명령은 모두 로컬에서 요청만 만듭니다. 출력의 `mode`가 `preview`인지 확인합니다. 본문은 입력한 대로 표시하므로 고객 정보가 담긴 미리보기는 공유하지 마세요.

```sh
./naver-searchad api campaigns list
./naver-searchad api adgroups by-campaign --nccCampaignId cmp-demo
./naver-searchad api keywords by-adgroup --nccAdgroupId grp-demo
./naver-searchad api campaigns update --campaignId cmp-demo --fields userLock --body '{"nccCampaignId":"cmp-demo","userLock":true}'
./naver-searchad api keywords update --nccKeywordId nkw-demo --fields bidAmt --body '{"nccKeywordId":"nkw-demo","bidAmt":120}'
./naver-searchad api ads delete --adId ad-demo
./naver-searchad api stats get --id cmp-demo --fields '["impCnt","clkCnt","salesAmt"]' --datePreset last7days
./naver-searchad api master-reports create --body '{"item":"Campaign"}'
./naver-searchad api bizmoney get
```

- JSON 본문은 `--body @request.json` 또는 `--body -`로도 읽습니다. 파워셸에서 인용부호 문제가 생기면 UTF-8 파일을 사용합니다.
- 배열 쿼리는 `--ids a --ids b`처럼 옵션을 반복합니다. 문자열 쿼리는 명세가 요구하는 쉼표 목록 또는 JSON 문자열을 그대로 전달합니다.
- 서류 업로드는 `api documents upload --file 문서.pdf --data 값`으로 지정합니다. 미리보기는 파일명만 표시합니다.
- 완료된 보고서는 `api master-reports get --id 작업ID --download 새파일.tsv` 또는 `api stat-reports get --reportJobId 작업ID --download 새파일.tsv`에 `--live`를 붙여 받습니다. 다운로드 URL은 출력하지 않습니다.

## 실제 계정 연결

1. 본인 또는 위탁받은 광고 계정의 인증 정보를 로컬에서만 사용합니다. 1Password의 `op run` 등으로 `NAVER_ADS_API_KEY`, `NAVER_ADS_SECRET_KEY`, `NAVER_ADS_CUSTOMER_ID`를 실행 환경에 주입합니다. 키를 명령 인수나 본문에 넣지 않습니다.
2. `api` 명령은 기본적으로 미리보기입니다. 조회와 입찰 예측을 전송하려면 `--live`를 붙입니다. `--dry-run`은 실제 전송과 함께 쓸 수 없습니다.
3. 생성·수정·복사·검수 요청·보고서 생성 등은 대상 계정과 내용을 확인한 뒤 `--live --apply`로 실행합니다. 삭제는 여기에 `--confirm-delete`가 필요합니다. `delete-all`은 해당 계정의 해당 종류 보고서 전체가 대상입니다.
4. 실제 변경 후에는 같은 개체를 다시 조회해 결과를 확인합니다. 응답이 끊기면 재전송 전에 존재 여부와 현재 값을 확인합니다. HTTP 성공 코드만으로 개별 항목의 반영 여부를 판단하지 않습니다.

## 키워드와 성과 분석

다음 편의 명령은 키 없이 합성 결과를 제공합니다. 실제 조회에는 `--demo` 대신 `--live`를 씁니다. 옵션은 키워드 앞에 지정합니다. 출력은 기본 JSON이며 `--format csv --out 새파일.csv`로 한글 엑셀용 UTF-8 BOM 파일을 만듭니다.

```sh
./naver-searchad keywords related --demo 커피
./naver-searchad keywords compare --demo --format csv 커피 원두 콜드브루
./naver-searchad campaigns --demo
./naver-searchad stats --demo --id demo-1 --since 2026-12-01 --until 2026-12-02 --daily
./naver-searchad report --demo --since 2026-12-01 --until 2026-12-02 --dir reports
```

- `keywords`는 광고 키워드 선정용입니다. `--input 목록.txt`는 한 줄에 한 후보를 읽습니다. 공백 제거는 `--strip-spaces`로 선택합니다. 검색량 120과 `<10`의 합은 120~129입니다. 누락값은 0으로 채우지 않습니다. 경쟁도는 PC 검색광고 기준입니다.
- `stats`는 한국 시간으로 시작일과 종료일을 모두 포함합니다. 기간 요약이 기본입니다. 기기별 조회는 `--breakdown pcMblTp --campaign-type powerlink`처럼 지정합니다. 요약과 분류 행을 합산하면 중복됩니다.
- `report`는 날짜별로 작업 ID와 원본 TSV를 보존합니다. 실제 신규 작업은 `--live --create`로 만듭니다. 같은 폴더에서 다시 실행하면 기존 작업을 이어서 확인합니다. `creation_unconfirmed`이면 `api stat-reports list`로 생성 여부를 먼저 확인합니다. 폴더를 바꾸면 기존 작업을 식별할 수 없습니다.
- 종료 코드 0은 정상, 1은 요청 실패 또는 유효한 결과 없음, 2는 입력·환경·파일 오류, 3은 부분 성공입니다. CSV는 수식으로 해석될 수 있는 문자열 앞에 작은따옴표를 붙입니다.

## 개발과 검증

`go build -trimpath -o naver-searchad .`로 빌드합니다. 윈도우에서는 파일명 끝에 `.exe`를 붙입니다. `go test ./...`와 `go vet ./...`로 검사합니다. 실행 파일은 외부 패키지를 사용하지 않습니다.

[공식 명세 목록](https://naver.github.io/searchad-apidoc/app/config.js)과 비교하려면 Python 3.9 이상에서 `python3 generate_catalog.py --check`를 실행합니다. `python3 generate_catalog.py`는 목록을 갱신합니다. 변경된 경로와 쓰기 권한 분류를 검토한 뒤 테스트를 다시 실행합니다. 명세에 `#hidden`으로 표시된 2개 작업은 목록에서 제외했습니다.

실제 계정의 권한, 필드별 업무 규칙, 보고서 유형별 지원 기간은 서버에서 결정합니다. 미리보기는 필수 인수와 JSON의 최상위 형태를 확인합니다. 모든 속성의 유효성을 보장하지 않습니다. 실행 중 요청은 직렬 처리합니다. 다른 프로세스와 호출량을 공유하지 않으므로 같은 계정으로 여러 도구를 동시에 실행하지 마세요.
