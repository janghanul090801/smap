# smap 구현 설계서

> 설계 방향: 매핑 규칙은 일반 Go 코드로 선언하고, Generator가 해당 선언을 AST/Types 분석으로 수집한다. Markdown은 설계 문서 형식이며 매핑 설정 파일이 아니다. 별도의 `.gomap.md`, YAML DSL, Struct Tag는 사용하지 않는다.

## 1. 목표와 설계 원칙

### 1.1 매핑 규칙 선언 방식

매핑 규칙은 별도의 설정 DSL이나 Struct Tag가 아니라 일반 Go 코드로 선언한다.

```go
func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
    smap.RegisterField[*ent.User, domain.User]("FullName", resolveFullName)
    smap.RegisterType[int, string](strconv.Itoa)
}
```

Generator는 이 선언을 실행하지 않는다. `go/packages`, `go/ast`, `go/types`를 이용해 선언을 정적으로 분석하고, 검증된 규칙을 정적 Go 코드로 생성한다.

- `.gomap.md` 같은 별도 매핑 설정 파일은 만들지 않는다.
- YAML/JSON 등 별도 Mapping DSL을 도입하지 않는다.
- Source/Destination 구조체에 `smap` Tag를 붙이지 않는다.
- `init()`을 실행해 등록 정보를 수집하지 않는다.
- 일반 Go 함수와 타입을 참조하므로 IDE 탐색과 컴파일러의 타입 검증을 활용한다.



`smap`은 Go struct 간 변환을 자동화하는 라이브러리다. 기본 사용 API는 다음과 같이 유지한다.

```go
result := smap.Map[domain.User](entUser)
```

설계 목표:

- Destination 타입을 타입 인자로 지정하고 Source 값은 함수 인자로 전달한다.
- 필드명과 호환 가능한 타입을 기준으로 기본 매핑을 자동 수행한다.
- 자동 매핑이 불가능하거나 의미가 다른 부분만 사용자 정의 규칙으로 처리한다.
- Struct Tag에 의존하지 않는다.
- 별도 Mapping Definition DSL 파일을 요구하지 않는다.
- Reflection 기반 런타임 매핑 대신 `go generate`로 정적 Go 코드를 생성한다.
- 전체 Struct 변환, Destination 필드 Resolver, 타입 변환을 서로 다른 확장 지점으로 제공한다.

> 핵심 결정: 사용자 정의 규칙은 일반 Go 코드로 선언하고, Generator가 해당 선언을 분석해 정적 매핑 코드를 생성한다. 런타임에는 등록 테이블을 조회하거나 Reflection으로 필드를 탐색하지 않는다.

---

## 2. 사용자 API

### 2.1 기본 자동 매핑

```go
type EntUser struct {
    ID        int
    FirstName string
    LastName  string
    CreatedAt time.Time
}

type User struct {
    ID        int
    FirstName string
    LastName  string
    CreatedAt time.Time
}

func Example(src EntUser) {
    dst := smap.Map[User](src)
    _ = dst
}
```

필드명과 타입이 호환되면 자동 매핑한다. Destination에 대응하는 Source 필드가 없으면 zero value를 유지한다. Source에만 존재하는 필드는 무시한다.

### 2.2 Destination 필드 Resolver

여러 Source 필드를 조합하거나 Source 전체를 참고해야 하는 경우 사용한다.

```go
func fullName(src EntUser) string {
    return src.FirstName + " " + src.LastName
}

func userAge(src EntUser) int {
    return calculateAge(src.BirthDate)
}

func init() {
    smap.RegisterField[EntUser, User]("FullName", fullName)
    smap.RegisterField[EntUser, User]("Age", userAge)
}
```

Resolver의 입력은 단일 Source 필드가 아니라 Source 전체다. 따라서 여러 필드 조합, 조건 분기, nullable 처리, 관련 데이터 참조 등을 처리할 수 있다.

권장 시그니처:

```go
func RegisterField[S, D any, V any](
    destinationField string,
    resolver func(S) V,
)
```

