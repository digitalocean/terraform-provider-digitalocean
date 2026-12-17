package database

import (
	"fmt"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ephemeralConnectionInfo struct {
	Host        types.String
	PrivateHost types.String
	Port        types.Int64
	Database    types.String
	User        types.String
	Password    types.String
	URI         types.String
	PrivateURI  types.String
}

// buildEphemeralConnectionInfo maps a public and private connection to
// ephemeral attribute values. It is used for connection pools and read
// replicas, which are never Kafka, the only engine with a different URI format.
func buildEphemeralConnectionInfo(conn, privateConn *godo.DatabaseConnection) (ephemeralConnectionInfo, error) {
	info := ephemeralConnectionInfo{
		Host:        types.StringNull(),
		PrivateHost: types.StringNull(),
		Port:        types.Int64Null(),
		Database:    types.StringNull(),
		User:        types.StringNull(),
		Password:    types.StringNull(),
		URI:         types.StringNull(),
		PrivateURI:  types.StringNull(),
	}

	password := ""
	if conn != nil {
		password = conn.Password
		info.Host = stringValueOrNull(conn.Host)
		info.Port = types.Int64Value(int64(conn.Port))
		info.Database = stringValueOrNull(conn.Database)
		info.User = stringValueOrNull(conn.User)
		info.Password = stringValueOrNull(conn.Password)

		uri, err := buildDBConnectionURIWithPassword(conn, "", conn.Password)
		if err != nil {
			return info, fmt.Errorf("building public connection URI: %w", err)
		}
		info.URI = stringValueOrNull(uri)
	}

	if privateConn != nil {
		info.PrivateHost = stringValueOrNull(privateConn.Host)

		privatePassword := password
		if privateConn.Password != "" {
			privatePassword = privateConn.Password
		}

		privateURI, err := buildDBConnectionURIWithPassword(privateConn, "", privatePassword)
		if err != nil {
			return info, fmt.Errorf("building private connection URI: %w", err)
		}
		info.PrivateURI = stringValueOrNull(privateURI)
	}

	return info, nil
}
