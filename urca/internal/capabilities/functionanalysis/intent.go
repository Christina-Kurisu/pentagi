package functionanalysis

import (
	"fmt"

	"urca/internal/domain"
)

func Normalize(request domain.Object, owner string) (domain.Object, []byte, error) {
	parsed, e := domain.Decode(domain.JSON(request))
	if e != nil {
		return nil, nil, fmt.Errorf("invalid_request")
	}
	if e = Validate("artifact_inspect", parsed); e != nil {
		return nil, nil, e
	}
	if !domain.Equal(parsed["capability"], Identity()) {
		return nil, nil, fmt.Errorf("unsupported")
	}
	bounds := domain.Object{"operation_timeout_ms": 180000, "max_inline_bytes": 8192}
	for k, v := range domain.Map(parsed, "bounds") {
		bounds[k] = v
	}
	parsed["bounds"] = bounds
	committed := domain.Object{"codec": "urca-file-intent-v1", "owner_ref": owner, "profile_id": ProfileID, "capability": parsed["capability"], "context": parsed["context"], "arguments": parsed["arguments"], "bounds": bounds}
	value, e := domain.Strict(domain.JSON(committed), 16384)
	if e != nil {
		return nil, nil, e
	}
	b, e := domain.Encode(value)
	if e != nil {
		return nil, nil, e
	}
	return parsed, append([]byte("URCA-FILE-INTENT\x00v1\x00"), b...), nil
}
