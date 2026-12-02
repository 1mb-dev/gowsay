package api

// Configuration and environment constants
const (
	envSigningSecret = "SLACK_SIGNING_SECRET"
	envPublicURL     = "GOWSAY_PUBLIC_URL"
)

// Slack request signature headers and format
const (
	slackSignatureHeader = "X-Slack-Signature"
	slackTimestampHeader = "X-Slack-Request-Timestamp"
	signatureVersion     = "v0"
	signaturePrefix      = "v0="
)

// Form field names
const (
	fieldText = "text"
)

// Command keywords
const (
	commandHelp     = "help"
	commandList     = "list"
	commandSurprise = "surprise"
	commandRandom   = "random"
)

// Slack response types
const (
	responseEphemeral = "ephemeral"
	responseInChannel = "in_channel"
)

// Default values
const (
	defaultCow          = "default"
	maxRequestBodyBytes = 64 << 10
	maxConcurrentMoo    = 32
)

// mooSlots caps concurrent /api/moo renders per process. Package-level so the
// zero Module works: a nil channel is never ready and would refuse every render.
var mooSlots = make(chan struct{}, maxConcurrentMoo)

// pageSlots caps concurrent page renders of query text. When full, the page
// renders defaultText, whose cost is fixed.
var pageSlots = make(chan struct{}, maxConcurrentMoo)

// Module holds handler dependencies
type Module struct {
	signingSecret string
	columns       int
	publicURL     string
	rejectLog     reasonLimiter
}

// SlackResponse represents a Slack-compatible response
type SlackResponse struct {
	ResponseType string       `json:"response_type,omitempty"`
	Text         string       `json:"text,omitempty"`
	Attachments  []Attachment `json:"attachments,omitempty"`
}

// Attachment represents a Slack attachment
type Attachment struct {
	Text string `json:"text,omitempty"`
}
