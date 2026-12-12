package fileanalysis

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"

	"github.com/google/jsonschema-go/jsonschema"
	"urca/internal/domain"
)

//go:embed profile.json
var profileBytes []byte

//go:embed rea-tools.json
var reaToolsBytes []byte

var labelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var artifactPathPattern = regexp.MustCompile(`^[A-Za-z]:\\[^\x00-\x1f]+$`)
var serverPathPattern = regexp.MustCompile(`^[A-Za-z]:\\`)

type toolContract struct {
	raw      []byte
	resolved *jsonschema.Resolved
}

// Definitions stay private because callers may mutate schemas returned for advertisement.
var contracts = loadContracts()
var inspectionSchemaDigest = domain.Digest(contracts["artifact_inspect"].raw)

func loadContracts() map[string]toolContract {
	result := make(map[string]toolContract)
	for alias, value := range domain.Map(document(profileBytes), "tool_schemas") {
		raw := domain.JSON(value)
		var schema jsonschema.Schema
		if e := json.Unmarshal(raw, &schema); e != nil {
			panic("invalid_embedded_contract")
		}
		resolved, e := schema.Resolve(nil)
		if e != nil {
			panic("invalid_embedded_contract")
		}
		result[alias] = toolContract{raw: raw, resolved: resolved}
	}
	return result
}

func document(raw []byte) domain.Object {
	var out domain.Object
	if json.Unmarshal(raw, &out) != nil {
		panic("invalid_embedded_contract")
	}
	return out
}

func Schema(alias string) domain.Object {
	return document(contracts[alias].raw)
}

func Identity() domain.Object {
	return domain.Object{"capability_id": "urca.artifact.inspect", "alias": "artifact_inspect", "contract_version": "1.0.0", "schema_sha256": inspectionSchemaDigest}
}

func validate(alias string, value domain.Object) error {
	var numbers any
	if e := json.Unmarshal(domain.JSON(value), &numbers); e != nil {
		return fmt.Errorf("invalid_request")
	}
	if contracts[alias].resolved.Validate(numbers) != nil {
		return fmt.Errorf("invalid_request")
	}
	return nil
}

func ParseConfig(raw []byte) (Config, error) {
	var c Config
	if _, e := domain.Strict(raw, 16384); e != nil {
		return c, fmt.Errorf("configuration_invalid")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil {
		return c, fmt.Errorf("configuration_invalid")
	}
	if e := c.Validate(); e != nil {
		return c, e
	}
	return c, nil
}

func (c Config) Validate() error {
	for _, ref := range []string{c.Owner, c.Context.Project, c.Context.Artifact, c.Context.Environment, c.Context.Binding, c.Context.Revision} {
		if !labelPattern.MatchString(ref) {
			return fmt.Errorf("configuration_invalid")
		}
	}
	u, e := url.Parse(c.Endpoint)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/mcp" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.String() != c.Endpoint {
		return fmt.Errorf("endpoint_invalid")
	}
	if !artifactPathPattern.MatchString(c.Path) || !hashPattern.MatchString(c.SHA256) || !hashPattern.MatchString(c.RegistrationDigest) || c.ServerStartedAt == "" || !serverPathPattern.MatchString(c.ServerPath) {
		return fmt.Errorf("configuration_invalid")
	}
	if !c.AllowAnalysisProcess || !c.AllowAnalysisWorkspace {
		return fmt.Errorf("effects_not_authorized")
	}
	return nil
}

func contextObject(c Context) domain.Object { return document(domain.JSON(c)) }
