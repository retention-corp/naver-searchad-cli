# 네이버 검색광고 CLI

키워드별 **PC·모바일 월간 검색량**을 비교하고 캠페인의 일별 노출·클릭·광고비를 CSV로 저장할 수 있습니다. 네이버 검색광고 API를 터미널에서 쓰는 비공식 도구입니다. 기본 출력은 JSON입니다.

**[맥 공용 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-macos.zip) · [윈도우 x64 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-windows-x64.zip) · [윈도우 ARM64 ZIP](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/naver-searchad-windows-arm64.zip)**

다운로드에 GitHub 로그인, AI 앱의 GitHub 연결, Git·Go 설치가 필요 없습니다. **오프라인 데모**는 API 키 없이 예시 데이터를 보여 줍니다. [실제 검색량 조회](#실제-계정-연결)에는 네이버 검색광고 API 권한과 인증 정보가 필요합니다.

[검색량 CSV와 성과 예시](#키워드와-성과-분석) · [API 요청 미리보기](#요청-미리보기) · [소스 빌드](#소스에서-빌드하기) · [검증 범위](#지원-범위)

## 로그인 없이 바로 실행하기

[개발판 v0.1.0-dev](https://github.com/retention-corp/naver-searchad-cli/releases/tag/v0.1.0-dev)는 맥에서 애플 공증을 받지 않았고 윈도우에서 배포자 서명이 없습니다. 실행이 차단되면 보안 설정을 유지하고 관리자에게 문의하세요.

<details>
<summary>다운로드한 ZIP의 SHA-256 확인하기</summary>

ZIP을 받은 폴더에서 아래 명령을 실행하세요. 결과를 [SHA256SUMS.txt](https://github.com/retention-corp/naver-searchad-cli/releases/download/v0.1.0-dev/SHA256SUMS.txt)의 같은 파일명 옆 값과 대조하세요. 값이 다르면 실행하지 마세요.

맥 터미널

```sh
shasum -a 256 naver-searchad-macos.zip
```

윈도우 파워셸에서 ARM64 파일을 받았다면 파일명의 `x64`를 `arm64`로 바꾸세요.

```powershell
Get-FileHash .\naver-searchad-windows-x64.zip -Algorithm SHA256
```

</details>

1. 맥은 애플 실리콘과 인텔 모두 맥 공용 ZIP을 받으세요. 윈도우는 인텔·AMD PC라면 x64, ARM 기반 PC라면 ARM64를 선택하세요.
2. ZIP을 풀고 `시작하기.txt`와 실행 파일이 있는 폴더에서 맥 터미널 또는 윈도우 파워셸(PowerShell)을 여세요.
3. 아래에서 운영체제에 맞는 명령 한 줄을 실행하세요.

**맥 터미널**

```sh
./naver-searchad keywords compare --demo 커피 원두 콜드브루
```

**윈도우 파워셸**

```powershell
.\naver-searchad.exe keywords compare --demo 커피 원두 콜드브루
```

결과에 `"mode": "demo"`와 `"status": "ok"`가 보이면 성공입니다. 키워드를 바꿔도 `--demo`의 수치는 예시입니다.

데모에서 커피의 월간 검색량은 PC 120회, 모바일 10회 미만입니다. 모바일 검색량은 0회부터 9회까지 가능하므로 합계는 **최소 120회, 최대 129회**입니다.

<details>
<summary>커피의 JSON 결과 보기</summary>

`rows`의 첫 항목입니다. `totalMin`과 `totalMax`는 합계의 최솟값과 최댓값입니다.

```json
{
  "compIdx": "중간",
  "input": "커피",
  "monthlyMobileQcCnt": "< 10",
  "monthlyPcQcCnt": 120,
  "query": "커피",
  "relKeyword": "커피",
  "totalMax": 129,
  "totalMin": 120
}
```

</details>

<details>
<summary>AI 앱에서 데모 실행하기</summary>

로컬 터미널을 쓸 수 있는 AI 앱에서 압축을 푼 폴더를 열고 아래 문장을 붙여 넣으세요.

```text
이 폴더에서 운영체제에 맞는 naver-searchad 실행 파일로 keywords compare --demo 커피 원두 콜드브루만 실행해 줘.
GitHub 연결이나 계정 접근 없이 데모 결과를 PC, 모바일, 합계 범위로 정리해 줘. 예시 데이터라고 표시해 줘.
```

</details>

아래 예제를 윈도우에서 실행할 때는 `./naver-searchad`를 `.\naver-searchad.exe`로 바꾸세요.

## 키워드와 성과 분석

### 검색량을 엑셀용 CSV로 저장하기

```sh
./naver-searchad keywords compare --demo --format csv --out 검색량.csv 커피 원두 콜드브루
```

실행 파일이 있는 폴더의 `검색량.csv`를 엑셀에서 열면 키워드 3개의 예시가 보입니다. 기존 파일은 덮어쓰지 않으므로 다시 실행할 때는 새 파일명을 지정하세요. `--out`을 빼면 화면에 출력합니다.

- 옵션은 키워드 앞에 씁니다. 후보가 많으면 키워드 대신 `--input 목록.txt`로 한 줄에 한 후보씩 읽습니다. 공백을 제거하려면 `--strip-spaces`를 추가합니다.
- `keywords compare`는 입력한 후보만 비교합니다. 누락값은 0으로 채우지 않습니다. `compIdx`는 PC 검색광고 경쟁도입니다.
- `keywords related`는 연관 키워드도 보여 줍니다. 아래 데모에서는 `커피`와 `커피추천`이 나옵니다.

```sh
./naver-searchad keywords related --demo 커피
```

### 캠페인별 일일 성과 확인하기

```sh
./naver-searchad campaigns --demo
./naver-searchad stats --demo --id demo-1 --since 2026-12-01 --until 2026-12-02 --daily
```

첫 명령에서 `원두 정기배송` 캠페인의 `nccCampaignId`가 `demo-1`입니다. 두 번째 명령은 두 날짜에 각각 노출(`impCnt`) 100회, 클릭(`clkCnt`) 5회, 광고비(`salesAmt`) 1,100원을 예시로 보여 줍니다.

- 날짜는 한국 시간으로 양 끝을 포함합니다. `--daily`를 빼면 기간 합계를 보여 줍니다.
- 기기별로 보려면 `--daily` 대신 `--breakdown pcMblTp --campaign-type powerlink`를 사용하세요. 요약과 분류 행을 합산하면 중복됩니다.

### 대량 보고서 저장하기

```sh
./naver-searchad report --demo --since 2026-12-01 --until 2026-12-02 --dir reports
```

데모도 `reports` 폴더에 날짜별 작업 ID(`.job`)와 원본 TSV를 저장합니다. 종료일은 한국 시간으로 어제까지 지정할 수 있습니다. 같은 폴더에서 다시 실행하면 기존 작업을 이어서 확인합니다.

## 실제 계정 연결

**`--live`는 네이버에 요청을 보냅니다.** 키와 고객 ID를 채팅, 이슈, 명령 인수, 요청 본문에 붙여 넣지 마세요.

### 네이버에서 세 값 찾기

1. [네이버애즈](https://ads.naver.com/)에 로그인하세요.
2. 조회할 광고 계정을 선택하세요.
3. **검색광고 > 도구 > SA API 사용 관리**를 여세요.
4. 처음 이용한다면 계정 책임자가 [API 이용약관에 동의하고 서비스를 신청](https://ads.naver.com/help/faq/1670)해야 합니다. 이미 키가 보이면 그대로 사용하세요.

[같은 화면](https://ads.naver.com/help/faq/1669)에서 아래 세 값을 확인하세요. 두 키는 각 행의 **복사** 버튼을 사용하세요.

- `NAVER_ADS_API_KEY`에는 **검색광고 Key** 표의 **엑세스라이선스** 값을 넣습니다.
- `NAVER_ADS_SECRET_KEY`에는 같은 표의 **비밀키** 값을 넣습니다.
- `NAVER_ADS_CUSTOMER_ID`에는 표 위 **현재 접근 중인 광고계정**의 `CUSTOMER_ID =` 뒤에 있는 숫자만 넣습니다.

### 현재 터미널에 세 값 입력하기

별도 프로그램은 필요 없습니다. 실행 파일이 있는 폴더에서 운영체제에 맞는 코드 블록 전체를 복사해 실행하세요. 입력을 요청할 때마다 해당 값만 붙여 넣고 Enter를 누르세요. 키는 화면에 보이지 않거나 별표로 표시됩니다.

**맥 터미널 기본 셸(zsh)**

```zsh
{
  read -rs 'NAVER_ADS_API_KEY?엑세스라이선스 입력: '
  print
  read -rs 'NAVER_ADS_SECRET_KEY?비밀키 입력: '
  print
  read -r 'NAVER_ADS_CUSTOMER_ID?고객 ID 숫자 입력: '
  export NAVER_ADS_API_KEY NAVER_ADS_SECRET_KEY NAVER_ADS_CUSTOMER_ID
}
```

**윈도우 파워셸**

```powershell
& {
  $env:NAVER_ADS_API_KEY = [System.Net.NetworkCredential]::new('', (Read-Host '엑세스라이선스 입력' -AsSecureString)).Password
  $env:NAVER_ADS_SECRET_KEY = [System.Net.NetworkCredential]::new('', (Read-Host '비밀키 입력' -AsSecureString)).Password
  $env:NAVER_ADS_CUSTOMER_ID = Read-Host '고객 ID 숫자 입력'
}
```

이렇게 입력한 값은 현재 터미널과 여기서 실행한 프로그램에만 전달됩니다. 작업이 끝나면 터미널을 닫으세요. 새 창에서는 다시 입력해야 합니다.

### 실제 검색량 확인하기

세 값을 입력한 창에서 첫 데모의 `--demo`를 `--live`로 바꿔 실행하세요. 두 옵션을 함께 쓸 수 없습니다.

**맥 터미널**

```sh
./naver-searchad keywords compare --live 커피 원두 콜드브루
```

**윈도우 파워셸**

```powershell
.\naver-searchad.exe keywords compare --live 커피 원두 콜드브루
```

JSON에서 `"mode": "live"`와 `"status": "ok"`를 확인하세요. 일부만 성공하면 각 행의 `error`를 확인하세요.

- 캠페인 성과는 `campaigns --live`에서 확인한 `nccCampaignId`를 `stats --live --id` 뒤에 넣으세요. 데모의 `demo-1`과 날짜를 실제 조회 대상에 맞게 바꾸세요.
- `report --live`는 저장된 작업을 확인합니다. 서버에 새 작업을 만들 때만 `--create`를 추가하세요. `creation_unconfirmed`가 나오면 같은 폴더를 유지하고 `api stat-reports list --live`로 생성 여부부터 확인하세요.

## 명령 찾기

인증 정보 없이 [네이버 검색광고 API](https://naver.github.io/searchad-apidoc/)의 작업과 요청 형식을 확인할 수 있습니다.

```sh
./naver-searchad api groups
./naver-searchad api list campaigns
./naver-searchad api campaigns update --help
./naver-searchad api campaigns update --schema
```

`api list --json`은 전체 작업의 경로와 옵션을 반환합니다. `--schema`는 해당 작업의 본문 속성, 자료형, 열거값과 참고할 객체 정의를 보여 줍니다. 옵션 이름은 대소문자를 구분합니다.

## 요청 미리보기

`api` 명령은 기본적으로 요청만 미리 보여 줍니다. 첫 명령은 `"mode": "preview"`와 `"path": "/ncc/campaigns"`를 보여 줍니다. 본문은 입력한 대로 표시하므로 고객 정보가 담긴 미리보기는 공유하지 마세요.

```sh
./naver-searchad api campaigns list
```

<details>
<summary>광고그룹 조회, 입찰가 변경, 소재 삭제 등 미리보기 예시</summary>

```sh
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

</details>

### 실제 API 요청을 보낼 때

1. 조회와 입찰 예측을 전송하려면 `--live`를 붙입니다. `--dry-run`은 실제 전송과 함께 쓸 수 없습니다.
2. 생성·수정·복사·검수 요청·보고서 생성 등은 대상 계정과 내용을 확인한 뒤 `--live --apply`로 실행합니다. 삭제는 여기에 `--confirm-delete`가 필요합니다. `delete-all`은 해당 계정의 해당 종류 보고서 전체가 대상입니다.
3. 실제 변경 후에는 같은 개체를 다시 조회해 결과를 확인합니다. 응답이 끊기면 재전송 전에 존재 여부와 현재 값을 확인합니다. HTTP 성공 코드만으로 개별 항목의 반영 여부를 판단하지 않습니다.

## 지원 범위

개발판 `v0.1.0-dev`의 [API 목록](catalog.json)은 광고 운영, 입찰 예측, 전환 분석, 비즈머니, 보고서 등 33개 그룹의 공개 작업 125개를 담고 있습니다. 같은 경로도 조회 조건이나 메서드가 다르면 별도 작업으로 셉니다.

- [API 테스트](api_test.go)의 `TestAllPublicOperations`는 125개 작업의 요청 생성과 모의 전송을 검사합니다. [기존 검증 기록](https://github.com/retention-corp/naver-searchad-cli/blob/a680f7158aafb64454636ef3a973590f4f58d769/README.md#지원-범위)에 따르면 실제 계정에서는 키워드 조회를 확인했습니다.
- [CLI 테스트](cli_test.go)는 검색량 범위, CSV 출력, 보고서 이어받기 등을 검사합니다. [데모 데이터](demo.go)에서 예시 수치의 출처를 확인할 수 있습니다.
- [배포 기록](https://github.com/retention-corp/naver-searchad-cli/releases/tag/v0.1.0-dev)에 따르면 애플 실리콘 맥에서 데모를 실행했습니다. 인텔 맥과 윈도우는 빌드와 파일 형식까지 확인했습니다.
- `keywords`, `campaigns`, `stats`, `report`의 CSV는 한글 엑셀용 UTF-8 BOM 형식입니다. 수식으로 해석될 수 있는 문자열 앞에 작은따옴표를 붙입니다.
- 종료 코드 0은 정상, 1은 요청 실패 또는 유효한 결과 없음, 2는 입력·환경·파일 오류, 3은 부분 성공입니다.

## 소스에서 빌드하기

Git과 Go 1.22 이상이 필요합니다. 실행 파일에 API 명세가 포함되며 데모에는 인증 정보가 필요 없습니다.

```sh
git clone https://github.com/retention-corp/naver-searchad-cli.git
cd naver-searchad-cli
go build -trimpath -o naver-searchad .
./naver-searchad keywords compare --demo 커피 원두 콜드브루
```

윈도우 파워셸에서는 위의 첫 두 줄을 실행한 뒤 아래 명령으로 빌드합니다.

```powershell
go build -trimpath -o naver-searchad.exe .
.\naver-searchad.exe keywords compare --demo 커피 원두 콜드브루
```

## 개발과 검증

실행 파일은 Go 표준 라이브러리만 사용합니다. 아래 검사는 광고 계정 없이 실행할 수 있습니다.

```sh
go test ./...
go vet ./...
```

[공식 명세 목록](https://naver.github.io/searchad-apidoc/app/config.js)과 비교하려면 Python 3.9 이상에서 `python3 generate_catalog.py --check`를 실행합니다. `python3 generate_catalog.py`는 목록을 갱신합니다. 변경된 경로와 쓰기 권한 분류를 검토한 뒤 테스트를 다시 실행합니다. 명세에 `#hidden`으로 표시된 2개 작업은 목록에서 제외했습니다.

실제 계정의 권한, 필드별 업무 규칙, 보고서 유형별 지원 기간은 서버에서 결정합니다. 미리보기는 필수 인수와 JSON의 최상위 형태를 확인합니다. 모든 속성의 유효성을 보장하지 않습니다. 실행 중 요청은 직렬 처리합니다. 다른 프로세스와 호출량을 공유하지 않으므로 같은 계정으로 여러 도구를 동시에 실행하지 마세요.
