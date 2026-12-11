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
//
// Please refer to the package documentation on the parent package for an introduction into the semantics of commitments.
type Commitment struct {
	UUID     CommitmentUUID     `json:"uuid"`
	Amount   uint64             `json:"amount"`
	Duration CommitmentDuration `json:"duration"`

	ProjectUUID      limitas.ProjectUUID      `json:"projectUUID,omitempty"`
	ServiceName      limitas.ServiceName      `json:"service"`
	ResourceName     limitas.ResourceName     `json:"resource"`
	AvailabilityZone limitas.AvailabilityZone `json:"availabilityZone"`

	Status         CommitmentStatus         `json:"status"`
	TransferStatus CommitmentTransferStatus `json:"transferStatus,omitempty"`
	// Omitted if TransferStatus is empty ([TransferStatusNone]).
	TransferToken Option[string] `json:"transferToken,omitzero"`
	// Omitted if TransferStatus is empty ([TransferStatusNone]).
	TransferStartedAt Option[limitas.RFC3339EncodedTime] `json:"transferStartedAt,omitzero"`

	CreatedAt limitas.RFC3339EncodedTime `json:"createdAt"`
	// The ID of the Keystone user who created this commitment.
	CreatorUUID string `json:"creatorUUID,omitempty"`
	// A human-readable description of the Keystone user who created this commitment, in the form `userName@userDomainName`, intended for informational displays only.
	CreatorName string `json:"creatorName,omitempty"`

	// Whether the commitment can be deleted by the user who issued the request whose response includes this object.
	CanBeDeleted bool `json:"canBeDeleted,omitempty"`
	// Omitted if the commitment was created in [CommitmentStatusConfirmed].
	ConfirmBy Option[limitas.RFC3339EncodedTime] `json:"confirmBy,omitzero"`
	// Omitted if the commitment is in [CommitmentStatusPlanned] or [CommitmentStatusPending].
	ConfirmedAt Option[limitas.RFC3339EncodedTime] `json:"confirmedAt,omitzero"`
	// The time at which the commitment will enter into [CommitmentStatusExpired] if it is not in another obsolete status at that point.
	ExpiresAt limitas.RFC3339EncodedTime `json:"expiresAt"`
	// When any field in this type has changed most recently.
	UpdatedAt limitas.RFC3339EncodedTime `json:"updatedAt"`

	// If true, a mail notification will be set to the project owners when the commitment is confirmed.
	// Cannot be true if ConfirmBy is empty.
	NotifyOnConfirm bool `json:"notifyOnConfirm,omitempty"`
	// Whether a followup commitment was created through the renew operation.
	WasRenewed bool `json:"wasRenewed,omitempty"`
}

// CommitmentRequest is the request payload format for POST /v2/resources/commitments/new.
//
// If the DryRun flag is set, the request will not have any side effects: No data will be saved in the system.
// The response from a dry run will be identical to if a commitment had actually been created,
// except that the UUID will be set to a dummy value.
//
// See documentation on [Commitment] for the semantics of all fields.
// Documentation on this type's fields only mentions specifics related to the commitment creation process.
type CommitmentRequest struct {
	DryRun bool `json:"dryRun,omitempty"`

	Amount uint64 `json:"amount"`
	// Duration must be one of the values that appear in the [ResourceInfoReport].
	Duration CommitmentDuration `json:"duration"`

	ProjectUUID      limitas.ProjectUUID      `json:"projectUUID"`
	ServiceName      limitas.ServiceName      `json:"service"`
	ResourceName     limitas.ResourceName     `json:"resource"`
	AvailabilityZone limitas.AvailabilityZone `json:"availabilityZone"`

	// Must be one of [CommitmentStatusPlanned], [CommitmentStatusPending] or [CommitmentStatusConfirmed].
	Status CommitmentStatus `json:"status"`
	// Must be filled for [CommitmentStatusPlanned], and omitted otherwise.
	ConfirmBy Option[limitas.RFC3339EncodedTime] `json:"confirmBy,omitzero"`
	// Must be omitted for [CommitmentStatusConfirmed].
	NotifyOnConfirm bool `json:"notifyOnConfirm,omitempty"`
}

// CommitmentPatchRequest is the request payload format for PATCH /v2/resources/commitments/:uuid.
// The current implementation will reject requests where more than one field is set at once.
type CommitmentPatchRequest struct {
	TransferStatus Option[CommitmentTransferStatus] `json:"transferStatus,omitzero"`
	// If set, may only be used to increase duration, not decrease it.
	Duration Option[CommitmentDuration] `json:"duration,omitzero"`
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
	// May be omitted if the requester has access to list commitments in the source project.
	TransferToken string `json:"transferToken,omitempty"`

	// May be set to any non-zero value smaller than the commitment's amount.
	// If set, the commitment will be split and only this portion will be transferred.
	Amount Option[uint64] `json:"amount,omitzero"`
}

// CommitmentConvertRequest is the request payload format for POST /v2/resources/commitments/:uuid/convert.
type CommitmentConvertRequest struct {
	TargetServiceName  limitas.ServiceName  `json:"targetService"`
	TargetResourceName limitas.ResourceName `json:"targetResource"`
}

// CommitmentCreationRuleset describes how commitments can be created for a given resource.
// It appears in [ResourceInfoReport], if the respective resource allows creating commitments.
type CommitmentCreationRuleset struct {
	// [CommitmentRequest.Duration] must be set to one of these values.
	Durations []CommitmentDuration `json:"durations"`
	// If present, [CommitmentRequest.ConfirmBy] must be set to this or any later time.
	MinConfirmBy Option[limitas.RFC3339EncodedTime] `json:"minConfirmBy,omitzero"`
}

// CommitmentConversionRule describes how commitments for one resource can be converted to another resource.
// It appears in [ResourceInfoReport].
//
// The conversion rate is represented as an integer fraction:
// For example, "FromAmount = 2" and "ToAmount = 3" corresponds to a 2:3 conversion rate,
// so a commitment with Amount = 10 on the source resource could be converted to a commitment with Amount = 15 on the target resource.
//
// If AllowRounding is false, conversions are only allowed if the target amount comes out to a clean integer.
// If AllowRounding is true, conversions will always be allowed, and round down the target amount if necessary.
// For example, with the 2:3 conversion rate from above, a source amount of 9 would correspond to a target amount of 9 * 3 / 2 = 13.5,
// so the conversion would be forbidden without AllowRounding, but result in a commitment with Amount = 13 with AllowRounding.
type CommitmentConversionRule struct {
	TargetServiceName  limitas.ServiceName  `json:"targetService"`
	TargetResourceName limitas.ResourceName `json:"targetResource"`
	// If true, the reverse conversion (from the target resource back to the source resource) is forbidden.
	// This attribute is only provided for convenience, since the reverse rule appears on the target resource as well (if it exists).
	Irreversible bool `json:"irreversible,omitempty"`

	FromAmount    uint64 `json:"from"`
	ToAmount      uint64 `json:"to"`
	AllowRounding bool   `json:"allowRounding,omitempty"`
}
