package connection

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalid is returned when a connection is missing or has invalid fields.
var ErrInvalid = errors.New("invalid connection")

// DefaultDriver is used when a connection leaves the driver empty.
const DefaultDriver = "sqlite3"

// DriverOption is a database driver a connection can use. Name is the value
// stored on the connection; Label is for display.
type DriverOption struct {
	Name  string
	Label string
}

// SupportedDrivers lists the drivers selectable for a connection.
var SupportedDrivers = []DriverOption{
	{Name: "sqlite3", Label: "SQLite3"},
	{Name: "postgres", Label: "PostgreSQL"},
	{Name: "sqlserver", Label: "Microsoft SQL Server"},
	{Name: "mysql", Label: "MySQL"},
	{Name: "oracle", Label: "Oracle"},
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
// Host, Port, Username, Password and Database are reserved for drivers that
// connect over the network; every driver currently connects with a DSN.
// The password is stored in plain text for now.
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

// Normalize trims the fields and applies the default driver.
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
	if strings.TrimSpace(c.DSN) == "" {
		return fmt.Errorf("%w: DSN is required", ErrInvalid)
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

// SQLDriverName is the database/sql driver name used to open the connection.
func (c Connection) SQLDriverName() string {
	if strings.TrimSpace(c.Driver) == "" {
		return DefaultDriver
	}
	return c.Driver
}

// DataSourceName is the driver-specific connection string.
func (c Connection) DataSourceName() string {
	return strings.TrimSpace(c.DSN)
}

// Target is a short, password-free description of where the connection
// points, for listing connections.
func (c Connection) Target() string {
	return c.DataSourceName()
}

// Open opens a database handle for the connection.
func (c Connection) Open() (*sql.DB, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return sql.Open(c.SQLDriverName(), c.DataSourceName())
}
