package urca

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/reasoning"
)

var ErrDenied = errors.New("urca_access_denied")
var ErrConflict = errors.New("urca_revision_or_intent_conflict")
var ErrUnavailable = errors.New("urca_unavailable")

type Object = map[string]any

func encode(value any) []byte  { raw, _ := json.Marshal(value); return raw }
func digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func reference() string {
	raw := make([]byte, 16)
	if _, e := rand.Read(raw); e != nil {
		panic(e)
	}
	return hex.EncodeToString(raw)
}
func object(value any) Object              { v, _ := value.(map[string]any); return v }
func text(value Object, key string) string { v, _ := value[key].(string); return v }

type Owner struct {
	Tenant string `json:"tenant"`
	User   int64  `json:"user"`
	Flow   int64  `json:"flow"`
}
type Config struct {
	Version               int            `json:"version"`
	Role                  string         `json:"role"`
	Owner                 Owner          `json:"owner"`
	StateDirectory        string         `json:"state_directory"`
	ModelBindingFile      string         `json:"model_binding_file"`
	AllowModelResults     bool           `json:"allow_model_results"`
	Gateway               string         `json:"gateway"`
	IssuerKeyFile         string         `json:"issuer_key_file"`
	Kid                   string         `json:"kid"`
	Claims                Object         `json:"claims"`
	ExpectedReturnedModel string         `json:"expected_returned_model"`
	File                  *FileSelection `json:"file_analysis,omitempty"`
}

type FileSelection struct {
	Profile        string `json:"profile_id"`
	CredentialFile string `json:"credential_file"`
	DomainOwner    string `json:"domain_owner_ref"`
	Context        Object `json:"context"`
	ArtifactLabel  string `json:"artifact_label"`
	ProviderLabel  string `json:"provider_label"`
	Procedure      string `json:"procedure"`
}
type Message struct {
	Role      string                      `json:"role"`
	Text      string                      `json:"text,omitempty"`
	Reasoning *reasoning.ContentReasoning `json:"reasoning,omitempty"`
	Calls     []ToolCall                  `json:"calls,omitempty"`
	CallID    string                      `json:"call_id,omitempty"`
	Name      string                      `json:"name,omitempty"`
}
type ToolCall struct {
	ID        string                      `json:"id"`
	Name      string                      `json:"name"`
	Arguments string                      `json:"arguments"`
	Reasoning *reasoning.ContentReasoning `json:"reasoning,omitempty"`
}
type Reply struct {
	Text      string
	Reasoning *reasoning.ContentReasoning
	Calls     []ToolCall
	Truncated bool
}
type Model interface {
	Next(context.Context, []Message, []llms.Tool) (Reply, error)
}
type Step struct {
	ID        string `json:"id"`
	CallID    string `json:"call_id"`
	Tool      string `json:"tool"`
	Key       string `json:"key"`
	State     string `json:"state"`
	Operation Object `json:"operation,omitempty"`
	Delivery  Object `json:"delivery,omitempty"`
	Error     string `json:"error,omitempty"`
}
type Turn struct {
	ID              string     `json:"id"`
	Key             string     `json:"key"`
	Input           string     `json:"input"`
	State           string     `json:"state"`
	Answer          string     `json:"answer"`
	Error           string     `json:"error,omitempty"`
	CancelRequested bool       `json:"cancel_requested"`
	Steps           []Step     `json:"steps"`
	Messages        []Message  `json:"messages"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}
type Conversation struct {
	ID        string    `json:"id"`
	Owner     Owner     `json:"owner"`
	Revision  string    `json:"revision"`
	Binding   string    `json:"binding"`
	Target    string    `json:"target"`
	Model     string    `json:"model"`
	Context   Object    `json:"context"`
	Turns     []Turn    `json:"turns"`
	CreatedAt time.Time `json:"created_at"`
	Profile   string    `json:"profile_id,omitempty"`
	Artifact  string    `json:"artifact,omitempty"`
	Provider  string    `json:"provider,omitempty"`
}
type Submit struct {
	Key              string `json:"key"`
	ExpectedRevision string `json:"expected_revision"`
	Message          string `json:"message"`
}
type ModelFactory func(context.Context) (Model, string, string, error)
type Authorize func(context.Context, Owner) error
