package connection

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	// Database drivers available to connections.
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/mattn/go-sqlite3"
)

// ErrInvalid is returned when a connection is missing or has invalid fields.
var ErrInvalid = errors.New("invalid connection")

// DefaultDriver is used when a connection leaves the driver empty.
const DefaultDriver = "sqlite3"

// DriverOption is a database driver a connection can use. Name is the value
// stored on the connection; Label is for display. DefaultPort is the port
// pre-filled for drivers that connect over the network.
type DriverOption struct {
	Name        string
	Label       string
	DefaultPort int
}

// SupportedDrivers lists the drivers selectable for a connection.
var SupportedDrivers = []DriverOption{
	{Name: "sqlite3", Label: "SQLite3"},
	{Name: "postgres", Label: "PostgreSQL", DefaultPort: 5432},
	{Name: "sqlserver", Label: "Microsoft SQL Server", DefaultPort: 1433},
	{Name: "mysql", Label: "MySQL", DefaultPort: 3306},
	{Name: "oracle", Label: "Oracle", DefaultPort: 1521},
}

// networkDrivers connect with host, port, username, password and database
// instead of a DSN.
var networkDrivers = map[string]bool{
	"postgres": true,
}

// UsesNetworkFields reports whether a driver connects with host, port,
// username, password and database instead of a DSN.
func UsesNetworkFields(driver string) bool {
	return networkDrivers[driver]
}

// sqlDriverNames maps a connection driver to the database/sql driver name
// registered by its Go driver, where they differ.
var sqlDriverNames = map[string]string{
	"postgres": "pgx",
}

// DefaultPort returns the default port of a driver, or 0 when it has none.
func DefaultPort(driver string) int {
	for _, d := range SupportedDrivers {
		if d.Name == driver {
			return d.DefaultPort
		}
	}
	return 0
}

// IsSupportedDriver reports whether name is one of SupportedDrivers.
func IsSupportedDriver(name string) bool {
	for _, d := range SupportedDrivers {
		if d.Name == name {
			return true
		}
	}
	return false
}

// DriverLabel returns the display label of a driver, or the name itself when
// the driver is unknown.
func DriverLabel(name string) string {
	for _, d := range SupportedDrivers {
		if d.Name == name {
			return d.Label
		}
	}
	return name
}

// Connection holds what is needed to open a database. Saved connections have
// an ID and a Name; stages saved before saved connections existed carry an
// unnamed inline connection (driver + DSN only).
//
// sqlite3 connects with a DSN (the database file path). Network drivers
// (see UsesNetworkFields) connect with Host, Port, Username, Password and
// Database. The password is stored in plain text for now.
type Connection struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Driver   string `json:"driver"`
	DSN      string `json:"dsn,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Database string `json:"database,omitempty"`
}

// Normalize trims the fields, applies the default driver and clears the
// fields the driver does not use. The password is kept as typed.
func (c *Connection) Normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Driver = strings.TrimSpace(c.Driver)
	if c.Driver == "" {
		c.Driver = DefaultDriver
	}
	c.DSN = strings.TrimSpace(c.DSN)
	c.Host = strings.TrimSpace(c.Host)
	c.Username = strings.TrimSpace(c.Username)
	c.Database = strings.TrimSpace(c.Database)

	if UsesNetworkFields(c.Driver) {
		c.DSN = ""
	} else {
		c.Host, c.Port, c.Username, c.Password, c.Database = "", 0, "", "", ""
	}
}

// Validate checks the driver and the fields it needs to connect. It does not
// require a name, so it also applies to inline connections.
func (c Connection) Validate() error {
	driver := strings.TrimSpace(c.Driver)
	if driver == "" {
		driver = DefaultDriver
	}
	if !IsSupportedDriver(driver) {
		return fmt.Errorf("%w: unsupported driver %q", ErrInvalid, driver)
	}
	if !UsesNetworkFields(driver) {
		if strings.TrimSpace(c.DSN) == "" {
			return fmt.Errorf("%w: DSN is required", ErrInvalid)
		}
		return nil
	}

	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("%w: host is required", ErrInvalid)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("%w: port must be a number between 1 and 65535", ErrInvalid)
	}
	if strings.TrimSpace(c.Username) == "" {
		return fmt.Errorf("%w: username is required", ErrInvalid)
	}
	if strings.TrimSpace(c.Database) == "" {
		return fmt.Errorf("%w: database is required", ErrInvalid)
	}
	return nil
}

// ValidateSaved checks a connection that is saved for reuse: it needs a name
// in addition to valid connection fields.
func (c Connection) ValidateSaved() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalid)
	}
	return c.Validate()
}

func (c Connection) driver() string {
	if d := strings.TrimSpace(c.Driver); d != "" {
		return d
	}
	return DefaultDriver
}

// SQLDriverName is the database/sql driver name used to open the connection.
func (c Connection) SQLDriverName() string {
	if name, ok := sqlDriverNames[c.driver()]; ok {
		return name
	}
	return c.driver()
}

// hostPort joins host and port, bracketing IPv6 hosts.
func (c Connection) hostPort() string {
	return net.JoinHostPort(strings.TrimSpace(c.Host), strconv.Itoa(c.Port))
}

// DataSourceName is the driver-specific connection string. Credentials and
// the database name are escaped so special characters cannot break it.
func (c Connection) DataSourceName() string {
	switch c.driver() {
	case "postgres":
		database := strings.TrimSpace(c.Database)
		u := url.URL{
			Scheme:  "postgres",
			Host:    c.hostPort(),
			Path:    "/" + database,
			RawPath: "/" + url.PathEscape(database),
		}
		if c.Password != "" {
			u.User = url.UserPassword(strings.TrimSpace(c.Username), c.Password)
		} else {
			u.User = url.User(strings.TrimSpace(c.Username))
		}
		return u.String()
	default:
		return strings.TrimSpace(c.DSN)
	}
}

// Target is a short, password-free description of where the connection
// points, for listing connections.
func (c Connection) Target() string {
	if UsesNetworkFields(c.driver()) {
		return c.hostPort() + "/" + strings.TrimSpace(c.Database)
	}
	return strings.TrimSpace(c.DSN)
}

// Open opens a database handle for the connection.
func (c Connection) Open() (*sql.DB, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return sql.Open(c.SQLDriverName(), c.DataSourceName())
}
