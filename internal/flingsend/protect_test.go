package flingsend

import (
	"context"
	"testing"
)

func TestTheSessionSurvivesBeingStored(t *testing.T) {
	a := &App{Dir: t.TempDir()}
	if err := a.keepSession(Me{Email: "a@b.c", Token: "s3cret", MFAOK: true}); err != nil {
		t.Fatal(err)
	}
	c, email := a.client()
	if c.Token != "s3cret" || email != "a@b.c" {
		t.Errorf("got %q %q", c.Token, email)
	}
	if err := a.Finish(context.Background(), "flingsync://login?state=x&code=y"); err == nil {
		t.Error("finished a sign-in that nobody started here")
	}
}
