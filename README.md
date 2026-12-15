# smap

`smap`은 code gen 기반으로 Go struct 간 mapping 을 지원하는 라이브러리입니다.
**일반 Go 코드의 등록 호출**로 매핑 규칙을
선언하고, Generator가 AST/Types 정보를 분석해 정적 Go 코드를 생성합니다.

```go
result, err := smap.MapE[domain.User](entUser)
```

## 핵심 원칙

- 매핑 규칙은 `init()` 안의 일반 Go 함수 호출로 선언한다.
- Generator는 `init()`을 실행하지 않고 `go/packages`, `go/ast`, `go/types`로 선언을
  정적으로 분석한다.
- 필드 매핑, resolver 호출, 타입 변환은 모두 생성 코드에서 직접 수행한다.
- 런타임에는 `Map[D]`의 Destination 타입을 찾기 위한 최소한의 reflection만 사용한다.

## 설치

```bash
go get github.com/janghanul090801/smap
go install github.com/janghanul090801/smap/cmd/smap@latest
```

> 모듈 경로를 fork했다면 `register.go`의 `smap.ImportPath`와 `go.mod`의 module 경로를
> 함께 변경한다. Generator는 `smap.ImportPath`를 import 경로로 사용한다.

## 프로젝트 초기화

`smap init`은 매핑 선언 패키지와 `go:generate` 지시문을 생성합니다.

```bash
go run github.com/janghanul090801/smap/cmd/smap init
```

기본적으로 다음 파일을 만든다.

- `smap/smap.go` — `go:generate` 지시문과 매핑 선언을 작성할 패키지
- `smap/tools.go` — `go mod tidy`가 generator 의존성을 유지하도록 고정하는 파일

```go
//go:generate go run github.com/janghanul090801/smap/cmd/smap

// Package smap contains smap mapping declarations and generated dispatchers.
package smap
```

`tools.go`는 `//go:build tools` 태그가 있어 일반 빌드에는 포함되지 않는다. 이미
존재하면 덮어쓰지 않는다.

이후 생성된 파일에 매핑 규칙을 추가하고 의존성을 정리한 뒤 코드를 생성한다.

```bash
go mod tidy
go generate ./...
```

`init` 옵션:

| 옵션 | 기본값 | 설명 |
|---|---|---|
| `-dir` | `.` | 프로젝트 기준 디렉터리 |
| `-force` | `false` | 기존 `smap/smap.go` 덮어쓰기 |

## 빠른 시작

### 1. 변환할 타입

```go
package model

import "time"

type EntUser struct {
    ID        int
    FirstName string
    LastName  string
    CreatedAt time.Time
}

type User struct {
    ID        string
    FullName  string
    CreatedAt time.Time
    Missing   string
}
```

### 2. 매핑 규칙 선언과 `go:generate`

```go
//go:generate go run github.com/janghanul090801/smap/cmd/smap

package smap

import (
    "strconv"

    "github.com/janghanul090801/smap"
    "example.com/app/model"
)

func fullName(src model.EntUser) string {
    return src.FirstName + " " + src.LastName
}

func init() {
    smap.RegisterField[model.EntUser, model.User]("FullName", fullName)
    smap.RegisterType[int, string](strconv.Itoa)
}
```

### 3. 코드 생성

```bash
go generate ./...
```

`smap/smap_gen.go`가 생성된다.

### 4. 사용

```go
import (
    "github.com/janghanul090801/smap"
    _ "example.com/app/smap" // 생성된 mapper의 init 등록
)

user, err := smap.MapE[model.User](entUser)
```

생성된 파일이 속한 패키지가 import되어야 `init()`에서 dispatcher가 등록된다.
테스트 코드나 별도 사용처에서는 `smap` 패키지를 blank import하는 것이 안전하다.

## API

```go
// 오류를 반환하는 기본 API
user, err := smap.MapE[domain.User](entUser)

// 오류 시 panic
user := smap.Map[domain.User](entUser)
user := smap.MustMap[domain.User](entUser)
```

