package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func (a *App) registerDashboardRoutes(authed chi.Router) {
	// Dashboard & Calendar
	authed.Get("/dashboard/summary", func(w http.ResponseWriter, r *http.Request) {
		sum, err := a.Assets.GetDashboardSummary(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sum)
	})

	authed.Get("/calendar", func(w http.ResponseWriter, r *http.Request) {
		yr, _ := strconv.Atoi(r.URL.Query().Get("year"))
		mo, _ := strconv.Atoi(r.URL.Query().Get("month"))
		cal, err := a.Assets.GetCalendarMonth(r.Context(), currentUser(r).ID, yr, mo)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, cal)
	})
}