실제 Go 구현에서는 제네릭 함수의 타입 인자 추론과 함수 타입 검증을 고려해 API를 조정한다. `RegisterField[S, D]`처럼 두 타입 인자만 명시하고 반환 타입을 추론할 수 있는 형태가 이상적이다.

### 2.3 타입 변환기

동일한 타입 조합의 변환을 여러 매핑에서 재사용할 때 사용한다.

```go
func init() {
    smap.RegisterType[int, string](strconv.Itoa)
}
```

예를 들어 Source의 `int` 필드와 Destination의 `string` 필드가 이름까지 일치하면 등록된 변환기를 적용한다.

타입 변환기는 의미적으로 어디서 사용해도 동일한 변환에만 사용한다. 특정 필드에서만 유효한 규칙은 Field Resolver로 선언한다.

### 2.4 전체 Struct Converter

Aggregate를 구성하거나 invariant 검증처럼 자동 매핑으로 표현하기 어려운 경우 Source 전체를 Destination으로 직접 변환한다.

```go
func toDomainUser(src *ent.User) domain.User {
    return domain.User{
        ID:       src.ID,
        FullName: src.Name,
        // 필요한 invariant 검증
    }
}

func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
}
```

사용부는 동일하다.

```go
user := smap.Map[domain.User](entUser)
```

전체 Struct Converter가 등록된 타입 쌍은 해당 변환기를 우선 적용한다. 이 경우 Field Resolver나 자동 필드 매핑을 추가로 실행하지 않는다. 부분적으로 자동 매핑을 활용하고 싶다면 전체 Converter 대신 Field Resolver를 사용한다.

### 2.5 Source 경로 (RegisterFieldPath)

`RegisterField`는 `func(S) V` resolver 전용이고, Source 경로는 독립 함수 `RegisterFieldPath`로 선언한다. 경로 등록에 `any`를 사용하지 않아 두 번째 인자가 항상 문자열임을 컴파일 타임에 보장한다.

```go
func RegisterFieldPath[S, D any](
    destinationField string,
    sourcePath string,
)
```

Ent Edge처럼 이미 로드된 중첩 값을 per-field mapper 없이 매핑할 때 경로를 사용한다.

```go
func init() {
    smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
    smap.RegisterFieldPath[*ent.User, domain.User]("Posts", "Edges.Posts")
    smap.RegisterFieldPath[*ent.User, domain.User]("Owner", "Edges.Author")
}
```

- `Edges`는 smap의 특별한 키워드가 아니라 사용자가 지정한 경로의 일부다. 라이브러리는 특정 ORM에 종속되지 않는다.
- 이미 로드된 값만 읽고 DB 조회나 관계 순회를 생성하지 않는다.
- `nil`/미로드 Edge는 Destination 타입의 zero value(`nil` 포함)가 된다.
- 첫 값은 pointer Source여도 된다.
- 중간 경로는 struct 또는 pointer to struct여야 한다. 중간 pointer는 Generator가 `nil` 가드를 생성한다.
- 중간 pointer가 `nil`이면 `MapE`는 `*smap.NilPathError`를 반환하고 `Map`/`MustMap`은 panic한다. 마지막 값의 `nil`은 기존 nil 정책을 따른다.
- 마지막 값이 직접 대입 가능하거나 전체/타입 Converter가 등록되어 있으면 정적 변환 코드를 생성한다.
- 마지막 값이 struct이거나 struct를 포함한 slice/array/map/pointer이면 생성된 `Map` dispatcher를 재귀 호출해 변환한다. 예: `_smap.MustMap[domain.Profile](src.Edges.Profile)`.
- struct를 포함하지 않는 composite(예: Converter가 등록된 `[]int -> []string`)는 기존 helper로 정적 변환한다.
- 재귀 호출에 필요한 하위 타입 쌍도 Generator가 함께 계획하므로 per-edge mapper 함수를 작성하지 않는다.
- 존재하지 않는 경로, 접근 불가 필드, 변환 불가 타입은 Generator 오류다.
- 중첩 타입에도 경로 기반 필드가 있으면 해당 타입 쌍에도 `RegisterFieldPath`를 선언한다.

