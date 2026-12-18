package httpapi

import (
	"context"
	"net/http"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/activity"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/reqid"
)

// actRecorder learns how a request ended, for its Activity log line.
type actRecorder struct {
	http.ResponseWriter
	status int
	code   string // writeErr's error code
	actor  string // the customer, when the handler learns it (sign-in)
	target string // the thing made, when the handler makes it
}

func (a *actRecorder) WriteHeader(code int) {
	a.status = code
	a.ResponseWriter.WriteHeader(code)
}

func (a *actRecorder) Write(b []byte) (int, error) {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	return a.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer.
func (a *actRecorder) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// noteError, noteActor and noteTarget tell the recorder, when there is one,
// what the handler knows. All are no-ops for requests that are not logged.
func noteError(w http.ResponseWriter, code string) {
	if a, ok := w.(*actRecorder); ok {
		a.code = code
	}
}

func noteActor(w http.ResponseWriter, userID string) {
	if a, ok := w.(*actRecorder); ok {
		a.actor = userID
	}
}

func noteTarget(w http.ResponseWriter, id string) {
	if a, ok := w.(*actRecorder); ok {
		a.target = id
	}
}

// act writes one Activity log line for each call of a customer's action:
// what they pressed, on what, and how it ended (ok, refused by a rule, or a
// fault on our side, with the error code as the reason). target names the
// path value that is the thing acted on, "" for none.
func (s *Server) act(action, targetType, target string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rec := &actRecorder{ResponseWriter: w}
		next(rec, r)
		e := activity.Entry{
			RequestID: reqid.From(r.Context()), ActorType: activity.Customer, ActorID: rec.actor,
			Action: action, TargetType: targetType, TargetID: rec.target, IP: clientIP(r),
		}
		if target != "" {
			e.TargetID = r.PathValue(target)
		}
		if sess, ok := sessionFrom(r); ok {
			e.ActorID = sess.UserID
		}
		switch {
		case rec.status >= 500:
			e.Result = activity.Failed
		case rec.status >= 400:
			e.Result = activity.Denied
		}
		e.Reason = rec.code
		if e.Result != "" && e.Reason == "" {
			e.Reason = http.StatusText(rec.status)
		}
		// After the reply: the line must not slow the customer down, and a
		// cancelled request must still be logged.
		if err := activity.Add(context.WithoutCancel(r.Context()), s.DB, e); err != nil {
			s.Log.ErrorContext(r.Context(), "activity log", "err", err, "action", action)
		}
	}
}
