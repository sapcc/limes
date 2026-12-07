// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

// DomainMetadata describes a Keystone domain that Limes is reporting on.
// It appears in the DomainReport types of the subpackages, as well as in [ProjectMetadata].
type DomainMetadata struct {
	UUID DomainUUID `json:"uuid"`
	Name string     `json:"name"`
}

// ProjectMetadata describes a Keystone project that Limes is reporting on.
// It appears in the ProjectReport types of the subpackages.
type ProjectMetadata struct {
	UUID ProjectUUID `json:"uuid"`
	Name string      `json:"name"`
	// The ParentUUID is the ID of the domain in case the project is not a subproject,
	// else it is the UUID of another project. This hierarchy can have multiple levels.
	ParentUUID string `json:"parentUUID"`

	Domain DomainMetadata `json:"domain"`
}