---

## 3. 규칙 적용 우선순위

Destination 필드 하나를 결정할 때 다음 순서를 적용한다.

1. **RegisterField Resolver / RegisterFieldPath**: 해당 Source-Destination 타입 쌍의 해당 Destination 필드에 지정된 Resolver 또는 명시적 Source 경로
2. **동일 이름 Source 필드**: 필드명이 같은 Source 필드 선택
3. **값 변환**: 선택된 값을 동일 타입 직접 대입 → Type Converter → 중첩 Struct/Slice/Array/Map/Pointer helper 순서로 변환
4. **미매핑**: Destination 필드의 zero value 유지

단, 전체 Struct Converter는 필드 단위 규칙보다 먼저 검사한다.

### Ignore 처리

별도 Ignore 선언을 기본 기능으로 두지 않는다.

- Destination에 대응하는 Source 필드가 없으면 zero value가 유지된다.
- Source에만 존재하는 필드는 자동으로 무시된다.
- Destination 필드에 Resolver가 지정되면 자동 매핑보다 Resolver가 우선한다.

특정 Destination 필드에 대해 반드시 zero value를 유지해야 하는 요구가 생기면 `IgnoreField` 선언을 추가할 수 있다. 이 규칙은 Field Resolver보다 우선하도록 정의한다. 다만 초기 버전에서는 불필요한 설정을 줄이기 위해 제외해도 된다.

---

## 4. Code Generation 구조

### 4.1 왜 Code Generation인가?

`Map[T](src)`는 Destination 타입만 타입 인자로 받는다. Go의 제네릭 함수는 타입 인자 일부만 명시하고 나머지를 반환 타입 등에서 추론하는 형태를 지원하지 않으므로, Source 타입을 별도 타입 인자로 요구하지 않는 현재 API에서는 런타임에 Source 타입을 식별하는 진입점이 필요하다.

다음과 같은 공개 함수 형태를 사용할 수 있다.

```go
func Map[D any](src any) D
```

이 함수는 내부적으로 생성된 정적 디스패처에 Source/Destination 타입 쌍을 전달한다. 구현은 `reflect.Type`을 이용한 필드 탐색이 아니라, 생성기가 만든 타입별 분기 코드를 사용한다.

예시 생성 코드:

```go
func generatedMap[D any](src any) D {
    switch s := src.(type) {
    case EntUser:
        switch any((*D)(nil)).(type) {
        // 실제 생성 코드는 아래 설명처럼 Destination 타입별 함수를 호출한다.
        }
        _ = s
    }

    panic("smap: unsupported source/destination mapping")
}
```

위 코드는 개념 예시다. 실제 구현에서는 Go에서 타입 매개변수의 런타임 타입을 직접 switch case로 열거하기 어려운 점을 고려해, 생성기가 Destination 타입별 진입 함수 또는 타입 키 기반 디스패처를 만든다.

예를 들어 공개 API를 다음처럼 구성할 수 있다.

```go
func Map[D any](src any) D {
    return generatedMap[D](src)
}
```

Generator는 각 Destination 타입에 대해 다음과 같은 함수를 생성한다.

```go
func generatedMapToUser(src any) User {
    switch s := src.(type) {
    case EntUser:
        return mapEntUserToUser(s)
    default:
        panic("smap: unsupported mapping to User")
    }
}
```

그리고 `Map[D]`에서 Destination 타입을 판별하는 코드를 생성한다. 이 타입 판별은 Reflection 없이 구현하기 어렵기 때문에, 다음 중 하나를 선택한다.

- **권장 초기 구현:** `Map[D]` 내부에서 Destination 타입 키를 얻기 위해 `reflect.TypeOf((*D)(nil)).Elem()`을 사용하되, 실제 필드 매핑은 전부 생성 코드로 수행한다.
- **Reflection 완전 제거:** `Map` 호출부를 생성된 구체 함수로 바꾸거나, Source와 Destination 타입을 모두 추론하는 API로 변경한다. 단, 이는 원하는 `Map[UserDTO](user)` API와 충돌할 수 있다.