지원하지 않는 Source 타입이면 `MapE`는 `*smap.MappingError`를 반환하고, `Map`은
panic한다. 잘못된 매핑을 조용히 zero value로 처리하지 않는다.

## 규칙 선언

### 전체 Struct Converter

Source 전체를 Destination으로 직접 변환한다. 해당 타입 쌍에서는 필드 resolver와
자동 필드 매핑보다 우선한다.

```go
func toDomainUser(src *ent.User) domain.User {
    return domain.User{
        ID:       src.ID,
        FullName: src.Name,
    }
}

func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
}
```

### Destination 필드 Resolver

Destination 필드 하나를 Source 전체로부터 계산한다. 여러 필드 조합, nullable 처리,
관계 참조에 사용한다.

```go
func resolveNickname(src *ent.User) string {
    if src.Nickname == nil {
        return ""
    }
    return *src.Nickname
}

func init() {
    smap.RegisterField[*ent.User, domain.User]("Nickname", resolveNickname)
}
```

`RegisterField[S, D, V]`의 두 번째 인자는 `func(S) V` 형태의 resolver 함수다.
함수 시그니처는 Go 컴파일러가 검증하고, 반환 타입이 Destination 필드와 맞는지는
Generator가 추가로 검증한다.

### Source 경로 (`RegisterFieldPath`)

Destination 필드 하나를 Source의 특정 경로에서 직접 읽는다. Ent Edge처럼 이미
로드된 중첩 값을 mapper 함수 없이 매핑할 때 사용한다.

```go
func init() {
    smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
    smap.RegisterFieldPath[*ent.User, domain.User]("Posts", "Edges.Posts")
    smap.RegisterFieldPath[*ent.User, domain.User]("Owner", "Edges.Author")
}
```

`RegisterFieldPath[S, D](destinationField, sourcePath string)`는 resolver와 분리된
독립 함수다. 필드 이름과 경로만 받으므로 `any`를 사용하지 않는다.

- `Edges`는 특별한 키워드가 아니라 사용자가 지정한 필드 경로의 일부다.
- 이미 로드된 값만 읽는다. DB 조회나 관계 순회 코드는 생성하지 않는다.
- nil pointer Edge는 Destination 타입의 zero value(`nil` 포함)가 된다.
- 경로의 첫 값은 pointer Source여도 된다. 예: `*ent.User`에서 `Edges.Author`.
- 중간 경로는 struct 또는 pointer to struct여야 한다. 중간 pointer는 Generator가
  `nil` 검사를 생성한다.
- 중간 pointer가 `nil`이면 `MapE`는 `*smap.NilPathError`를 반환하고,
  `Map`/`MustMap`은 panic한다. 마지막 경로 값의 nil은 기존 nil 정책을 따른다
  (예: nil Edge → Destination zero value).
- 마지막 값이 직접 대입되거나 등록된 Type Converter로 변환되면 정적 코드를 생성한다.
- 마지막 값이 struct이거나 struct를 포함한 slice/array/map/pointer이면 생성된
  `Map` dispatcher를 재귀 호출해 변환한다. 하위 타입 쌍의 dispatcher/helper도 함께
  생성되므로 별도 mapper 함수가 필요 없다.
- 경로 필드가 없거나 접근할 수 없거나 변환할 수 없으면 Generator가 오류를 낸다.
- 중첩 타입에도 경로 기반 필드가 있으면 해당 타입 쌍에도 `RegisterFieldPath`를
  선언한다.

### Type Converter

동일한 타입 조합의 변환을 여러 필드에서 재사용한다.

```go
func init() {
    smap.RegisterType[int, string](strconv.Itoa)
}
```

Type Converter는 의미가 항상 동일한 변환에만 사용한다. 특정 필드에서만 유효한
규칙은 Field Resolver를 사용한다.

### Inline 함수

Package-level 함수 대신 함수 리터럴도 사용할 수 있다. 단, 바깥 함수의 지역 변수를
캡처할 수 없다.

```go
func init() {
    smap.RegisterField[model.A, model.B]("Name", func(src model.A) string {
        return strings.ToUpper(src.Name)
    })
}
```

