package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/wolvever/skill-cli/internal/capability"
	"github.com/wolvever/skill-cli/internal/hostutil"
)

func serveStdio(ctx context.Context, o *options, in io.Reader, out io.Writer) error {
	loadCtx, cancel := context.WithTimeout(ctx, o.timeout)
	cfg, err := loadSelectedConfig(loadCtx, o)
	cancel()
	if err != nil {
		return err
	}
	runtime := newRuntime(cfg, o)
	defer runtime.Close()
	if stdin, ok := in.(*os.File); ok {
		// Release a blocked pipe read when the child receives an interrupt.
		stop := context.AfterFunc(ctx, func() { _ = stdin.Close() })
		defer stop()
	}
	return serveJSONLines(ctx, o, in, out, runtime.Execute)
}

func serveJSONLines(ctx context.Context, o *options, in io.Reader, out io.Writer, execute func(context.Context, capability.Request) (any, error)) error {
	limit := o.maxOutputBytes
	if limit == 0 {
		limit = o.maxBytes
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, min(4096, int(o.maxBytes)+2)), int(o.maxBytes)+2)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if int64(len(scanner.Bytes())) > o.maxBytes {
			return capability.InvalidArgument("request line exceeds max-bytes")
		}
		decoder := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		decoder.DisallowUnknownFields()
		decoder.UseNumber()
		var request capability.Request
		var data any
		var err error
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			err = capability.InvalidArgument("expected one runtime request JSON object per line")
		} else {
			callCtx, cancel := context.WithTimeout(hostutil.WithInboundRequestID(ctx, ""), o.timeout)
			data, err = execute(callCtx, request)
			cancel()
		}
		raw := capability.Encode(data, err)
		if int64(len(raw))+1 > limit {
			raw = capability.Encode(nil, capability.NewFault("RESPONSE_TOO_LARGE", "reply exceeds output limit", "Check upstream state before repeating a write.", nil))
		}
		if _, err := out.Write(append(raw, '\n')); err != nil {
			return &printedError{err}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(scanner.Err(), bufio.ErrTooLong) {
		return capability.InvalidArgument("request line exceeds max-bytes")
	}
	return scanner.Err()
}