따라서 현실적인 초기 목표는 **매핑 실행 과정에서 필드 Reflection을 제거하고, 타입 쌍 디스패치에만 최소한의 Reflection을 허용하는 것**이다. 완전한 Reflection 제거가 필수라면 API 제약을 다시 검토해야 한다.

### 4.2 패키지 구성 예시

```text
smap/
├── map.go                  # Map[D](src), 오류 타입
├── register.go             # 사용자 정의 규칙 선언 API
├── registry.go             # Generator 입력을 위한 선언 수집 구조
├── generator/
│   ├── command.go          # go generate 진입점
│   ├── packages.go         # go/packages 로드
│   ├── discover.go         # 등록 선언 탐색
│   ├── analyze.go          # 필드/타입 분석
│   ├── resolve.go          # 규칙 우선순위 적용
│   └── emit.go             # Go 코드 출력
└── internal/
    └── runtime/            # 최소 런타임 디스패치
```

사용자 프로젝트:

```text
internal/
└── mapping/
    ├── mapping.go          # 사용자 정의 규칙 선언 및 go:generate
    └── smap_gen.go         # 자동 생성 파일
```

사용자는 별도의 Mapping DSL 파일을 만들지 않는다. 일반 Go 파일에 규칙을 선언하고 생성 파일만 자동으로 관리한다. 기존 코드 파일에 선언을 둘 수 있으므로 `mapping.go`조차 필수는 아니다.

---

## 5. 생성 설정 및 실행

Generator 실행 설정은 Go 프로젝트의 `go:generate` 지시문과 CLI 인자로 관리한다. 매핑 규칙 자체는 Go 등록 호출에서 수집한다.

예시:

```go
//go:generate go run github.com/janghanul090801/smap/cmd/smap

package mapping

func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
    smap.RegisterField[*ent.User, domain.User]("FullName", resolveFullName)
    smap.RegisterType[int, string](strconv.Itoa)
}
```

`go generate ./...`는 사용자가 명시적으로 실행해야 한다. `go build`가 자동으로 `go generate`를 실행하지는 않는다.

초기 버전의 CLI는 현재 패키지 또는 지정된 패키지를 대상으로 선언을 수집하고 생성 파일을 출력한다. 출력 경로, 파일명, 패키지 탐색 범위 등 실행 옵션은 CLI 인자로 제공할 수 있다. 이 옵션은 매핑 규칙과 분리한다.

---

## 6. Generator 입력 규칙

Generator는 Go AST와 `go/packages`를 사용해 등록 호출을 탐색한다. 매핑 선언은 Markdown이 아니라 Go 소스에 둔다. 예를 들어 `mapping.go`에 `init()`과 `smap.Register...` 호출을 작성하고, 같은 패키지에서 `go generate`를 실행한다.

```go
//go:generate go run github.com/janghanul090801/smap/cmd/smap

func init() {
    smap.Register[*ent.User, domain.User](toDomainUser)
    smap.RegisterField[*ent.User, domain.User]("FullName", fullName)
    smap.RegisterType[int, string](strconv.Itoa)
}
```

Generator가 수집할 정보:

- Source 타입
- Destination 타입
- 전체 Struct Converter 함수
- Destination 필드 이름과 Resolver 함수
- 타입 Converter의 Source/Destination 타입
- 선언된 패키지 및 함수의 import 경로

중요: `init()`을 실제 실행해서 등록 정보를 수집하지 않는다. AST/Types 정보를 분석해 등록 호출을 정적으로 읽는다. 따라서 Generator 실행 시 사용자 프로그램의 초기화 코드가 실행되지 않는다.

추가 구현 원칙:

