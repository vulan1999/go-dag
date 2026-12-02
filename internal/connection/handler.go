package connection

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/vulan1999/go-dag/web/components"
	"github.com/vulan1999/go-dag/web/pages"
)

// UsageFunc returns the names of the pipelines whose stages use a connection.
type UsageFunc func(ctx context.Context, connectionID string) ([]string, error)

type Handler struct {
	repo  Repository
	usage UsageFunc
}

// NewHandler creates the Connections page handler. usage may be nil, in which
// case connections can always be deleted.
func NewHandler(repo Repository, usage UsageFunc) *Handler {
	return &Handler{repo: repo, usage: usage}
}

// DriverOptions converts SupportedDrivers into dropdown options.
func DriverOptions() []components.DriverOption {
	opts := make([]components.DriverOption, 0, len(SupportedDrivers))
	for _, d := range SupportedDrivers {
		opts = append(opts, components.DriverOption{Name: d.Name, Label: d.Label})
	}
	return opts
}

func toView(c *Connection) components.ConnectionView {
	return components.ConnectionView{
		ID:          c.ID,
		Name:        c.Name,
		DriverLabel: DriverLabel(c.Driver),
		Target:      c.Target(),
	}
}

func toFormValues(c *Connection) components.ConnectionFormValues {
	vals := components.ConnectionFormValues{
		ID:       c.ID,
		Name:     c.Name,
		Driver:   c.Driver,
		DSN:      c.DSN,
		Host:     c.Host,
		Username: c.Username,
		Password: c.Password,
		Database: c.Database,

		NetworkFields: UsesNetworkFields(c.Driver),
	}
	if c.Port != 0 {
		vals.Port = strconv.Itoa(c.Port)
	}
	return vals
}

// formValues reads the submitted connection form back, so a re-shown form
// keeps what the user typed.
func formValues(r *http.Request) components.ConnectionFormValues {
	vals := components.ConnectionFormValues{
		Name:     r.FormValue("name"),
		Driver:   strings.TrimSpace(r.FormValue("driver")),
		DSN:      r.FormValue("dsn"),
		Host:     r.FormValue("host"),
		Port:     strings.TrimSpace(r.FormValue("port")),
		Username: r.FormValue("username"),
		Password: r.FormValue("password"),
		Database: r.FormValue("database"),
	}
	if vals.Driver == "" {
		vals.Driver = DefaultDriver
	}
	vals.NetworkFields = UsesNetworkFields(vals.Driver)
	if vals.Port == "" {
		if port := DefaultPort(vals.Driver); port != 0 && vals.NetworkFields {
			vals.Port = strconv.Itoa(port)
		}
	}
	return vals
}

// connectionFromForm builds and validates a connection from form values.
func connectionFromForm(vals components.ConnectionFormValues) (Connection, error) {
	c := Connection{
		ID:       vals.ID,
		Name:     vals.Name,
		Driver:   vals.Driver,
		DSN:      vals.DSN,
		Host:     vals.Host,
		Username: vals.Username,
		Password: vals.Password,
		Database: vals.Database,
	}
	if vals.Port != "" {
		port, err := strconv.Atoi(vals.Port)
		if err != nil || port < 1 || port > 65535 {
			return c, errors.New("Port must be a number between 1 and 65535")
		}
		c.Port = port
	}
	c.Normalize()
	if err := c.ValidateSaved(); err != nil {
		return c, errors.New(userMessage(err))
	}
	return c, nil
}

// userMessage turns a validation error into a sentence for the form.
func userMessage(err error) string {
	msg := strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": ")
	r, size := utf8.DecodeRuneInString(msg)
	return string(unicode.ToUpper(r)) + msg[size:]
}

func (h *Handler) listViews(ctx context.Context) ([]components.ConnectionView, error) {
	conns, err := h.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]components.ConnectionView, 0, len(conns))
	for _, c := range conns {
		views = append(views, toView(c))
	}
	return views, nil
}

func writeHTML(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
}

