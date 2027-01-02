package authz

import (
	"context"
	"errors"
)

// oneWaitKey finds the end of the waiting that OneWait put into a context.
type oneWaitKey struct{}

// OneWait is for the reads of one document, which can need many reviews one
// after the other. When one of them runs into its time limit, the cluster does
// not answer, and each of the others would cost the same wait again. So the
// returned context ends then: what is asked later under it fails at once, which
// is a denial, and what the cache holds still counts. Nothing is remembered
// past this context, so the next document asks again (portal:D6:R4). The caller
// calls stop when the document is made.
func OneWait(ctx context.Context) (one context.Context, stop context.CancelFunc) {
	one, stop = context.WithCancel(ctx)
	return context.WithValue(one, oneWaitKey{}, stop), stop
}

// Waited tells the context of OneWait how a question to the cluster ended.
func Waited(ctx context.Context, err error) {
	if stop, ok := ctx.Value(oneWaitKey{}).(context.CancelFunc); ok && errors.Is(err, context.DeadlineExceeded) {
		stop()
	}
}
