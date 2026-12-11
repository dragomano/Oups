package main

import (
	"errors"
	"testing"
)

func TestDialogCancelled(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("cancelled by user"), true},
		{errors.New("RuntimeError: cancelled by user"), true},
		{errors.New("canceled by user"), true},
		{errors.New("access denied"), false},
		{errors.New(""), false},
	} {
		if got := dialogCancelled(tc.err); got != tc.want {
			t.Errorf("dialogCancelled(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
