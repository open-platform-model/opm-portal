package ui

import (
	"net/http"

	v1 "github.com/open-platform-model/opm-portal/api/v1alpha1"
)

// Home, the page at /: what is wrong, how many apps there are in each group,
// the Platform, and what the controller recorded last.

type homeView struct{}

func (h *Handler) homePage(w http.ResponseWriter, r *http.Request) {
	var p v1.Platform
	if unauthenticated(h.fetch(r, "/platform", nil, &p)) {
		h.signIn(w, r)
		return
	}
	h.render(w, r, http.StatusOK, "home", page{Title: "Home", Nav: "home", Topics: []string{platformTopic, "instances"}, Main: homeView{}})
}