- 등록 호출의 타입 인자와 함수 인자를 `go/types` 정보로 해석한다.
- 함수 값이 직접 식별 가능한 함수 참조인지 검증한다. 초기 버전에서는 복잡한 동적 함수 값이나 런타임에 조립되는 등록 인자는 지원하지 않는다.
- 선언 순서에 의존하지 않도록 수집한 규칙을 정규화한 뒤 분석한다.
- 동일한 입력에 대해서는 항상 동일한 파일을 생성하도록 출력 순서를 결정적으로 정렬한다.
- 생성 파일에는 `Code generated ... DO NOT EDIT.` 헤더를 포함한다.
- 등록 선언을 찾을 수 없거나 타입을 해석할 수 없으면 파일/라인/호출 위치를 포함한 진단을 출력한다.


### 선언 위치

규칙 선언은 Source나 Destination struct의 tag가 아니라 일반 Go 함수 호출로 작성한다. 선언은 해당 프로젝트의 어느 Go 파일에 있어도 되지만, Generator가 실행되는 패키지 범위에서 탐색 가능해야 한다.

---

## 7. 생성 코드 예시

입력 타입:

```go
type EntUser struct {
    ID        int
    FirstName string
    LastName  string
}

type User struct {
    ID       string
    FullName string
}
```

규칙:

```go
func fullName(src EntUser) string {
    return src.FirstName + " " + src.LastName
}

func init() {
    smap.RegisterField[EntUser, User]("ID", func(src EntUser) string {
        return strconv.Itoa(src.ID)
    })
    smap.RegisterField[EntUser, User]("FullName", fullName)
}
```

생성 코드:

```go
func mapEntUserToUser(src EntUser) User {
    return User{
        ID:       strconv.Itoa(src.ID),
        FullName: fullName(src),
    }
}
```

여기서 생성기는 필드별 Resolver를 직접 호출한다. 런타임에 문자열 `"ID"`를 조회하거나 함수 맵을 검색하지 않는다.

---

## 8. Ent → Domain에서 고려할 사항

Ent 모델은 일반적인 단순 DTO보다 변환 조건이 복잡하다.

### 7.1 Nullable 필드

Ent의 nullable 필드와 Domain의 값 타입 사이 변환은 자동으로 추측하지 않는다.

```go
func resolveNickname(src *ent.User) string {
    if src.Nickname == nil {
        return ""
    }
    return *src.Nickname
}
```

프로젝트가 사용하는 Ent 버전과 필드 생성 설정에 따라 실제 필드 타입은 달라질 수 있으므로 Resolver는 실제 생성 타입에 맞춰 작성한다.

### 7.2 Edge 및 관계

Edge가 로드되지 않은 상태와 로드됐지만 데이터가 없는 상태를 구분해야 한다. Generator가 Edge를 무조건 순회하거나 자동 조회해서는 안 된다.

필드 단위 Edge 매핑은 mapper 함수 대신 `RegisterFieldPath`로 처리한다. `Edges`는 라이브러리에 내장된 개념이 아니라 사용자가 지정하는 경로일 뿐이다.

```go
func init() {
    smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
    smap.RegisterFieldPath[*ent.User, domain.User]("Posts", "Edges.Posts")
    smap.RegisterFieldPath[*ent.User, domain.User]("Owner", "Edges.Author")
}
```

```go
type domainUser struct {
    Name    string
    Profile Profile // ent.User.Edges.Profile
    Posts   []Post  // ent.User.Edges.Posts
    Owner   *Author // ent.User.Edges.Author
}
```

