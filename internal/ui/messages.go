package ui

// Tea messages bridging the stream goroutine into Model.Update.

// streamTokenMsg is a content or thinking delta from the assistant stream.
type streamTokenMsg struct {
	Content  string
	Thinking string
}

// streamDoneMsg signals the stream finished successfully (eval stats optional).
type streamDoneMsg struct {
	PromptEvalCount int
	EvalCount       int
	EvalDuration    int64
	TokensPerSec    float64
}

// streamErrMsg signals a stream or request failure (shown on the error line).
type streamErrMsg struct {
	Err error
}

// streamCancelMsg is sent after the user cancels an in-flight generation.
type streamCancelMsg struct{}
