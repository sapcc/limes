// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// CommitmentList is the response payload format for GET /v2/resources/commitments and POST /v2/resources/commitments/:uuid/split.
type CommitmentList struct {
	Commitments []Commitment `json:"commitments"`
}

// Commitment is the response payload format for GET /v2/resources/commitments/:uuid and several endpoints that create or modify commitments.
type Commitment struct {
	UUID CommitmentUUID `json:"uuid"`
	// Amount refers to the amount of resource that is committed, in terms of the unit of the committed resource.
	Amount   uint64             `json:"amount"`
	Duration CommitmentDuration `json:"duration"`

	ProjectUUID      limitas.ProjectUUID      `json:"projectUUID,omitempty"`
	ServiceName      limitas.ServiceName      `json:"service"`
	ResourceName     limitas.ResourceName     `json:"resource"`
	AvailabilityZone limitas.AvailabilityZone `json:"availabilityZone"`

	Status CommitmentStatus `json:"status"`
	// TransferStatus, TransferToken and TransferStartedAt are only shown while the commitment is marked for transfer.
	TransferStatus    CommitmentTransferStatus           `json:"transferStatus,omitempty"`
	TransferToken     Option[string]                     `json:"transferToken,omitzero"`
	TransferStartedAt Option[limitas.RFC3339EncodedTime] `json:"transferStartedAt,omitzero"`

	CreatedAt limitas.RFC3339EncodedTime `json:"createdAt"`
	// CreatorUUID and CreatorName identify the user who created this commitment.
	// CreatorName is in the format `fmt.Sprintf("%s@%s", userName, userDomainName)`and intended for informational displays only.
	CreatorUUID string `json:"creatorUUID,omitempty"`
	CreatorName string `json:"creatorName,omitempty"`
	// CanBeDeleted will be true if the commitment can be deleted by the same user who saw this object in response to a GET query.
	// As of this writing, commitments are deletable if they are at most 24 hours old and have never been transferred.
	CanBeDeleted bool `json:"canBeDeleted,omitempty"`
	// ConfirmBy is unset if and only if the commitment was created in status "confirmed".
	ConfirmBy Option[limitas.RFC3339EncodedTime] `json:"confirmBy,omitzero"`
	// ConfirmedAt is only filled after the commitment was confirmed.
	ConfirmedAt Option[limitas.RFC3339EncodedTime] `json:"confirmedAt,omitzero"`
	ExpiresAt   limitas.RFC3339EncodedTime         `json:"expiresAt"`
	// UpdatedAt is updated at least every time any field of this type changes.
	UpdatedAt limitas.RFC3339EncodedTime `json:"updatedAt"`

	// NotifyOnConfirm can only be set if ConfirmBy is filled.
	// If true, a mail notification will be set to the project owners when the commitment is confirmed.
	NotifyOnConfirm bool `json:"notifyOnConfirm,omitempty"`
	// WasRenewed indicates whether this commitment has been renewed.
	// This means that a new commitment was created that will be confirmed when this commitment is set to expire.
	WasRenewed bool `json:"wasRenewed,omitempty"`
}

// CommitmentRequest is the request payload format for POST /v2/resources/commitments/new.
//
// See documentation on [Commitment] for the semantics of all fields.
// Documentation on this type's fields only mentions specifics related to the commitment creation process.
type CommitmentRequest struct {
	// DryRun can be set to true to avoid any side effects: No data will be saved in the system.
	// The response from a dry run will be identical to if a commitment had actually been created,
	// except that the UUID will be set to a dummy value.
	DryRun bool   `json:"dryRun,omitempty"`
	Amount uint64 `json:"amount"`
	// Duration must be one of the values that appear in the resource's [ResourceInfoReport].
	Duration CommitmentDuration `json:"duration"`

	ProjectUUID      limitas.ProjectUUID      `json:"projectUUID"`
	ServiceName      limitas.ServiceName      `json:"service"`
	ResourceName     limitas.ResourceName     `json:"resource"`
	AvailabilityZone limitas.AvailabilityZone `json:"availabilityZone"`

	// Status must be one of:
	//   - [CommitmentStatusPlanned]
	//   - [CommitmentStatusPending]
	//   - [CommitmentStatusConfirmed]
	Status CommitmentStatus `json:"status"`
	// ConfirmBy must be set for status "planned", and may not be set otherwise.
	// Commitments created in status "pending" will have a ConfirmBy value equal to the current time.
	ConfirmBy Option[limitas.RFC3339EncodedTime] `json:"confirmBy,omitzero"`
	// NotifyOnConfirm may not be set for commitments that are created in status "confirmed".
	NotifyOnConfirm bool `json:"notifyOnConfirm,omitempty"`
}

// CommitmentPatchRequest is the request payload format for PATCH /v2/resources/commitments/:uuid.
// The current implementation will reject requests where more than one field is set at once.
type CommitmentPatchRequest struct {
	TransferStatus Option[CommitmentTransferStatus] `json:"transferStatus,omitzero"`
	Duration       Option[CommitmentDuration]       `json:"duration,omitzero"` // may only be used to increase duration, not decrease it
}

// CommitmentSplitRequest is the request payload format for POST /v2/resources/commitments/:uuid/split.
type CommitmentSplitRequest struct {
	Amounts []uint64 `json:"amounts"` // must sum to the amount of the existing commitment
}

// CommitmentMergeRequest is the request payload format for POST /v2/resources/commitments/merge.
//
// All referenced commitments must belong to the same project, resource and availability zone.
type CommitmentMergeRequest struct {
	CommitmentUUIDs []CommitmentUUID `json:"commitmentUUIDs"`
}

// CommitmentRenewRequest is the request payload format for POST /v2/resources/commitments/:uuid/renew.
type CommitmentRenewRequest struct {
	Duration        CommitmentDuration `json:"duration"`
	NotifyOnConfirm bool               `json:"notifyOnConfirm,omitempty"`
}

// CommitmentReceiveRequest is the request payload format for POST /v2/resources/commitments/:uuid/receive.
type CommitmentReceiveRequest struct {
	// The requester must have permission to create commitments in the target project.
	TargetProjectUUID limitas.ProjectUUID `json:"targetProjectUUID"`

	// Must contain the value of the same name from the commitment.
	// May be left empty if the requester has access to list commitments in the source project.
	TransferToken string `json:"transferToken,omitempty"`

	// If set to an amount smaller than the commitment's amount,
	// the commitment will be split and only this portion will be transferred.
	Amount Option[uint64] `json:"amount,omitzero"`
}

// CommitmentConvertRequest is the request payload format for POST /v2/resources/commitments/:uuid/convert.
type CommitmentConvertRequest struct {
	TargetServiceName  limitas.ServiceName  `json:"targetService"`
	TargetResourceName limitas.ResourceName `json:"targetResource"`
}

// CommitmentConfiguration describes how commitments are configured for a given resource.
//
// This appears as a field on resource reports, if the respective resource allows commitments.
type CommitmentConfiguration struct {
	// Allowed durations for commitments on this resource.
	Durations []CommitmentDuration `json:"durations"`
	// If shown, commitments must be created with `confirm_by` at or after this timestamp.
	MinConfirmBy Option[limitas.RFC3339EncodedTime] `json:"minConfirmBy,omitzero"`
}