- 이미 로드된 `src.Edges.<Field>`만 읽는다. Mapper가 DB 쿼리를 암묵적으로 실행하지 않는다.
- `nil` pointer Edge는 Destination zero value가 되고, `nil` slice Edge는 `nil`로 유지된다. 로드됐지만 빈 slice인 경우 빈 slice로 유지된다.
- Edge를 실제로 로드하는 책임은 호출부(Ent query)에 있다.
- 경로 값이 struct 또는 struct를 포함한 composite이면 Generator는 해당 타입 쌍의 `Map` dispatcher를 재귀 호출하는 코드를 생성한다. 직접 대입/Converter 변환은 정적으로 처리한다.
- 재귀 변환에 필요한 하위 타입 쌍은 Generator가 자동으로 추가하므로 per-edge mapper 함수를 작성하지 않는다.
- 중첩 타입에 경로 기반 필드가 있으면 해당 타입 쌍에도 경로 규칙을 선언한다.
- Aggregate 구성이나 로딩 여부 검증이 필요하면 7.3의 전체 Struct Converter를 사용한다.

### 7.3 Aggregate 변환

여러 Edge와 필드를 조합해 Aggregate를 만드는 경우에는 전체 Struct Converter를 사용한다.

```go
func toDomainUser(src *ent.User) domain.User {
    // 필요한 관계가 이미 로드됐는지 확인
    // 각 하위 객체 변환
    // Domain invariant 검증
    return domain.User{}
}
```

복잡한 도메인 규칙을 Mapper가 추측하게 하지 않는다. 사용자가 작성한 명시적 함수에 위임한다.

---

## 9. 오류 처리와 안전성

초기 버전부터 다음 상황을 Generator 오류로 처리한다.

- 존재하지 않는 Destination 필드에 Resolver 등록
- Resolver 반환 타입과 Destination 필드 타입이 호환되지 않음
- 동일한 타입 쌍에 전체 Struct Converter가 중복 등록됨
- 동일한 Destination 필드에 Resolver가 중복 등록됨
- Type Converter가 중복 등록되어 선택이 모호함
- `RegisterFieldPath` 경로에 존재하지 않거나 접근할 수 없는 필드가 있음
- `RegisterFieldPath` 경로의 중간 값이 struct/pointer to struct가 아님
- `RegisterFieldPath` 경로 값을 Destination 필드로 변환할 수 없음
- 지원하지 않는 포인터/값 타입 조합
- 재귀 타입 처리 중 생성할 수 없는 순환 구조 발견

런타임 API는 잘못된 매핑을 조용히 zero value로 처리하지 않는다. 지원하지 않는 타입 쌍이면 명확한 오류를 반환하는 API를 우선 고려한다.

예시:

```go
result, err := smap.Map[domain.User](entUser)
if err != nil {
    return err
}
```

`Map[D](src) D`라는 간결한 API를 반드시 유지하려면 오류를 panic으로 표현할 수 있지만, 라이브러리 사용자에게는 `Map[D](src) (D, error)`가 더 안전하다. 두 API를 모두 제공하는 것도 가능하다.

```go
user, err := smap.MapE[domain.User](entUser)
user := smap.MustMap[domain.User](entUser)
```

---

## 10. 구현 단계

### Phase 1 — 기본 매핑

- [ ] `MapE[D](src) (D, error)` API 구현
- [ ] Generator 실행 명령 구현
- [ ] 동일 필드명 및 동일/할당 가능 타입 매핑
- [ ] Source에만 존재하는 필드 무시
- [ ] Destination에 대응 필드가 없을 때 zero value 유지
- [ ] 생성 파일 포맷 및 결정적 출력 보장

### Phase 2 — 사용자 정의 규칙

- [ ] `Register[S, D](converter)` 구현
- [ ] `RegisterField[S, D, V](name, resolver)` 구현
- [ ] `RegisterFieldPath[S, D](name, path)` 구현
- [ ] `RegisterType[A, B](converter)` 구현
- [ ] AST 기반 등록 선언 탐색
- [ ] 중복 및 타입 불일치 진단
- [ ] Resolver 및 Source 경로 우선순위 적용

### Phase 3 — 복합 타입

- [ ] 중첩 Struct 재귀 매핑
- [ ] 포인터 ↔ 값 타입 정책
- [ ] Slice 및 Array 매핑
- [ ] Map 매핑
- [ ] nil 처리 정책
- [ ] 재귀 타입 및 순환 참조 대응

### Phase 4 — Ent 통합 검증

