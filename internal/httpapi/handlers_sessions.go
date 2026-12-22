package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/techverito/parking-service/internal/domain"
	"github.com/techverito/parking-service/internal/service"
)

type checkInRequest struct {
	Plate string `json:"plate"`
	Kind  string `json:"kind"`
	Phone string `json:"phone"`
}

type sessionResponse struct {
	ID           string     `json:"id"`
	LotID        string     `json:"lotId"`
	Plate        string     `json:"plate"`
	Kind         string     `json:"kind"`
	Status       string     `json:"status"`
	CheckedInAt  time.Time  `json:"checkedInAt"`
	CheckedOutAt *time.Time `json:"checkedOutAt,omitempty"`
	// Payment is set only by checkout, so reading a session keeps its body.
	Payment *paymentResponse `json:"payment,omitempty"`
	// FeeBreakdown is set only for a completed session. An active session has
	// no final fee yet, so the field is omitted from its JSON.
	FeeBreakdown *feeBreakdownResponse `json:"feeBreakdown,omitempty"`
}

// feeBreakdownResponse is the priced stay of a completed session: how long the
// vehicle stayed in whole hours and remaining minutes, the applicable hourly
// rate and the total fee, both in minor units.
type feeBreakdownResponse struct {
	Duration   durationResponse `json:"duration"`
	HourlyRate int64            `json:"hourlyRate"`
	TotalFee   int64            `json:"totalFee"`
}

// durationResponse is the elapsed stay split into whole hours and the
// remaining minutes, so a client never has to divide the total itself.
type durationResponse struct {
	Hours   int `json:"hours"`
	Minutes int `json:"minutes"`
}

func toSessionResponse(session domain.Session) sessionResponse {
	return sessionResponse{
		ID:           session.ID,
		LotID:        session.LotID,
		Plate:        session.Plate,
		Kind:         string(session.Kind),
		Status:       string(session.Status),
		CheckedInAt:  session.CheckedInAt,
		CheckedOutAt: session.CheckedOutAt,
	}
}

// toFeeBreakdownResponse turns the service calculation into the wire shape,
// splitting the elapsed stay into whole hours and remaining minutes.
func toFeeBreakdownResponse(breakdown service.FeeBreakdown) feeBreakdownResponse {
	return feeBreakdownResponse{
		Duration: durationResponse{
			Hours:   int(breakdown.Duration / time.Hour),
			Minutes: int(breakdown.Duration%time.Hour / time.Minute),
		},
		HourlyRate: breakdown.HourlyRate,
		TotalFee:   breakdown.Total,
	}
}

// sessionResponseWithFee builds the session response and attaches the fee
// breakdown only once the session has been checked out. The breakdown comes
// from the payment service, so the response and the checkout payment are priced
// by the same rules.
func (a *API) sessionResponseWithFee(ctx context.Context, session domain.Session) (sessionResponse, error) {
	response := toSessionResponse(session)
	if session.Status != domain.SessionCheckedOut {
		return response, nil
	}

	breakdown, err := a.payments.FeeBreakdown(ctx, session)
	if err != nil {
		return sessionResponse{}, err
	}
	fee := toFeeBreakdownResponse(breakdown)
	response.FeeBreakdown = &fee
	return response, nil
}

func (a *API) checkIn(w http.ResponseWriter, r *http.Request) {
	var request checkInRequest
	if err := decodeJSON(w, r, &request); err != nil {
		a.badRequest(w, r, err)
		return
	}

	session, err := a.sessions.CheckIn(r.Context(), chi.URLParam(r, "lotID"), service.CheckInInput{
		Plate: request.Plate,
		Kind:  request.Kind,
		Phone: request.Phone,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}

	response, err := a.sessionResponseWithFee(r.Context(), session)
	if err != nil {
		a.fail(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/v1/sessions/"+session.ID)
	writeJSON(w, http.StatusCreated, response)
}

func (a *API) getSession(w http.ResponseWriter, r *http.Request) {
	session, err := a.sessions.Get(r.Context(), chi.URLParam(r, "sessionID"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	response, err := a.sessionResponseWithFee(r.Context(), session)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (a *API) checkout(w http.ResponseWriter, r *http.Request) {
	session, created, err := a.sessions.Checkout(r.Context(), chi.URLParam(r, "sessionID"))
	if err != nil {
		a.fail(w, r, err)
		return
	}

	response, err := a.sessionResponseWithFee(r.Context(), session)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	payment := toPaymentResponse(created)
	response.Payment = &payment
	writeJSON(w, http.StatusOK, response)
}
