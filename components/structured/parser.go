package structured

import (
	"encoding/json"
	"fmt"
	"strings"

	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

func ParseOutput[T any](
	raw string,
	compiled *validator.Schema,
) (T, error) {

	var zero T

	// 1. 检查 Schema 是否存在。
	if compiled == nil {
		return zero, ErrNilSchema
	}

	// 2. 检查是否为完整、合法的 JSON。
	if !json.Valid([]byte(raw)) {
		return zero, ErrInvalidJSON
	}

	// 3. 解析为 JSON Schema 校验器支持的数据结构。
	doc, err := validator.UnmarshalJSON(
		strings.NewReader(raw),
	)
	if err != nil {
		return zero, fmt.Errorf(
			"%w: %w", ErrInvalidJSON, err,
		)
	}

	// 4. 执行 JSON Schema 校验。
	if err := compiled.Validate(doc); err != nil {
		return zero, wrapValidationError(err)
	}

	// 5. 反序列化为目标 Go 类型。
	var result T

	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return zero, fmt.Errorf(
			"%w: %w", ErrOutputDecode, err,
		)
	}

	return result, nil
}