## 적용 우선순위

Destination 필드 하나를 결정할 때 다음 순서를 적용한다.

1. `RegisterField` Resolver 또는 `RegisterFieldPath` Source 경로 규칙
2. 필드명이 같은 Source 필드
3. 선택된 값은 직접 대입 → 등록된 Type Converter → 중첩 struct / slice / array /
   map / pointer helper 순서로 변환
4. 매핑 불가 → Destination 필드는 zero value 유지

전체 Struct Converter가 등록된 타입 쌍은 위 규칙보다 먼저 적용되며, 필드 단위
규칙은 실행하지 않는다.

- Source에만 있는 필드는 무시한다.
- Destination에만 있는 필드는 zero value로 남는다.
- Destination 필드에 Resolver나 Source 경로 규칙이 있으면 자동 매핑보다 우선한다.

## Pointer와 nil 정책

- `*S -> *D`: `nil`이면 `nil`, 아니면 값을 매핑해 새 포인터를 만든다.
- `S -> *D`: 항상 새 포인터를 만들어 값을 채운다.
- `*S -> D` (struct): `nil`이면 Destination zero value.
- `*S -> D` (non-struct): nil 정책을 추론할 수 없으므로 자동 매핑하지 않는다.
  필요한 경우 Type Converter 또는 Field Resolver를 등록한다.
- `[]S -> []D`, `map[K]V -> map[K2]V2`: `nil`이면 `nil`, 아니면 각 요소를 매핑한다.
  빈 slice/map은 빈 값으로 유지된다.
- named slice/map/array 타입도 매핑한다.

## 지원 타입

- 동일하거나 assignable한 타입
- 중첩 struct 및 포인터 기반 재귀 구조
- slice, array, map (요소/키/값 재귀 변환)
- 등록된 Type Converter
- 전체 Struct Converter
- Destination 필드 Resolver
- `RegisterFieldPath` 기반 Source 경로 매핑

지원하지 않는 조합은 Generator 단계에서 가능한 한 진단하고, 필드 단위로 변환할 수
없는 경우 해당 Destination 필드는 zero value로 남는다.

## Generator

```bash
go run github.com/janghanul090801/smap/cmd/smap
# 또는
go run github.com/janghanul090801/smap/cmd/smap generate
```

하위 명령 없이 실행하면 `generate`로 동작한다.

```bash
go run github.com/janghanul090801/smap/cmd/smap help
```

### CLI 옵션

| 옵션 | 기본값 | 설명 |
|---|---|---|
| `-dir` | `.` | 패키지 로딩 기준 디렉터리 |
| `-pattern` | `.` | 선언 패키지를 찾는 `go/packages` 패턴 |
| `-output` | `smap_gen.go` | 생성 파일 이름/경로 |
| `-scan` | `module` | Map 호출 지점 탐색 범위: `module`, `package`, `none` |

### Call-site 탐색

자동 매핑만 사용하는 타입 쌍은 등록 선언이 없으므로 `Map`/`MapE`/`MustMap` 호출
지점에서 Source/Destination 타입을 수집한다. 기본값 `-scan module`은 현재 모듈의
모든 패키지에서 호출 지점을 찾는다. 다음 경우에는 `-scan package` 또는 `none`을
사용하고 명시적 등록 선언으로 타입 쌍을 제공한다.

- 모듈 전체 스캔 비용을 줄이고 싶을 때
- 일부 패키지가 type-check되지 않아 호출 지점 탐색이 제한될 때
- 다른 모듈/저장소에서 `Map`을 호출할 때

## 진단

Generator는 다음을 오류로 처리한다.

- 존재하지 않는 Destination 필드에 Resolver 등록
- Resolver 반환 타입과 Destination 필드 타입 불일치
- 동일 타입 쌍의 전체 Struct Converter 중복
- 동일 Destination 필드 Resolver 또는 Source 경로 중복
- 동일 타입 변환 Converter 중복
- `RegisterFieldPath` 경로에 존재하지 않거나 접근할 수 없는 필드가 있음
- `RegisterFieldPath` 경로의 중간 값이 struct/pointer to struct가 아님
- `RegisterFieldPath` 경로 값을 Destination 필드로 변환할 수 없음
- 접근할 수 없는 unexported 타입/필드
- resolver/converter로 사용할 수 없는 함수 참조
- 지역 변수를 캡처한 inline 함수 리터럴
- 최상위 타입 쌍에 대해 생성 가능한 매핑이 없음