- [ ] Ent nullable 필드 Resolver 예제
- [ ] Ent Edge 필드 단위 매핑 예제 (`RegisterFieldPath`)
- [ ] 로드되지 않은 Edge 처리 가이드
- [ ] Edge가 없는 복잡한 Aggregate 전체 Converter 예제
- [ ] 실제 Ent 생성 코드로 통합 테스트

---

## 11. 테스트 전략

최소한 다음 케이스를 테스트한다.

| 케이스 | 기대 결과 |
|---|---|
| 동일 이름, 동일 타입 | 자동 복사 |
| Destination에만 필드 존재 | zero value |
| Source에만 필드 존재 | 무시 |
| Field Resolver 존재 | Resolver 우선 |
| 여러 Source 필드 조합 | Resolver 결과 사용 |
| Type Converter 존재 | 등록 Converter 사용 |
| 전체 Struct Converter 존재 | 전체 Converter 사용 |
| 잘못된 Resolver 반환 타입 | Generator 오류 |
| 중복 Resolver | Generator 오류 |
| nil 포인터 | 명시된 nil 정책 적용 |
| 중첩 Struct | 생성된 하위 매핑 호출 |
| Ent Edge 미로드 | 암묵적 DB 조회 없이 zero value/nil 유지 |
| `RegisterFieldPath` Source 경로 | 지정 경로 값을 직접 읽어 매핑 |
| Source 경로 값이 struct | 생성된 `Map` dispatcher 재귀 호출 |
| Source 경로 값이 직접 대입/Converter 가능 | 재귀 호출 없이 정적 변환 |
| Source 경로 중간 pointer가 nil | `MapE`는 `*NilPathError`, `Map`은 panic |
| 중첩 Edge 타입 | 하위 타입 쌍에도 경로 규칙 선언 |

Generator 테스트는 생성 결과 문자열만 비교하기보다, 생성된 코드를 별도 임시 패키지에서 실제로 컴파일하고 실행하는 테스트를 포함한다.

---

## 12. 최종 권장 API

```go
// 자동 매핑
user, err := smap.MapE[domain.User](entUser)

// 전체 변환
smap.Register[*ent.User, domain.User](toDomainUser)

// Destination 필드 단위 변환
smap.RegisterField[*ent.User, domain.User]("FullName", resolveFullName)

// 이미 로드된 Edge/중첩 필드를 Source 경로로 매핑
smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
smap.RegisterFieldPath[*ent.User, domain.User]("Posts", "Edges.Posts")
smap.RegisterFieldPath[*ent.User, domain.User]("Owner", "Edges.Author")

// 공통 타입 변환
smap.RegisterType[int, string](strconv.Itoa)
```

### 최종 설계 요약

- 일반적인 필드는 자동 매핑한다.
- 여러 Source 필드를 조합해야 하면 Destination Field Resolver를 사용한다.
- Ent Edge는 필드 단위 매핑이면 `RegisterFieldPath`로 선언하고 per-edge mapper 함수를 만들지 않는다. `Edges`는 smap에 내장된 개념이 아니라 사용자 경로다.
- 여러 매핑에서 공통으로 사용하는 단순 타입 변환은 Type Converter를 사용한다.
- Edge 로딩 검증이나 Aggregate 구성처럼 변환 자체가 복잡하면 전체 Struct Converter를 사용한다.
- 규칙은 일반 Go 코드로 선언하고 Generator가 정적 코드로 변환한다.
- 런타임에는 필드 Reflection과 등록 맵 조회를 하지 않는다. 단, `Map[D](src)` 형태의 타입 쌍 디스패치에 필요한 최소 Reflection은 초기 구현에서 허용할 수 있다.

**중요한 구현 판단:** `Map[Destination](source)` API와 완전한 런타임 Reflection 제거는 함께 달성하기 까다롭다. 우선 필드 매핑을 전부 정적 코드로 생성하고, Destination 타입 선택에만 최소 Reflection을 허용하는 방식으로 시작하는 것이 현실적이다.