// renderWorkspace re-renders the connections list with an optional error and
// an optional form kept open in the connection panel.
func (h *Handler) renderWorkspace(w http.ResponseWriter, r *http.Request, errMsg string, panel templ.Component) {
	views, err := h.listViews(r.Context())
	if err != nil {
		http.Error(w, "Failed to list connections", http.StatusInternalServerError)
		return
	}
	writeHTML(w, http.StatusOK)
	_ = components.ConnectionsWorkspace(views, errMsg, panel).Render(r.Context(), w)
}

// Page renders the Connections page.
func (h *Handler) Page(w http.ResponseWriter, r *http.Request) {
	views, err := h.listViews(r.Context())
	if err != nil {
		http.Error(w, "Failed to list connections", http.StatusInternalServerError)
		return
	}
	writeHTML(w, http.StatusOK)
	_ = pages.Connections(views).Render(r.Context(), w)
}

// NewForm renders an empty Add Connection form into the connection panel.
func (h *Handler) NewForm(w http.ResponseWriter, r *http.Request) {
	writeHTML(w, http.StatusOK)
	_ = components.ConnectionFormCard(DriverOptions(), components.ConnectionFormValues{Driver: DefaultDriver}, "").Render(r.Context(), w)
}

// Fields renders the connection inputs for the selected driver, keeping the
// values already typed in the form.
func (h *Handler) Fields(w http.ResponseWriter, r *http.Request) {
	writeHTML(w, http.StatusOK)
	_ = components.ConnectionFields(formValues(r)).Render(r.Context(), w)
}

// EditForm renders the Edit Connection form for a saved connection.
func (h *Handler) EditForm(w http.ResponseWriter, r *http.Request) {
	c, err := h.repo.GetByID(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "Connection not found", http.StatusNotFound)
			return
		}
		http.Error(w, "Failed to get connection", http.StatusInternalServerError)
		return
	}
	writeHTML(w, http.StatusOK)
	_ = components.ConnectionFormCard(DriverOptions(), toFormValues(c), "").Render(r.Context(), w)
}

// save validates the submitted form and creates or updates the connection.
// On failure the form stays open with the error and the typed values.
func (h *Handler) save(w http.ResponseWriter, r *http.Request, id string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return
	}
	vals := formValues(r)
	vals.ID = id
	fail := func(msg string) {
		h.renderWorkspace(w, r, "", components.ConnectionFormCard(DriverOptions(), vals, msg))
	}

	c, err := connectionFromForm(vals)
	if err != nil {
		fail(err.Error())
		return
	}

	if id == "" {
		c.ID = uuid.NewString()
		err = h.repo.Create(r.Context(), &c)
	} else {
		err = h.repo.Update(r.Context(), &c)
	}
	switch {
	case errors.Is(err, ErrNameTaken):
		fail(fmt.Sprintf("A connection named %q already exists", c.Name))
		return
	case errors.Is(err, ErrNotFound):
		http.Error(w, "Connection not found", http.StatusNotFound)
		return
	case err != nil:
		fail("Failed to save connection")
		return
	}

	h.renderWorkspace(w, r, "", nil)
}

// Create saves a new connection.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, "")
}

// Update saves changes to an existing connection.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, r.PathValue("id"))
}

// Delete removes a connection unless a pipeline stage still uses it.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.Error(w, "Connection not found", http.StatusNotFound)
			return
		}
		http.Error(w, "Failed to get connection", http.StatusInternalServerError)
		return
	}

	if h.usage != nil {
		used, err := h.usage(r.Context(), id)
		if err != nil {
			h.renderWorkspace(w, r, "Failed to check which pipelines use this connection", nil)
			return
		}
		if len(used) > 0 {
			h.renderWorkspace(w, r, fmt.Sprintf(
				"Connection %q is used by pipeline(s): %s. Switch those stages to another connection first.",
				c.Name, strings.Join(used, ", "),
			), nil)
			return
		}
	}

	if err := h.repo.Delete(r.Context(), id); err != nil && !errors.Is(err, ErrNotFound) {
		h.renderWorkspace(w, r, "Failed to delete connection", nil)
		return
	}
	h.renderWorkspace(w, r, "", nil)
}