진단은 `파일:줄:열` 형식으로 출력되며, 오류가 있으면 생성 파일을 쓰지 않는다.

## 생성 파일

- `// Code generated by smap. DO NOT EDIT.` 헤더를 포함한다.
- 선언 순서와 무관하게 정렬된 결정적 출력을 만든다.
- 생성 파일은 직접 수정하지 않는다. `go generate ./...`로 다시 생성한다.

## Ent 예시

### Nullable 필드

```go
func resolveNickname(src *ent.User) string {
    if src.Nickname == nil {
        return ""
    }
    return *src.Nickname
}

func init() {
    smap.RegisterField[*ent.User, domain.User]("Nickname", resolveNickname)
}
```

### Edge

Generator는 Edge를 자동으로 순회하거나 DB 조회를 수행하지 않는다. 이미 로드된
`Edges` 값만 읽는다. `Edges`는 smap의 특별한 개념이 아니라 사용자가 지정하는
필드 경로일 뿐이므로, 다른 중첩 필드에도 같은 방식으로 사용할 수 있다.

```go
func init() {
    smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
    smap.RegisterFieldPath[*ent.User, domain.User]("Posts", "Edges.Posts")
    smap.RegisterFieldPath[*ent.User, domain.User]("Owner", "Edges.Author")
}
```

```go
type domainUser struct {
    Name    string     // ent.User.Name
    Profile Profile    // ent.User.Edges.Profile
    Posts   []Post     // ent.User.Edges.Posts
    Owner   *Author    // ent.User.Edges.Author
}
```

`Edges.Profile`이 `nil`이면 `Profile`은 zero value가 되고, `Edges.Posts`가
로드되지 않았으면 `Posts`는 `nil`이 된다. 필드마다 mapper 함수를 작성할 필요가
없고, DB 조회도 발생하지 않는다.

### Aggregate

여러 Edge와 필드를 조합하면서 invariant 검증이나 관계 로딩 확인이 필요하면 전체
Struct Converter를 사용한다. 단순 필드 단위 Edge 매핑에는 사용하지 않는다.

```go
func toDomainUser(src *ent.User) domain.User {
    // 관계 로딩 확인, 하위 객체 변환, invariant 검증
    return domain.User{}
}

func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
}
```

## 제한 사항

- `Map[D](src)`의 Destination 타입 선택에는 최소한의 reflection을 사용한다.
  필드 탐색과 변환은 모두 생성 코드가 수행한다.
- 하나의 Destination 타입에 대해 여러 선언 패키지가 dispatcher를 등록하면
  마지막 등록이 적용된다. Destination 타입별로 하나의 선언 패키지를 사용한다.
- `Map` 호출 지점의 Source 타입이 interface이거나 type parameter이면 정적 타입을
  알 수 없으므로 생성할 수 없다. 구체 타입으로 호출하거나 등록 선언을 사용한다.
- Source 경로의 마지막 값이 struct를 포함하면 생성된 `Map` dispatcher를 재귀
  호출한다. 이때 dispatcher 등록은 선언 패키지 import(보통 blank import)에
  의존하므로, 해당 패키지가 프로그램에 포함되어야 한다.
- 테스트 파일(`_test.go`)은 Generator의 패키지 로딩 대상이 아니다.
- `go build`는 Generator를 자동 실행하지 않는다. `go generate ./...`를 명시적으로
  실행한다.

## 테스트

```bash
go test ./...
```

`internal/fixture`에는 자동 매핑, resolver, type converter, 중첩 struct, slice,
array, map, 포인터, 재귀 타입, inline resolver, Ent 스타일 nullable 및 Edge 매핑
예제가 포함되어 있다.
