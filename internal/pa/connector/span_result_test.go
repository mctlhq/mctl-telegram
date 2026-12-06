package connector

import (
	"context"
	"errors"
	"testing"

	"github.com/mctlhq/mctl-telegram/internal/pa"
)

// P3 (#1584 review): the dispatch span's result is the call's own, and a
// call the write executor handled under a standing permission is labelled
// by its outcome, never as denied.
func TestDispatchSpanResults(t *testing.T) {
	live := context.Background()
	expired, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	<-expired.Done()
	for name, tc := range map[string]struct {
		ctx        context.Context
		dispatched bool
		res        Result
		err        error
		want       string
	}{
		"ok":          {live, true, Result{}, nil, pa.ResultOK},
		"tool error":  {live, true, Result{ToolError: true}, nil, pa.ResultError},
		"call error":  {live, true, Result{}, errors.New("x"), pa.ResultError},
		"fenced":      {live, true, Result{}, ErrDispatchFenced, pa.ResultFenced},
		"timeout":     {expired, true, Result{}, context.DeadlineExceeded, pa.ResultTimeout},
		"refused":     {live, true, Result{}, ErrDispatchRefused, pa.ResultRefused},
		"not sent":    {live, false, Result{}, errors.New("audit"), pa.ResultRefused},
		"refresh ref": {live, true, Result{}, &refreshRefusal{}, pa.ResultRefused},
	} {
		if got := executeResult(tc.ctx, tc.dispatched, tc.res, tc.err); got != tc.want {
			t.Errorf("%s: executeResult = %q, want %q", name, got, tc.want)
		}
	}
	for s, want := range map[Status]string{
		StatusOK: pa.ResultOK, StatusToolError: pa.ResultError, StatusFenced: pa.ResultFenced,
		StatusRefused: pa.ResultRefused, StatusOutcomeUnknown: pa.ResultError,
	} {
		if got := loweredResult(s); got != want || got == pa.ResultDenied {
			t.Errorf("loweredResult(%s) = %q, want %q", s, got, want)
		}
	}
}
